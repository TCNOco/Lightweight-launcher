//go:build windows

package launcher

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAppxManifestLogosUsesMatchingApplication(t *testing.T) {
	manifest := `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
  <Properties>
    <Logo>Assets\StoreLogo.png</Logo>
  </Properties>
  <Applications>
    <Application Id="Ignored">
      <uap:VisualElements Square44x44Logo="Assets\IgnoredLogo.png" />
    </Application>
    <Application Id="MainApp">
      <uap:VisualElements Square44x44Logo="Assets\AppLogo.png" Square150x150Logo="Assets\AppTile.png" />
    </Application>
  </Applications>
</Package>`

	logos, err := parseAppxManifestLogos([]byte(manifest), "MainApp")
	if err != nil {
		t.Fatalf("parseAppxManifestLogos returned error: %v", err)
	}
	if len(logos) != 3 {
		t.Fatalf("logo count = %d, want 3: %#v", len(logos), logos)
	}
	if logos[0] != `Assets\AppLogo.png` || logos[1] != `Assets\AppTile.png` || logos[2] != `Assets\StoreLogo.png` {
		t.Fatalf("unexpected logos: %#v", logos)
	}
}

func TestBuildUWPEntriesUsesManifestLogoCandidate(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "WindowsApps", "Example")
	assetDir := filepath.Join(installDir, "Assets")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("make asset dir: %v", err)
	}

	manifest := `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
  <Applications>
    <Application Id="MainApp">
      <uap:VisualElements Square44x44Logo="Assets\AppLogo.png" />
    </Application>
  </Applications>
</Package>`
	writeTestFile(t, filepath.Join(installDir, "AppxManifest.xml"), manifest)
	writePNGFile(t, filepath.Join(assetDir, "AppLogo.scale-200.png"))

	entries := buildUWPEntries(
		[]uwpStartApp{{Name: "Example App", AppID: "Example.Package_123abc!MainApp"}},
		[]uwpPackage{{PackageFamilyName: "Example.Package_123abc", InstallLocation: installDir}},
	)
	if len(entries) != 1 {
		t.Fatalf("entry count = %d, want 1: %#v", len(entries), entries)
	}

	entry := entries[0]
	if entry.Kind != LaunchKindUWP {
		t.Fatalf("kind = %q", entry.Kind)
	}
	if entry.ID != "Example.Package_123abc!MainApp" {
		t.Fatalf("id = %q", entry.ID)
	}
	if entry.Path != uwpShellPath(entry.ID) {
		t.Fatalf("path = %q", entry.Path)
	}
	if entry.TargetPath != entry.Path {
		t.Fatalf("target path = %q", entry.TargetPath)
	}
	if entry.InstallDir != filepath.Clean(installDir) {
		t.Fatalf("install dir = %q", entry.InstallDir)
	}
	if entry.IconSource != filepath.Clean(filepath.Join(assetDir, "AppLogo.scale-200.png")) {
		t.Fatalf("icon source = %q", entry.IconSource)
	}
	if entry.IconType != IconTypeImage {
		t.Fatalf("icon type = %q", entry.IconType)
	}
}

func TestResolveSettingsForUWPApp(t *testing.T) {
	iconPath := filepath.Join(t.TempDir(), "Assets", "Icon.png")
	writePNGFile(t, iconPath)

	settings, err := ResolveSettings(Settings{
		LaunchKind:          LaunchKindUWP,
		UWPAppID:            "Example.Package_123abc!MainApp",
		PreferredIconSource: iconPath,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.AppPath != uwpShellPath("Example.Package_123abc!MainApp") {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != settings.AppPath {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.UWPPackageFamily != "Example.Package_123abc" {
		t.Fatalf("package family = %q", settings.UWPPackageFamily)
	}
	if settings.StartIn != "" {
		t.Fatalf("start in = %q, want empty", settings.StartIn)
	}
	if settings.IconType != IconTypeImage {
		t.Fatalf("icon type = %q", settings.IconType)
	}
	if !strings.HasPrefix(settings.IconImage, "data:image/png;base64,") {
		t.Fatalf("icon image was not generated: %q", settings.IconImage)
	}
}

func TestLaunchHelpersForUWP(t *testing.T) {
	appPath := uwpShellPath("Example.Package_123abc!MainApp")
	if got := launchWorkingDirectory(Settings{LaunchKind: LaunchKindUWP, StartIn: `C:\Temp`}, appPath, appPath); got != "" {
		t.Fatalf("launch working dir = %q, want empty", got)
	}
	if _, _, err := killTargetPaths(Settings{LaunchKind: LaunchKindUWP, AppPath: appPath}); err == nil {
		t.Fatal("killTargetPaths unexpectedly allowed a UWP target")
	}
}

func writePNGFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("make png dir: %v", err)
	}

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer file.Close()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 0x33, G: 0x99, B: 0xcc, A: 0xff})
		}
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}
