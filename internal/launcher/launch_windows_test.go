//go:build windows

package launcher

import (
	"path/filepath"
	"testing"
)

func TestLaunchCommandForScripts(t *testing.T) {
	file, params, err := launchCommand(`C:\Tools\script.ps1`, `-A "one two"`)
	if err != nil {
		t.Fatalf("launchCommand returned error: %v", err)
	}
	if file != powershellHostPath() {
		t.Fatalf("file = %q", file)
	}
	if params != `-NoProfile -ExecutionPolicy Bypass -File "C:\Tools\script.ps1" "-A" "one two"` {
		t.Fatalf("params = %q", params)
	}

	file, params, err = launchCommand(`C:\Tools\script.bat`, "--flag")
	if err != nil {
		t.Fatalf("launchCommand returned error: %v", err)
	}
	if file != commandPromptHostPath() {
		t.Fatalf("file = %q", file)
	}
	if params != `/D /C call "C:\Tools\script.bat" --flag` {
		t.Fatalf("params = %q", params)
	}
}

func TestShowCommandForHiddenLaunch(t *testing.T) {
	if got := showCommand(Settings{StartHidden: true}, false); got != swShowMinimized {
		t.Fatalf("hidden app show command = %d, want %d", got, swShowMinimized)
	}
	if got := showCommand(Settings{StartHidden: true, StartNoActivate: true}, false); got != swShowMinNoActive {
		t.Fatalf("hidden no-activate app show command = %d, want %d", got, swShowMinNoActive)
	}
	if got := showCommand(Settings{StartHidden: true}, true); got != swHide {
		t.Fatalf("hidden script show command = %d, want %d", got, swHide)
	}
	if got := showCommand(Settings{StartNoActivate: true}, false); got != swShowNoActivate {
		t.Fatalf("no-activate show command = %d, want %d", got, swShowNoActivate)
	}
}

func TestIsScriptLaunch(t *testing.T) {
	if !isScriptLaunch(Settings{ScriptPath: `C:\Tools\script.ps1`}, powershellHostPath()) {
		t.Fatal("resolved script host was not treated as a script launch")
	}
	if !isScriptLaunch(Settings{}, `C:\Tools\script.cmd`) {
		t.Fatal("direct script path was not treated as a script launch")
	}
	if isScriptLaunch(Settings{}, `C:\Tools\app.exe`) {
		t.Fatal("executable was treated as a script launch")
	}
}

func TestQuoteWindowsArg(t *testing.T) {
	got := quoteWindowsArg(`C:\Path With Spaces\tool\`)
	if got != `"C:\Path With Spaces\tool\\"` {
		t.Fatalf("quoted arg = %q", got)
	}
}

func TestLaunchCommandForAutoHotkeyScript(t *testing.T) {
	dir := t.TempDir()
	ahkExe := filepath.Join(dir, "AutoHotkey", "v2", "AutoHotkey64.exe")
	writeTestFile(t, ahkExe, "")
	t.Setenv("ProgramFiles", dir)
	t.Setenv("ProgramW6432", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")

	scriptPath := filepath.Join(dir, "script.ahk")
	writeTestFile(t, scriptPath, "#Requires AutoHotkey v2.0")
	file, params, err := launchCommand(scriptPath, "one two")
	if err != nil {
		t.Fatalf("launchCommand returned error: %v", err)
	}
	if file != filepath.Clean(ahkExe) {
		t.Fatalf("file = %q", file)
	}
	if params != quoteWindowsArg(filepath.Clean(scriptPath))+" one two" {
		t.Fatalf("params = %q", params)
	}
}
