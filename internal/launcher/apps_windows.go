//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const shortcutAppStreamBatchSize = 8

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

type appCandidate struct {
	Path   string
	Source string
}

func ListInstalledApps() ([]AppEntry, error) {
	entries := ListAppCandidates()
	sortAppEntries(entries)
	return entries, nil
}

func ListAppCandidates() []AppEntry {
	return collectAppCandidates(0, nil)
}

func StreamAppCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	return collectAppCandidates(batchSize, emit)
}

func collectAppCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	if emit != nil && batchSize > 0 {
		return streamAppCandidates(batchSize, emit)
	}

	candidates := make([]appCandidate, 0)
	for _, root := range appCatalogRoots() {
		walkAppRoot(root.Path, root.Source, root.Recursive, func(candidate appCandidate) {
			candidates = append(candidates, candidate)
		})
	}

	entries := appEntriesFromCandidates(candidates)
	emitAppEntryBatches(entries, batchSize, emit)
	return entries
}

func streamAppCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	entriesByTarget := map[string]AppEntry{}
	quickBatch := make([]AppEntry, 0, batchSize)
	shortcutBatch := make([]appCandidate, 0, shortcutAppStreamBatchSize)

	flushQuick := func() {
		if len(quickBatch) == 0 {
			return
		}
		emit(append([]AppEntry(nil), quickBatch...))
		quickBatch = quickBatch[:0]
	}
	addEntry := func(entry AppEntry) {
		key := appFileKey(entry.Path)
		if key == "" {
			return
		}
		if existing, exists := entriesByTarget[key]; exists && appEntryPriority(existing) >= appEntryPriority(entry) {
			return
		}
		entriesByTarget[key] = entry
	}
	emitEntry := func(entry AppEntry) {
		if entry.Path == "" {
			return
		}
		quickBatch = append(quickBatch, entry)
		if len(quickBatch) >= batchSize {
			flushQuick()
		}
	}
	flushShortcuts := func() {
		if len(shortcutBatch) == 0 {
			return
		}
		shortcuts := resolveShortcutCandidates(shortcutBatch)
		for _, candidate := range shortcutBatch {
			entry, ok := appEntryFromCandidate(candidate, shortcuts)
			if !ok {
				continue
			}
			addEntry(entry)
			emitEntry(entry)
		}
		shortcutBatch = shortcutBatch[:0]
	}

	for _, root := range appCatalogRoots() {
		walkAppRoot(root.Path, root.Source, root.Recursive, func(candidate appCandidate) {
			if entry, ok := quickAppEntryFromPath(candidate.Path, candidate.Source); ok {
				emitEntry(entry)
			}

			if strings.EqualFold(filepath.Ext(candidate.Path), ".lnk") {
				shortcutBatch = append(shortcutBatch, candidate)
				if len(shortcutBatch) >= shortcutAppStreamBatchSize {
					flushShortcuts()
				}
				return
			}

			entry, ok := appEntryFromCandidate(candidate, nil)
			if ok {
				addEntry(entry)
			}
		})
		flushShortcuts()
		flushQuick()
	}
	flushShortcuts()
	flushQuick()

	entries := make([]AppEntry, 0, len(entriesByTarget))
	for _, entry := range entriesByTarget {
		entries = append(entries, entry)
	}
	sortAppEntries(entries)
	return entries
}

func appEntriesFromCandidates(candidates []appCandidate) []AppEntry {
	shortcuts := resolveShortcutCandidates(candidates)
	entriesByTarget := map[string]AppEntry{}
	for _, candidate := range candidates {
		entry, ok := appEntryFromCandidate(candidate, shortcuts)
		if !ok {
			continue
		}
		key := appFileKey(entry.Path)
		if key == "" {
			continue
		}
		if existing, exists := entriesByTarget[key]; exists && appEntryPriority(existing) >= appEntryPriority(entry) {
			continue
		}
		entriesByTarget[key] = entry
	}

	entries := make([]AppEntry, 0, len(entriesByTarget))
	for _, entry := range entriesByTarget {
		entries = append(entries, entry)
	}
	sortAppEntries(entries)
	return entries
}

func emitAppEntryBatches(entries []AppEntry, batchSize int, emit func([]AppEntry)) {
	if emit == nil || batchSize <= 0 {
		return
	}
	for start := 0; start < len(entries); start += batchSize {
		end := start + batchSize
		if end > len(entries) {
			end = len(entries)
		}
		emit(append([]AppEntry(nil), entries[start:end]...))
	}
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
	walkAppRoot(root, source, recursive, func(candidate appCandidate) {
		candidates = append(candidates, candidate)
	})
	return candidates
}

func walkAppRoot(root, source string, recursive bool, emit func(appCandidate)) {
	handle := func(path string, d os.DirEntry) {
		if d.IsDir() {
			return
		}
		if supportedAppCatalogExtension(path) {
			emit(appCandidate{Path: normalizePath(path), Source: source})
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
		return
	}

	items, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, item := range items {
		handle(filepath.Join(root, item.Name()), item)
	}
}

func appEntryFromPath(path, source string) (AppEntry, bool) {
	return appEntryFromPathWithShortcuts(path, source, nil)
}

func appEntryFromCandidate(candidate appCandidate, shortcuts map[string]Shortcut) (AppEntry, bool) {
	ext := strings.ToLower(filepath.Ext(candidate.Path))
	switch ext {
	case ".lnk":
		shortcut, ok := shortcuts[strings.ToLower(filepath.Clean(candidate.Path))]
		if !ok || shortcut.TargetPath == "" {
			return AppEntry{}, false
		}
		targetPath := normalizePath(shortcut.TargetPath)
		if !strings.EqualFold(filepath.Ext(targetPath), ".exe") {
			return AppEntry{}, false
		}
		iconSource, iconIndex := shortcutIconSource(shortcut, targetPath)
		return AppEntry{
			Name:       strings.TrimSuffix(filepath.Base(candidate.Path), filepath.Ext(candidate.Path)),
			Path:       targetPath,
			TargetPath: targetPath,
			StartIn:    normalizePath(firstNonEmpty(shortcut.WorkingDirectory, filepath.Dir(targetPath))),
			Arguments:  shortcut.Arguments,
			IconSource: iconSource,
			IconIndex:  iconIndex,
			Source:     candidate.Source,
			Shortcut:   normalizePath(candidate.Path),
		}, true
	case ".exe":
		path := normalizePath(candidate.Path)
		return AppEntry{
			Name:       strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
			Path:       path,
			TargetPath: path,
			StartIn:    normalizePath(filepath.Dir(path)),
			IconSource: path,
			Source:     candidate.Source,
		}, path != ""
	default:
		return AppEntry{}, false
	}
}

func quickAppEntryFromPath(path, source string) (AppEntry, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	if !supportedExtensions[ext] {
		return AppEntry{}, false
	}

	entry := AppEntry{
		Name:   strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Path:   normalizePath(path),
		Source: source,
	}
	if ext == ".exe" {
		entry.TargetPath = entry.Path
		entry.IconSource = entry.Path
	} else if ext == ".lnk" {
		entry.Shortcut = entry.Path
		entry.Resolving = true
	}
	return entry, entry.Path != ""
}

func supportedAppCatalogExtension(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".lnk" || ext == ".exe"
}

func appEntryPriority(entry AppEntry) int {
	if entry.Shortcut == "" && strings.EqualFold(filepath.Ext(entry.Path), ".exe") {
		return 100
	}
	if strings.EqualFold(entry.Source, "Start Menu") {
		return 50
	}
	return 40
}

func sortAppEntries(entries []AppEntry) {
	sort.Slice(entries, func(i, j int) bool {
		left := strings.ToLower(entries[i].Name)
		right := strings.ToLower(entries[j].Name)
		if left == right {
			return strings.ToLower(entries[i].Path) < strings.ToLower(entries[j].Path)
		}
		return left < right
	})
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
		entry.IconSource = iconSource
		entry.IconIndex = iconIndex
	}

	return entry, entry.Path != ""
}

func ResolveAppShortcuts(apps []AppEntry) []AppEntry {
	shortcuts := resolveShortcutEntries(apps)
	out := make([]AppEntry, 0, len(shortcuts))
	for _, app := range apps {
		if !strings.EqualFold(filepath.Ext(app.Path), ".lnk") {
			continue
		}
		shortcut, ok := shortcuts[strings.ToLower(filepath.Clean(app.Path))]
		if !ok || shortcut.TargetPath == "" {
			continue
		}
		targetPath := normalizePath(shortcut.TargetPath)
		iconSource, iconIndex := shortcutIconSource(shortcut, targetPath)
		out = append(out, AppEntry{
			Name:       app.Name,
			Path:       normalizePath(app.Path),
			TargetPath: targetPath,
			Arguments:  shortcut.Arguments,
			IconSource: iconSource,
			IconIndex:  iconIndex,
			Source:     app.Source,
		})
	}
	return out
}

func LoadAppIcons(apps []AppEntry) []AppEntry {
	out := make([]AppEntry, 0, len(apps))
	for _, app := range apps {
		if icon, ok := loadAppIcon(app); ok {
			out = append(out, icon)
		}
	}
	return out
}

func StreamAppIcons(apps []AppEntry, emit func(AppEntry)) []AppEntry {
	out := make([]AppEntry, 0, len(apps))
	for _, app := range apps {
		icon, ok := loadAppIcon(app)
		if !ok {
			continue
		}
		out = append(out, icon)
		if emit != nil {
			emit(icon)
		}
	}
	return out
}

func loadAppIcon(app AppEntry) (AppEntry, bool) {
	iconSource := normalizePath(app.IconSource)
	if iconSource == "" {
		return AppEntry{}, false
	}
	icon, err := ExtractAppListIconImage(iconSource, app.IconIndex)
	if err != nil {
		return AppEntry{}, false
	}
	return AppEntry{
		Path:       normalizePath(app.Path),
		IconImage:  icon,
		IconSource: iconSource,
		IconIndex:  app.IconIndex,
	}, true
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

func resolveShortcutEntries(apps []AppEntry) map[string]Shortcut {
	paths := make([]string, 0)
	for _, app := range apps {
		if strings.EqualFold(filepath.Ext(app.Path), ".lnk") {
			paths = append(paths, app.Path)
		}
	}

	shortcuts, err := ResolveShortcuts(paths)
	if err != nil {
		return map[string]Shortcut{}
	}
	return shortcuts
}

func MergeAppEntries(base []AppEntry, updates []AppEntry) []AppEntry {
	merged := make([]AppEntry, 0, len(base)+len(updates))
	indexByPath := make(map[string]int, len(base)+len(updates))
	for _, app := range base {
		app = normalizeCatalogEntry(app)
		keys := appIdentityKeys(app)
		if len(keys) == 0 {
			continue
		}
		for _, key := range keys {
			indexByPath[key] = len(merged)
		}
		merged = append(merged, app)
	}
	for _, update := range updates {
		update = normalizeCatalogEntry(update)
		key := appIdentityKey(update)
		if key == "" {
			continue
		}
		if idx, ok := indexByPath[key]; ok {
			removeOldPathAlias(merged, indexByPath, idx, update)
			merged[idx] = mergeAppEntry(merged[idx], update)
			for _, alias := range appIdentityKeys(merged[idx]) {
				indexByPath[alias] = idx
			}
			continue
		}
		if update.TargetPath != "" {
			if oldKey := appPathKey(firstNonEmpty(update.Shortcut, update.Path)); oldKey != key {
				if idx, ok := indexByPath[oldKey]; ok {
					merged[idx] = mergeAppEntry(merged[idx], update)
					delete(indexByPath, oldKey)
					for _, alias := range appIdentityKeys(merged[idx]) {
						indexByPath[alias] = idx
					}
					continue
				}
			}
		}
		for _, alias := range appIdentityKeys(update) {
			indexByPath[alias] = len(merged)
		}
		merged = append(merged, update)
	}
	merged = compactAppEntries(merged)
	sort.Slice(merged, func(i, j int) bool {
		left := strings.ToLower(merged[i].Name)
		right := strings.ToLower(merged[j].Name)
		if left == right {
			return strings.ToLower(merged[i].Path) < strings.ToLower(merged[j].Path)
		}
		return left < right
	})
	return merged
}

func removeOldPathAlias(merged []AppEntry, indexByPath map[string]int, keepIndex int, update AppEntry) {
	if update.TargetPath == "" {
		return
	}
	oldKey := appPathKey(firstNonEmpty(update.Shortcut, update.Path))
	newKey := appIdentityKey(update)
	if oldKey == "" || oldKey == newKey {
		return
	}
	oldIndex, ok := indexByPath[oldKey]
	if !ok || oldIndex == keepIndex {
		return
	}
	merged[oldIndex] = AppEntry{}
	delete(indexByPath, oldKey)
}

func normalizeCatalogEntry(entry AppEntry) AppEntry {
	if strings.EqualFold(filepath.Ext(entry.Path), ".lnk") && entry.TargetPath != "" && strings.EqualFold(filepath.Ext(entry.TargetPath), ".exe") {
		if entry.Shortcut == "" {
			entry.Shortcut = normalizePath(entry.Path)
		}
		entry.Path = normalizePath(entry.TargetPath)
		entry.Resolving = false
	}
	if entry.TargetPath == "" && strings.EqualFold(filepath.Ext(entry.Path), ".exe") {
		entry.TargetPath = normalizePath(entry.Path)
	}
	return entry
}

func compactAppEntries(entries []AppEntry) []AppEntry {
	exeTargets := make(map[string]struct{})
	for _, entry := range entries {
		if strings.TrimSpace(entry.Path) == "" || !strings.EqualFold(filepath.Ext(entry.Path), ".exe") {
			continue
		}
		targetPath := entry.TargetPath
		if targetPath == "" {
			targetPath = entry.Path
		}
		if key := appFileKey(targetPath); key != "" {
			exeTargets[key] = struct{}{}
		}
	}

	out := entries[:0]
	shortcutTargets := make(map[string]struct{})
	for _, entry := range entries {
		if strings.TrimSpace(entry.Path) == "" {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Path), ".lnk") && entry.TargetPath != "" {
			key := appFileKey(entry.TargetPath)
			if _, ok := exeTargets[key]; ok {
				continue
			}
			if _, ok := shortcutTargets[key]; ok {
				continue
			}
			shortcutTargets[key] = struct{}{}
		}
		out = append(out, entry)
	}
	return out
}

func appFileKey(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return strings.ToLower(filepath.Clean(path))
}

func appIdentityKey(app AppEntry) string {
	if app.TargetPath != "" {
		return "target:" + appFileKey(app.TargetPath)
	}
	return appPathKey(app.Path)
}

func appIdentityKeys(app AppEntry) []string {
	keys := []string{}
	if key := appIdentityKey(app); key != "" {
		keys = append(keys, key)
	}
	if key := appPathKey(app.Path); key != "" {
		if len(keys) == 0 || key != keys[0] {
			keys = append(keys, key)
		}
	}
	if key := appPathKey(app.Shortcut); key != "" {
		duplicate := false
		for _, existing := range keys {
			if existing == key {
				duplicate = true
				break
			}
		}
		if !duplicate {
			keys = append(keys, key)
		}
	}
	return keys
}

func appPathKey(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return "path:" + strings.ToLower(filepath.Clean(path))
}

func mergeAppEntry(base, update AppEntry) AppEntry {
	keepExecutablePath := shouldKeepExecutablePath(base, update)
	keepShortcutPath := shouldKeepShortcutPath(base, update)
	keepPath := keepExecutablePath || keepShortcutPath
	if update.Name != "" && (!keepPath || base.Name == "") {
		base.Name = update.Name
	}
	if update.Path != "" && !keepPath {
		base.Path = normalizePath(update.Path)
	}
	if update.TargetPath != "" {
		base.TargetPath = normalizePath(update.TargetPath)
	}
	if update.StartIn != "" {
		base.StartIn = normalizePath(update.StartIn)
	}
	if update.Arguments != "" && (!keepShortcutPath || base.Arguments == "") {
		base.Arguments = update.Arguments
	}
	if update.IconImage != "" {
		base.IconImage = update.IconImage
	}
	if update.IconSource != "" {
		base.IconSource = normalizePath(update.IconSource)
		base.IconIndex = update.IconIndex
	}
	if update.Source != "" && (!keepShortcutPath || base.Source == "") {
		base.Source = update.Source
	}
	if update.Shortcut != "" {
		base.Shortcut = normalizePath(update.Shortcut)
	}
	if update.Resolving || update.TargetPath != "" {
		base.Resolving = update.Resolving && update.TargetPath == ""
	}
	return base
}

func shouldKeepExecutablePath(base, update AppEntry) bool {
	if !strings.EqualFold(filepath.Ext(base.Path), ".exe") || update.Shortcut == "" {
		return false
	}
	if update.TargetPath == "" {
		return false
	}
	baseTarget := base.TargetPath
	if baseTarget == "" {
		baseTarget = base.Path
	}
	return samePath(baseTarget, update.TargetPath)
}

func shouldKeepShortcutPath(base, update AppEntry) bool {
	if !strings.EqualFold(filepath.Ext(base.Path), ".lnk") || !strings.EqualFold(filepath.Ext(update.Path), ".lnk") {
		return false
	}
	if update.TargetPath == "" || base.TargetPath == "" || samePath(base.Path, update.Path) {
		return false
	}
	return samePath(base.TargetPath, update.TargetPath)
}
