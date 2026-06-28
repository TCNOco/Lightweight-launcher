package bundle

import (
	"encoding/json"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestManifestInstallAssets(t *testing.T) {
	root := repoRoot(t)
	manifestPath := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	var manifest struct {
		Name         string `json:"Name"`
		Category     string `json:"Category"`
		CategoryIcon string `json:"CategoryIcon"`
		Icon         string `json:"Icon"`
		Actions      []struct {
			Icon   string `json:"Icon"`
			States []struct {
				Image string `json:"Image"`
			} `json:"States"`
		} `json:"Actions"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	if manifest.Category != manifest.Name {
		t.Fatalf("category = %q, name = %q", manifest.Category, manifest.Name)
	}
	if manifest.CategoryIcon == "" {
		t.Fatal("manifest is missing CategoryIcon")
	}
	if len(manifest.Actions) != 1 || len(manifest.Actions[0].States) != 1 {
		t.Fatalf("unexpected action/state count: %#v", manifest.Actions)
	}

	assertPNGSize(t, root, manifest.Icon, 28, 28)
	assertPNGSize(t, root, manifest.Icon+"@2x", 56, 56)
	assertPNGSize(t, root, manifest.CategoryIcon, 28, 28)
	assertPNGSize(t, root, manifest.CategoryIcon+"@2x", 56, 56)
	assertPNGSize(t, root, manifest.Actions[0].Icon, 20, 20)
	assertPNGSize(t, root, manifest.Actions[0].Icon+"@2x", 40, 40)
	assertPNGSize(t, root, manifest.Actions[0].States[0].Image, 72, 72)
	assertPNGSize(t, root, manifest.Actions[0].States[0].Image+"@2x", 144, 144)
}

func assertPNGSize(t *testing.T, root, manifestPath string, wantWidth, wantHeight int) {
	t.Helper()
	path := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", manifestPath+".png")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if config.Width != wantWidth || config.Height != wantHeight {
		t.Fatalf("%s size = %dx%d, want %dx%d", path, config.Width, config.Height, wantWidth, wantHeight)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}
