//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractIconImageFromSystemExecutable(t *testing.T) {
	systemRoot := firstNonEmpty(os.Getenv("SystemRoot"), os.Getenv("WINDIR"))
	if systemRoot == "" {
		t.Skip("SystemRoot was not set")
	}
	path := filepath.Join(systemRoot, "System32", "notepad.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("system executable was not available: %v", err)
	}

	image, err := ExtractIconImage(path, 0)
	if err != nil {
		t.Fatalf("ExtractIconImage returned error: %v", err)
	}
	if !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatalf("image prefix = %q", image[:min(len(image), 32)])
	}
}
