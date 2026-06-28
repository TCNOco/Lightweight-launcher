//go:build !windows

package launcher

import "errors"

type AppEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	TargetPath string `json:"targetPath,omitempty"`
	StartIn    string `json:"startIn,omitempty"`
	Arguments  string `json:"arguments,omitempty"`
	IconImage  string `json:"iconImage,omitempty"`
	IconSource string `json:"iconSource,omitempty"`
	IconIndex  int    `json:"iconIndex,omitempty"`
	Source     string `json:"source,omitempty"`
	Shortcut   string `json:"shortcut,omitempty"`
	Resolving  bool   `json:"resolving,omitempty"`
}

func ListInstalledApps() ([]AppEntry, error) {
	return nil, errors.New("app catalog is only supported on Windows")
}

func LoadAppIcons(apps []AppEntry) []AppEntry {
	return nil
}

func StreamAppIcons(_ []AppEntry, _ func(AppEntry)) []AppEntry {
	return nil
}

func ListAppCandidates() []AppEntry {
	return nil
}

func StreamAppCandidates(_ int, _ func([]AppEntry)) []AppEntry {
	return nil
}

func ResolveAppShortcuts(apps []AppEntry) []AppEntry {
	return nil
}

func MergeAppEntries(base []AppEntry, updates []AppEntry) []AppEntry {
	return append(base, updates...)
}
