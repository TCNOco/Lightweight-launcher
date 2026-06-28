package launcher

import (
	"bytes"
)

func trimOutput(out []byte) string {
	return string(bytes.TrimSpace(out))
}
