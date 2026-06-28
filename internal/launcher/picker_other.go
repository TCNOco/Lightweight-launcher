//go:build !windows

package launcher

import "errors"

func PickAppPath(initial string) (string, error) {
	return "", errors.New("native file picker is only supported on Windows")
}

func PickFolder(initial string) (string, error) {
	return "", errors.New("native folder picker is only supported on Windows")
}
