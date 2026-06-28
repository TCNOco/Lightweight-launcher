//go:build !windows

package launcher

import "errors"

type AppEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	TargetPath string `json:"targetPath,omitempty"`
	IconImage  string `json:"iconImage,omitempty"`
	Source     string `json:"source,omitempty"`
}

func ListInstalledApps() ([]AppEntry, error) {
	return nil, errors.New("app catalog is only supported on Windows")
}
