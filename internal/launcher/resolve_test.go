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

func TestResolveSettingsRejectsUnsupportedExtension(t *testing.T) {
	_, err := ResolveSettings(Settings{AppPath: filepath.Join(t.TempDir(), "readme.txt")})
	if err == nil || !strings.Contains(err.Error(), "unsupported file type") {
		t.Fatalf("expected unsupported extension error, got %v", err)
	}
}
