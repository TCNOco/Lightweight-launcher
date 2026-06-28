//go:build !windows

package launcher

import "errors"

func ExtractIconImage(path string, index int) (string, error) {
	return "", errors.New("icon extraction is only supported on Windows")
}

func ExtractAppListIconImage(path string, index int) (string, error) {
	return "", errors.New("icon extraction is only supported on Windows")
}
