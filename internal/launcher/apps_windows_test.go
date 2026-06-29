//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListInstalledAppsScansStartMenuAndDesktop(t *testing.T) {
	dir := t.TempDir()
	appData := filepath.Join(dir, "appdata")
	programData := filepath.Join(dir, "programdata")
	userProfile := filepath.Join(dir, "profile")
	public := filepath.Join(dir, "public")

	t.Setenv("APPDATA", appData)
	t.Setenv("PROGRAMDATA", programData)
	t.Setenv("USERPROFILE", userProfile)
	t.Setenv("PUBLIC", public)
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")

	writeTestFile(t, filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Tools", "Beta.exe"), "")
	writeTestFile(t, filepath.Join(userProfile, "Desktop", "Alpha.exe"), "")
	writeTestFile(t, filepath.Join(userProfile, "Desktop", "Nested", "Ignored.exe"), "")
	writeTestFile(t, filepath.Join(public, "Desktop", "Readme.txt"), "")

	apps, err := ListInstalledApps()
	if err != nil {
		t.Fatalf("ListInstalledApps returned error: %v", err)
	}
	if len(apps) != 2 {
		t.Fatalf("app count = %d, want 2: %#v", len(apps), apps)
	}
	if apps[0].Name != "Alpha" || apps[1].Name != "Beta" {
		t.Fatalf("apps were not sorted by name: %#v", apps)
	}
	if apps[0].IconSource == "" || apps[1].IconSource == "" {
		t.Fatalf("icon sources were not returned: %#v", apps)
	}
	if apps[0].IconImage != "" || apps[1].IconImage != "" {
		t.Fatalf("catalog response should not block on extracted icons: %#v", apps)
	}
}

func TestListInstalledAppsResolvesShortcutsToExecutableEntries(t *testing.T) {
	dir := t.TempDir()
	appData := filepath.Join(dir, "appdata")
	userProfile := filepath.Join(dir, "profile")
	public := filepath.Join(dir, "public")
	programData := filepath.Join(dir, "programdata")

	t.Setenv("APPDATA", appData)
	t.Setenv("PROGRAMDATA", programData)
	t.Setenv("USERPROFILE", userProfile)
	t.Setenv("PUBLIC", public)
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")

	target := filepath.Join(dir, "Tools", "App.exe")
	otherTarget := filepath.Join(dir, "Tools", "Other.exe")
	writeTestFile(t, target, "")
	writeTestFile(t, otherTarget, "")

	startMenu := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")
	desktop := filepath.Join(userProfile, "Desktop")
	workDir := filepath.Join(dir, "Work")
	if err := os.MkdirAll(startMenu, 0o755); err != nil {
		t.Fatalf("make start menu dir: %v", err)
	}
	if err := os.MkdirAll(desktop, 0o755); err != nil {
		t.Fatalf("make desktop dir: %v", err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("make working dir: %v", err)
	}
	if err := createShortcut(filepath.Join(startMenu, "App.lnk"), target, "--from-start", workDir); err != nil {
		t.Fatalf("create start menu shortcut: %v", err)
	}
	if err := createShortcut(filepath.Join(desktop, "App Duplicate.lnk"), target, "--from-desktop", workDir); err != nil {
		t.Fatalf("create desktop shortcut: %v", err)
	}
	if err := createShortcut(filepath.Join(desktop, "Other.lnk"), otherTarget, "", filepath.Dir(otherTarget)); err != nil {
		t.Fatalf("create other shortcut: %v", err)
	}

	apps, err := ListInstalledApps()
	if err != nil {
		t.Fatalf("ListInstalledApps returned error: %v", err)
	}
	if len(apps) != 2 {
		t.Fatalf("app count = %d, want 2: %#v", len(apps), apps)
	}
	for _, app := range apps {
		if filepath.Ext(app.Path) == ".lnk" {
			t.Fatalf("shortcut path leaked into app list: %#v", app)
		}
	}
	app := findTestApp(apps, target)
	if app.Path != filepath.Clean(target) {
		t.Fatalf("app path = %q, want target exe", app.Path)
	}
	if app.Shortcut == "" || filepath.Ext(app.Shortcut) != ".lnk" {
		t.Fatalf("shortcut provenance missing: %#v", app)
	}
	if app.Arguments != "--from-start" {
		t.Fatalf("arguments = %q, want first shortcut args", app.Arguments)
	}
	if app.StartIn != filepath.Clean(workDir) {
		t.Fatalf("start in = %q, want shortcut working dir", app.StartIn)
	}
}

func TestStreamAppCandidatesEmitsShortcutPlaceholderBeforeResolvedEntry(t *testing.T) {
	dir := t.TempDir()
	appData := filepath.Join(dir, "appdata")
	userProfile := filepath.Join(dir, "profile")
	public := filepath.Join(dir, "public")
	programData := filepath.Join(dir, "programdata")

	t.Setenv("APPDATA", appData)
	t.Setenv("PROGRAMDATA", programData)
	t.Setenv("USERPROFILE", userProfile)
	t.Setenv("PUBLIC", public)
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")

	target := filepath.Join(dir, "Tools", "App.exe")
	startMenu := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")
	workDir := filepath.Join(dir, "Work")
	writeTestFile(t, target, "")
	if err := os.MkdirAll(startMenu, 0o755); err != nil {
		t.Fatalf("make start menu dir: %v", err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("make working dir: %v", err)
	}
	shortcutPath := filepath.Join(startMenu, "App.lnk")
	if err := createShortcut(shortcutPath, target, "--from-shortcut", workDir); err != nil {
		t.Fatalf("create shortcut: %v", err)
	}

	var batches [][]AppEntry
	apps := StreamAppCandidates(1, func(batch []AppEntry) {
		batches = append(batches, append([]AppEntry(nil), batch...))
	})
	if len(batches) < 2 {
		t.Fatalf("batch count = %d, want placeholder and resolved batches: %#v", len(batches), batches)
	}
	if len(batches[0]) != 1 || !batches[0][0].Resolving {
		t.Fatalf("first batch should be a resolving placeholder: %#v", batches[0])
	}
	if batches[0][0].Path != filepath.Clean(shortcutPath) {
		t.Fatalf("placeholder path = %q, want shortcut path", batches[0][0].Path)
	}

	var resolved AppEntry
	for _, batch := range batches[1:] {
		for _, app := range batch {
			if filepath.Clean(app.Path) == filepath.Clean(target) {
				resolved = app
			}
		}
	}
	if resolved.Path == "" {
		t.Fatalf("resolved target was not streamed: %#v", batches)
	}
	if resolved.Resolving {
		t.Fatalf("resolved entry is still marked resolving: %#v", resolved)
	}
	if resolved.Arguments != "--from-shortcut" {
		t.Fatalf("resolved arguments = %q", resolved.Arguments)
	}

	if len(apps) != 1 {
		t.Fatalf("final app count = %d, want 1: %#v", len(apps), apps)
	}
	if apps[0].Path != filepath.Clean(target) || apps[0].Resolving {
		t.Fatalf("final app should be resolved executable: %#v", apps[0])
	}
}

func TestAppEntryFromPathRejectsUnsupportedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readme.txt")
	if err := os.WriteFile(path, []byte("not an app"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, ok := appEntryFromPath(path, "Desktop"); ok {
		t.Fatal("unsupported file was returned as an app")
	}
}

func TestMergeAppEntriesDeduplicatesResolvedTargets(t *testing.T) {
	base := []AppEntry{
		{Name: "App Shortcut", Path: `C:\Users\me\Desktop\App.lnk`},
		{Name: "App", Path: `C:\Tools\App.exe`, TargetPath: `C:\Tools\App.exe`},
	}
	updates := []AppEntry{
		{
			Name:       "App Shortcut",
			Path:       `C:\Users\me\Desktop\App.lnk`,
			TargetPath: `C:\Tools\App.exe`,
			IconSource: `C:\Tools\App.exe`,
		},
	}

	merged := MergeAppEntries(base, updates)
	if len(merged) != 1 {
		t.Fatalf("merged count = %d, want 1: %#v", len(merged), merged)
	}
	if merged[0].TargetPath != filepath.Clean(`C:\Tools\App.exe`) {
		t.Fatalf("target path = %q", merged[0].TargetPath)
	}
	if merged[0].Path != filepath.Clean(`C:\Tools\App.exe`) {
		t.Fatalf("path = %q, want listed exe", merged[0].Path)
	}
}

func TestMergeAppEntriesDeduplicatesShortcutsWithDifferentArguments(t *testing.T) {
	base := []AppEntry{
		{Name: "App One", Path: `C:\Shortcuts\App One.lnk`},
		{Name: "App Two", Path: `C:\Shortcuts\App Two.lnk`},
	}
	updates := []AppEntry{
		{Name: "App One", Path: `C:\Shortcuts\App One.lnk`, TargetPath: `C:\Tools\App.exe`, Arguments: "--one"},
		{Name: "App Two", Path: `C:\Shortcuts\App Two.lnk`, TargetPath: `C:\Tools\App.exe`, Arguments: "--two"},
	}

	merged := MergeAppEntries(base, updates)
	if len(merged) != 1 {
		t.Fatalf("merged count = %d, want 1: %#v", len(merged), merged)
	}
	if merged[0].Path != filepath.Clean(`C:\Tools\App.exe`) {
		t.Fatalf("path = %q, want resolved exe", merged[0].Path)
	}
}

func TestMergeAppEntriesDeduplicatesShortcutsWithSameTargetAndArguments(t *testing.T) {
	base := []AppEntry{
		{Name: "App One", Path: `C:\Shortcuts\App One.lnk`},
		{Name: "App Two", Path: `C:\Shortcuts\App Two.lnk`},
	}
	updates := []AppEntry{
		{Name: "App One", Path: `C:\Shortcuts\App One.lnk`, TargetPath: `C:\Tools\App.exe`, Arguments: "--same"},
		{Name: "App Two", Path: `C:\Shortcuts\App Two.lnk`, TargetPath: `C:\Tools\App.exe`, Arguments: "--same"},
	}

	merged := MergeAppEntries(base, updates)
	if len(merged) != 1 {
		t.Fatalf("merged count = %d, want 1: %#v", len(merged), merged)
	}
	if merged[0].Arguments != "--same" {
		t.Fatalf("arguments = %q, want --same", merged[0].Arguments)
	}
}

func TestMergeAppEntriesSkipsShortcutWhenTargetExecutableIsListed(t *testing.T) {
	base := []AppEntry{
		{Name: "App Shortcut", Path: `C:\Shortcuts\App.lnk`},
		{Name: "App", Path: `C:\Tools\App.exe`, TargetPath: `C:\Tools\App.exe`},
	}
	updates := []AppEntry{
		{Name: "App Shortcut", Path: `C:\Shortcuts\App.lnk`, TargetPath: `C:\Tools\App.exe`, Arguments: "--from-shortcut"},
	}

	merged := MergeAppEntries(base, updates)
	if len(merged) != 1 {
		t.Fatalf("merged count = %d, want 1: %#v", len(merged), merged)
	}
	if merged[0].Path != filepath.Clean(`C:\Tools\App.exe`) {
		t.Fatalf("path = %q, want listed exe", merged[0].Path)
	}
}

func TestMergeAppEntriesKeepsTypedEntriesByKindAndID(t *testing.T) {
	base := []AppEntry{
		{Name: "Settings", Kind: LaunchKindUWP, ID: "windows.immersivecontrolpanel_cw5n1h2txyewy!app", IconSource: `C:\Apps\settings.png`, IconType: IconTypeImage},
		{Name: "Dota 2", Kind: LaunchKindSteam, ID: "570", InstallDir: `A:\SteamLibrary\steamapps\common\dota 2 beta`},
	}
	updates := []AppEntry{
		{Name: "Settings", Kind: LaunchKindUWP, ID: "windows.immersivecontrolpanel_cw5n1h2txyewy!app", IconImage: "data:image/png;base64,AA==", IconSource: `C:\Apps\settings.png`, IconType: IconTypeImage},
	}

	merged := MergeAppEntries(base, updates)
	if len(merged) != 2 {
		t.Fatalf("merged count = %d, want 2: %#v", len(merged), merged)
	}
	settings := merged[1]
	if settings.Kind != LaunchKindUWP || settings.ID == "" || settings.IconImage == "" {
		t.Fatalf("typed UWP entry was not merged by kind/id: %#v", merged)
	}
}

func findTestApp(apps []AppEntry, path string) AppEntry {
	for _, app := range apps {
		if filepath.Clean(app.Path) == filepath.Clean(path) {
			return app
		}
	}
	return AppEntry{}
}
