package launcher

import (
	"os"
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
	if settings.UseAppIcon == nil || !*settings.UseAppIcon {
		t.Fatal("use app icon should default to true")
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

func TestResolveSettingsWrapsPowerShellScript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.ps1")
	settings, err := ResolveSettings(Settings{
		AppPath:   path,
		Arguments: `-Name "one two"`,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}

	cleanPath := filepath.Clean(path)
	expectedArgs := "-NoProfile -ExecutionPolicy Bypass -File " + quoteWindowsArg(cleanPath) + ` -Name "one two"`
	if settings.AppPath != powershellHostPath() {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != powershellHostPath() {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.ScriptPath != cleanPath {
		t.Fatalf("script path = %q", settings.ScriptPath)
	}
	if settings.Arguments != expectedArgs {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
	if settings.StartIn != filepath.Dir(cleanPath) {
		t.Fatalf("start in = %q", settings.StartIn)
	}

	again, err := ResolveSettings(settings)
	if err != nil {
		t.Fatalf("second ResolveSettings returned error: %v", err)
	}
	if again.Arguments != expectedArgs {
		t.Fatalf("second resolve arguments = %q", again.Arguments)
	}
	if again.ScriptPath != cleanPath {
		t.Fatalf("second resolve script path = %q", again.ScriptPath)
	}
	if again.StartIn != filepath.Dir(cleanPath) {
		t.Fatalf("second resolve start in = %q", again.StartIn)
	}
}

func TestResolveSettingsWrapsBatchScript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.bat")
	settings, err := ResolveSettings(Settings{
		AppPath:   path,
		Arguments: "--flag",
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}

	cleanPath := filepath.Clean(path)
	expectedArgs := "/D /C call " + quoteWindowsArg(cleanPath) + " --flag"
	if settings.AppPath != commandPromptHostPath() {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != commandPromptHostPath() {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.ScriptPath != cleanPath {
		t.Fatalf("script path = %q", settings.ScriptPath)
	}
	if settings.Arguments != expectedArgs {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
	if settings.StartIn != filepath.Dir(cleanPath) {
		t.Fatalf("start in = %q", settings.StartIn)
	}
}

func TestResolveSettingsWrapsAutoHotkeyV2Script(t *testing.T) {
	dir := t.TempDir()
	installRoot := filepath.Join(dir, "AutoHotkey")
	ahkExe := filepath.Join(installRoot, "v2", "AutoHotkey64.exe")
	writeTestFile(t, ahkExe, "")
	t.Setenv("ProgramFiles", dir)
	t.Setenv("ProgramW6432", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")

	path := filepath.Join(dir, "script.ahk")
	writeTestFile(t, path, "#Requires AutoHotkey v2.0\nMsgBox \"Hello\"")
	settings, err := ResolveSettings(Settings{
		AppPath:   path,
		Arguments: "one two",
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}

	cleanPath := filepath.Clean(path)
	expectedArgs := quoteWindowsArg(cleanPath) + " one two"
	if settings.AppPath != filepath.Clean(ahkExe) {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != filepath.Clean(ahkExe) {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.ScriptPath != cleanPath {
		t.Fatalf("script path = %q", settings.ScriptPath)
	}
	if settings.Arguments != expectedArgs {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
	if settings.StartIn != filepath.Dir(cleanPath) {
		t.Fatalf("start in = %q", settings.StartIn)
	}
}

func TestResolveSettingsWrapsAutoHotkeyV1Script(t *testing.T) {
	dir := t.TempDir()
	installRoot := filepath.Join(dir, "AutoHotkey")
	v2Exe := filepath.Join(installRoot, "v2", "AutoHotkey64.exe")
	v1Exe := filepath.Join(installRoot, "v1.1", "AutoHotkeyU64.exe")
	writeTestFile(t, v2Exe, "")
	writeTestFile(t, v1Exe, "")
	t.Setenv("ProgramFiles", dir)
	t.Setenv("ProgramW6432", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")

	path := filepath.Join(dir, "script.ahk")
	writeTestFile(t, path, "#Requires AutoHotkey v1.1\nMsgBox, Hello")
	settings, err := ResolveSettings(Settings{AppPath: path})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}

	if settings.AppPath != filepath.Clean(v1Exe) {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != filepath.Clean(v1Exe) {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.Arguments != quoteWindowsArg(filepath.Clean(path)) {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
}

func TestResolveSettingsClearsGeneratedScriptArgumentsWhenSwitchingToExecutable(t *testing.T) {
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "script.ps1")
	exePath := filepath.Join(dir, "app.exe")
	generatedArgs := scriptHostArguments(".ps1", scriptPath, "")

	settings, err := ResolveSettings(Settings{
		AppPath:    exePath,
		ScriptPath: scriptPath,
		Arguments:  generatedArgs,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.ScriptPath != "" {
		t.Fatalf("script path = %q", settings.ScriptPath)
	}
	if settings.Arguments != "" {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
}

func TestResolveSettingsClearsIconWhenDisabled(t *testing.T) {
	enabled := false
	settings, err := ResolveSettings(Settings{
		AppPath:    filepath.Join(t.TempDir(), "app.exe"),
		UseAppIcon: &enabled,
		IconImage:  "data:image/png;base64,old",
		IconSource: `C:\Old\app.exe`,
		IconIndex:  2,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.IconImage != "" || settings.IconSource != "" || settings.IconIndex != 0 {
		t.Fatalf("icon fields were not cleared: %#v", settings)
	}
	if settings.UseAppIcon == nil || *settings.UseAppIcon {
		t.Fatal("disabled app icon setting was not preserved")
	}
}

func TestResolveSettingsUsesPreferredIconSourceForExecutable(t *testing.T) {
	iconSource := filepath.Join(windowsRoot(), "System32", "notepad.exe")
	if _, err := os.Stat(iconSource); err != nil {
		t.Skipf("system icon source not available: %v", err)
	}

	settings, err := ResolveSettings(Settings{
		AppPath:             filepath.Join(t.TempDir(), "Update.exe"),
		PreferredIconSource: iconSource,
		PreferredIconIndex:  0,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if !samePath(settings.IconSource, iconSource) {
		t.Fatalf("icon source = %q, want preferred source %q", settings.IconSource, iconSource)
	}
	if settings.IconImage == "" {
		t.Fatal("preferred icon image was not extracted")
	}
}

func TestDefaultIconSourceForPathIncludesScripts(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"app.exe", "script.ps1", "script.bat", "script.cmd", "script.ahk"} {
		path := filepath.Join(dir, name)
		source := defaultIconSourceForPath(path)
		if !samePath(source, path) {
			t.Fatalf("default icon source for %s = %q", name, source)
		}
	}

	if source := defaultIconSourceForPath(filepath.Join(dir, "readme.txt")); source != "" {
		t.Fatalf("txt icon source = %q", source)
	}
}

func TestShortcutIconSourceFallsBackToScriptTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "script.ps1")
	source, index := shortcutIconSource(Shortcut{}, target)
	if !samePath(source, target) {
		t.Fatalf("shortcut icon source = %q", source)
	}
	if index != 0 {
		t.Fatalf("shortcut icon index = %d", index)
	}
}

func TestParseIconLocation(t *testing.T) {
	path, index, ok := parseIconLocation(`"%SystemRoot%\System32\shell32.dll",42`)
	if !ok {
		t.Fatal("quoted icon location was not parsed")
	}
	if !strings.HasSuffix(strings.ToLower(path), `\system32\shell32.dll`) {
		t.Fatalf("path = %q", path)
	}
	if index != 42 {
		t.Fatalf("index = %d", index)
	}

	path, index, ok = parseIconLocation(`C:\Tools\App, With Comma.exe`)
	if !ok {
		t.Fatal("plain icon location was not parsed")
	}
	if path != filepath.Clean(`C:\Tools\App, With Comma.exe`) {
		t.Fatalf("path = %q", path)
	}
	if index != 0 {
		t.Fatalf("index = %d", index)
	}
}

func TestResolveSettingsRejectsUnsupportedExtension(t *testing.T) {
	_, err := ResolveSettings(Settings{AppPath: filepath.Join(t.TempDir(), "readme.txt")})
	if err == nil || !strings.Contains(err.Error(), "unsupported file type") {
		t.Fatalf("expected unsupported extension error, got %v", err)
	}
}

func writeTestFile(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("make test file dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}
}
