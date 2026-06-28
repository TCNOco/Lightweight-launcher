//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type AppEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	TargetPath string `json:"targetPath,omitempty"`
	IconImage  string `json:"iconImage,omitempty"`
	Source     string `json:"source,omitempty"`
}

type appCandidate struct {
	Path   string
	Source string
}

func ListInstalledApps() ([]AppEntry, error) {
	var candidates []appCandidate
	entriesByPath := map[string]AppEntry{}
	for _, root := range appCatalogRoots() {
		candidates = append(candidates, scanAppRoot(root.Path, root.Source, root.Recursive)...)
	}

	shortcuts := resolveShortcutCandidates(candidates)
	for _, candidate := range candidates {
		entry, ok := appEntryFromPathWithShortcuts(candidate.Path, candidate.Source, shortcuts)
		if !ok {
			continue
		}
		key := strings.ToLower(filepath.Clean(entry.Path))
		if key == "" {
			continue
		}
		if _, exists := entriesByPath[key]; exists {
			continue
		}
		entriesByPath[key] = entry
	}

	entries := make([]AppEntry, 0, len(entriesByPath))
	for _, entry := range entriesByPath {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		left := strings.ToLower(entries[i].Name)
		right := strings.ToLower(entries[j].Name)
		if left == right {
			return strings.ToLower(entries[i].Path) < strings.ToLower(entries[j].Path)
		}
		return left < right
	})
	return entries, nil
}

type appCatalogRoot struct {
	Path      string
	Source    string
	Recursive bool
}

func appCatalogRoots() []appCatalogRoot {
	var roots []appCatalogRoot
	add := func(path, source string, recursive bool) {
		path = normalizePath(path)
		if path == "" {
			return
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return
		}
		for _, existing := range roots {
			if samePath(existing.Path, path) {
				return
			}
		}
		roots = append(roots, appCatalogRoot{Path: path, Source: source, Recursive: recursive})
	}

	if appData := os.Getenv("APPDATA"); appData != "" {
		add(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs"), "Start Menu", true)
	}
	if programData := os.Getenv("PROGRAMDATA"); programData != "" {
		add(filepath.Join(programData, "Microsoft", "Windows", "Start Menu", "Programs"), "Start Menu", true)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" {
		add(filepath.Join(userProfile, "Desktop"), "Desktop", false)
	}
	if public := os.Getenv("PUBLIC"); public != "" {
		add(filepath.Join(public, "Desktop"), "Desktop", false)
	}
	for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if root := os.Getenv(env); root != "" {
			add(filepath.Join(root, "Desktop"), "Desktop", false)
		}
	}
	return roots
}

func scanAppRoot(root, source string, recursive bool) []appCandidate {
	var candidates []appCandidate
	handle := func(path string, d os.DirEntry) {
		if d.IsDir() {
			return
		}
		if supportedExtensions[strings.ToLower(filepath.Ext(path))] {
			candidates = append(candidates, appCandidate{Path: normalizePath(path), Source: source})
		}
	}

	if recursive {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			handle(path, d)
			return nil
		})
		return candidates
	}

	items, err := os.ReadDir(root)
	if err != nil {
		return candidates
	}
	for _, item := range items {
		handle(filepath.Join(root, item.Name()), item)
	}
	return candidates
}

func appEntryFromPath(path, source string) (AppEntry, bool) {
	return appEntryFromPathWithShortcuts(path, source, nil)
}

func appEntryFromPathWithShortcuts(path, source string, shortcuts map[string]Shortcut) (AppEntry, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	if !supportedExtensions[ext] {
		return AppEntry{}, false
	}

	entry := AppEntry{
		Name:   strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Path:   normalizePath(path),
		Source: source,
	}

	iconSource := ""
	iconIndex := 0
	switch ext {
	case ".lnk":
		shortcut, ok := shortcuts[strings.ToLower(filepath.Clean(entry.Path))]
		if !ok {
			var err error
			shortcut, err = ResolveShortcut(entry.Path)
			if err != nil {
				return AppEntry{}, false
			}
		}
		if shortcut.TargetPath == "" {
			return AppEntry{}, false
		}
		entry.TargetPath = normalizePath(shortcut.TargetPath)
		iconSource, iconIndex = shortcutIconSource(shortcut, entry.TargetPath)
	case ".exe":
		entry.TargetPath = entry.Path
		iconSource = entry.Path
	}

	if iconSource != "" {
		if icon, err := ExtractAppListIconImage(iconSource, iconIndex); err == nil {
			entry.IconImage = icon
		}
	}

	return entry, entry.Path != ""
}

func resolveShortcutCandidates(candidates []appCandidate) map[string]Shortcut {
	paths := make([]string, 0)
	for _, candidate := range candidates {
		if strings.EqualFold(filepath.Ext(candidate.Path), ".lnk") {
			paths = append(paths, candidate.Path)
		}
	}

	shortcuts, err := ResolveShortcuts(paths)
	if err != nil {
		return map[string]Shortcut{}
	}
	return shortcuts
}
