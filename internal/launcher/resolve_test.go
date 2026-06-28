package launcher

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSettingsDefaultsStartIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.exe")
	settings, err := ResolveSettings(Settings{AppPath: path})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.ResolvedPath != filepath.Clean(path) {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.StartIn != filepath.Dir(path) {
		t.Fatalf("start in = %q", settings.StartIn)
	}
}

func TestResolveSettingsPreservesEditedStartIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.exe")
	settings, err := ResolveSettings(Settings{
		AppPath:       path,
		StartIn:       `C:\Custom`,
		StartInEdited: true,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.StartIn != `C:\Custom` {
		t.Fatalf("start in was overwritten: %q", settings.StartIn)
	}
}

func TestResolveSettingsRejectsUnsupportedExtension(t *testing.T) {
	_, err := ResolveSettings(Settings{AppPath: filepath.Join(t.TempDir(), "readme.txt")})
	if err == nil || !strings.Contains(err.Error(), "unsupported file type") {
		t.Fatalf("expected unsupported extension error, got %v", err)
	}
}
