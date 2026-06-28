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
	if merged[0].Path != filepath.Clean(`C:\Shortcuts\App One.lnk`) {
		t.Fatalf("path = %q, want first shortcut", merged[0].Path)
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
