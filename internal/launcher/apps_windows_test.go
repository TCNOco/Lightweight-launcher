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
