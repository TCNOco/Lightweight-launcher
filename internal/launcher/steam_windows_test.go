//go:build windows

package launcher

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteamLaunchURINormalizesAppID(t *testing.T) {
	if got := SteamLaunchURI(" steam://rungameid/570?x=1 "); got != "steam://rungameid/570" {
		t.Fatalf("launch uri = %q", got)
	}
	if got := SteamLaunchURI("abc"); got != "" {
		t.Fatalf("invalid launch uri = %q", got)
	}
}

func TestParseSteamLibraryFoldersSupportsNestedVDF(t *testing.T) {
	data := []byte(encodeSteamLibraryFoldersForTest(`A:\SteamLibrary`, `D:\SteamLibrary`))
	roots := parseSteamLibraryFolders(data)
	if len(roots) != 2 {
		t.Fatalf("root count = %d, want 2: %#v", len(roots), roots)
	}
	if roots[0] != `A:\SteamLibrary` || roots[1] != `D:\SteamLibrary` {
		t.Fatalf("roots = %#v", roots)
	}
}

func TestSteamEntriesFromRootFindsInstalledGamesAndSkipsRedistributables(t *testing.T) {
	root := t.TempDir()
	library := filepath.Join(t.TempDir(), "SteamLibrary")
	makeSteamLibrary(t, root)
	makeSteamLibrary(t, library)
	writeTestFile(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), encodeSteamLibraryFoldersForTest(library))
	writeTestFile(t, filepath.Join(library, "steamapps", "appmanifest_570.acf"), encodeSteamManifestForTest("570", "Dota 2", "dota 2 beta", "4", "100"))
	writeTestFile(t, filepath.Join(library, "steamapps", "appmanifest_228980.acf"), encodeSteamManifestForTest("228980", "Steamworks Common Redistributables", "Steamworks Shared", "4", "100"))
	writeTestFile(t, filepath.Join(library, "steamapps", "appmanifest_999.acf"), encodeSteamManifestForTest("999", "Not Installed", "missing", "0", "0"))
	writeTestPNG(t, filepath.Join(root, "appcache", "librarycache", "570", "header.png"))

	entries := steamEntriesFromRoot(root)
	if len(entries) != 1 {
		t.Fatalf("entry count = %d, want 1: %#v", len(entries), entries)
	}
	entry := entries[0]
	if entry.Kind != LaunchKindSteam || entry.ID != "570" || entry.Path != "steam://rungameid/570" {
		t.Fatalf("unexpected Steam entry identity: %#v", entry)
	}
	wantInstallDir := filepath.Clean(filepath.Join(library, "steamapps", "common", "dota 2 beta"))
	if entry.InstallDir != wantInstallDir || entry.StartIn != wantInstallDir {
		t.Fatalf("install dir = %q start in = %q, want %q", entry.InstallDir, entry.StartIn, wantInstallDir)
	}
	if entry.IconType != IconTypeImage || !strings.HasSuffix(entry.IconSource, filepath.Join("570", "header.png")) {
		t.Fatalf("icon fields = %#v", entry)
	}

	icons := StreamCatalogIcons(LaunchKindSteam, entries, nil)
	if len(icons) != 1 {
		t.Fatalf("icon count = %d, want 1: %#v", len(icons), icons)
	}
	if !strings.HasPrefix(icons[0].IconImage, "data:image/png;base64,") {
		t.Fatalf("icon image = %q", icons[0].IconImage)
	}
}

func TestSteamEntryFromManifestRejectsToolsAndUninstalledApps(t *testing.T) {
	dir := t.TempDir()
	makeSteamLibrary(t, dir)

	toolManifest := filepath.Join(dir, "steamapps", "appmanifest_1.acf")
	writeTestFile(t, toolManifest, encodeSteamManifestForTest("1", "Dedicated Server", "server", "4", "100"))
	if entry, ok := steamEntryFromManifest(dir, dir, toolManifest); ok {
		t.Fatalf("tool manifest should be skipped: %#v", entry)
	}

	uninstalledManifest := filepath.Join(dir, "steamapps", "appmanifest_2.acf")
	writeTestFile(t, uninstalledManifest, encodeSteamManifestForTest("2", "Game", "game", "0", "0"))
	if entry, ok := steamEntryFromManifest(dir, dir, uninstalledManifest); ok {
		t.Fatalf("uninstalled manifest should be skipped: %#v", entry)
	}
}

func TestResolveSettingsForSteamUsesURIAndInstallDir(t *testing.T) {
	iconPath := filepath.Join(t.TempDir(), "620", "header.png")
	writeTestPNG(t, iconPath)

	settings, err := ResolveSettings(Settings{
		LaunchKind:      LaunchKindSteam,
		SteamAppID:      "620",
		SteamInstallDir: `C:\Games\Steam\steamapps\common\Portal 2`,
		IconSource:      iconPath,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.AppPath != SteamLaunchURI("620") {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != SteamLaunchURI("620") {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.StartIn != filepath.Clean(`C:\Games\Steam\steamapps\common\Portal 2`) {
		t.Fatalf("start in = %q", settings.StartIn)
	}
	if settings.IconType != IconTypeImage {
		t.Fatalf("icon type = %q", settings.IconType)
	}
	if !strings.HasPrefix(settings.IconImage, "data:image/png;base64,") {
		t.Fatalf("icon image = %q", settings.IconImage)
	}
}

func TestInstallDirForSettingsPrefersSteamInstallDir(t *testing.T) {
	dir := installDirForSettings(Settings{
		LaunchKind:      LaunchKindSteam,
		SteamInstallDir: `C:\Games\Steam\steamapps\common\Portal 2`,
		AppPath:         SteamLaunchURI("620"),
	})
	if dir != filepath.Clean(`C:\Games\Steam\steamapps\common\Portal 2`) {
		t.Fatalf("install dir = %q", dir)
	}
}

func makeSteamLibrary(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "steamapps", "common"), 0o755); err != nil {
		t.Fatalf("make steam library: %v", err)
	}
}

func encodeSteamManifestForTest(appID, name, installDir, stateFlags, sizeOnDisk string) string {
	return fmt.Sprintf(`"AppState"
{
	"appid"		"%s"
	"name"		"%s"
	"installdir"		"%s"
	"StateFlags"		"%s"
	"SizeOnDisk"		"%s"
}
`, appID, name, installDir, stateFlags, sizeOnDisk)
}

func encodeSteamLibraryFoldersForTest(paths ...string) string {
	entries := make([]string, 0, len(paths))
	for index, path := range paths {
		entries = append(entries, fmt.Sprintf(`"%d"
		{
			"path"		"%s"
		}`, index+1, steamVDFEscape(path)))
	}
	return "\"libraryfolders\"\n{\n" + strings.Join(entries, "\n") + "\n}\n"
}

func steamVDFEscape(value string) string {
	return strings.ReplaceAll(value, `\`, `\\`)
}

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	writeTestFile(t, path, "")

	file, err := os.Create(filepath.Clean(path))
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer file.Close()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	img.Set(1, 1, color.RGBA{R: 0, G: 120, B: 255, A: 255})
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}
