//go:build !windows

package launcher

import "errors"

type Shortcut struct {
	TargetPath       string
	Arguments        string
	WorkingDirectory string
	IconLocation     string
}

func ResolveShortcut(path string) (Shortcut, error) {
	return Shortcut{}, errors.New("shortcut resolution is only supported on Windows")
}

func ResolveShortcuts(paths []string) (map[string]Shortcut, error) {
	return nil, errors.New("shortcut resolution is only supported on Windows")
}
