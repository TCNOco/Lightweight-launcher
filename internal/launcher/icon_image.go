package launcher

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"strings"

	_ "image/jpeg"
)

const (
	streamDeckIconSize = 144
	pngDataURLPrefix   = "data:image/png;base64,"
)

func LoadImageFileDataURL(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return pngDataURLPrefix + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func imageDataURLSize(value string) (int, int, bool) {
	if !strings.HasPrefix(value, pngDataURLPrefix) {
		return 0, 0, false
	}

	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, pngDataURLPrefix))
	if err != nil {
		return 0, 0, false
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, false
	}
	return config.Width, config.Height, true
}
