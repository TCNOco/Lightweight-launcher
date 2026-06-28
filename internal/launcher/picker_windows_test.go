//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitialDialogPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	folder, filename := initialDialogPaths(file)
	if folder != dir {
		t.Fatalf("folder = %q, want %q", folder, dir)
	}
	if filename != "app.exe" {
		t.Fatalf("filename = %q", filename)
	}

	folder, filename = initialDialogPaths(dir)
	if folder != dir {
		t.Fatalf("folder = %q, want %q", folder, dir)
	}
	if filename != "" {
		t.Fatalf("filename = %q", filename)
	}
}
