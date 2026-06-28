//go:build !windows

package launcher

import "errors"

type Shortcut struct {
	TargetPath       string
	Arguments        string
	WorkingDirectory string
}

func ResolveShortcut(path string) (Shortcut, error) {
	return Shortcut{}, errors.New("shortcut resolution is only supported on Windows")
}
