package sdws

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

type Client struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex
}

func Dial(host, port string) (*Client, error) {
	address := net.JoinHostPort(host, port)
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return nil, err
	}

	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes)

	request := strings.Join([]string{
		"GET / HTTP/1.1",
		"Host: " + address,
		"Upgrade: websocket",
		"Connection: Upgrade",
		"Sec-WebSocket-Key: " + key,
		"Sec-WebSocket-Version: 13",
		"",
		"",
	}, "\r\n")
	if _, err := io.WriteString(conn, request); err != nil {
		conn.Close()
		return nil, err
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		conn.Close()
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		conn.Close()
		return nil, fmt.Errorf("websocket handshake failed: %s", resp.Status)
	}
	if !validAccept(key, resp.Header.Get("Sec-WebSocket-Accept")) {
		conn.Close()
		return nil, fmt.Errorf("websocket handshake returned invalid accept key")
	}

	return &Client{conn: conn, br: br}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) WriteJSON(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.WriteText(data)
}

func (c *Client) WriteText(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeFrame(0x1, data)
}

func (c *Client) ReadText() ([]byte, error) {
	var message []byte
	for {
		frame, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch frame.opcode {
		case 0x0, 0x1:
			message = append(message, frame.payload...)
			if frame.fin {
				return message, nil
			}
		case 0x8:
			return nil, io.EOF
		case 0x9:
			c.mu.Lock()
			err := c.writeFrame(0xA, frame.payload)
			c.mu.Unlock()
			if err != nil {
				return nil, err
			}
		case 0xA:
			continue
		}
	}
}

type frame struct {
	fin     bool
	opcode  byte
	payload []byte
}

func (c *Client) readFrame() (frame, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(c.br, header); err != nil {
		return frame{}, err
	}

	fin := header[0]&0x80 != 0
	opcode := header[0] & 0x0F
	masked := header[1]&0x80 != 0
	length := uint64(header[1] & 0x7F)
	switch length {
	case 126:
		extended := make([]byte, 2)
		if _, err := io.ReadFull(c.br, extended); err != nil {
			return frame{}, err
		}
		length = uint64(binary.BigEndian.Uint16(extended))
	case 127:
		extended := make([]byte, 8)
		if _, err := io.ReadFull(c.br, extended); err != nil {
			return frame{}, err
		}
		length = binary.BigEndian.Uint64(extended)
	}

	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, mask[:]); err != nil {
			return frame{}, err
		}
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return frame{}, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}

	return frame{fin: fin, opcode: opcode, payload: payload}, nil
}

func (c *Client) writeFrame(opcode byte, payload []byte) error {
	header := []byte{0x80 | opcode}
	length := len(payload)
	switch {
	case length < 126:
		header = append(header, byte(0x80|length))
	case length <= 0xFFFF:
		header = append(header, 0x80|126, byte(length>>8), byte(length))
	default:
		header = append(header, 0x80|127)
		var extended [8]byte
		binary.BigEndian.PutUint64(extended[:], uint64(length))
		header = append(header, extended[:]...)
	}

	mask := make([]byte, 4)
	if _, err := rand.Read(mask); err != nil {
		return err
	}
	header = append(header, mask...)

	masked := make([]byte, len(payload))
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}

	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

func validAccept(key, accept string) bool {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	expected := base64.StdEncoding.EncodeToString(sum[:])
	return accept == expected
}
