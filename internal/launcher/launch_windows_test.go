//go:build windows

package launcher

import "testing"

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
	previous := queryAssociationCommand
	defer func() { queryAssociationCommand = previous }()
	queryAssociationCommand = func(ext string) (string, error) {
		if ext != ".ahk" {
			t.Fatalf("association extension = %q", ext)
		}
		return `"C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe" "C:\Program Files\AutoHotkey\UX\launcher.ahk" "%1" %*`, nil
	}

	file, params, err := launchCommand(`C:\Scripts\script with spaces.ahk`, `one "two three"`)
	if err != nil {
		t.Fatalf("launchCommand returned error: %v", err)
	}
	if file != `C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe` {
		t.Fatalf("file = %q", file)
	}
	if params != `"C:\Program Files\AutoHotkey\UX\launcher.ahk" "C:\Scripts\script with spaces.ahk" one "two three"` {
		t.Fatalf("params = %q", params)
	}
}

func TestAssociatedScriptKeepsHiddenAndAdminLaunchBehavior(t *testing.T) {
	for _, admin := range []bool{false, true} {
		settings := Settings{
			AppPath:     `C:\Tools\script-host.exe`,
			ScriptPath:  `C:\Scripts\task.ahk`,
			Arguments:   `"C:\Scripts\task.ahk" --flag`,
			StartHidden: true,
			RunAsAdmin:  admin,
			StartIn:     `C:\Scripts`,
		}
		scriptLaunch := isScriptLaunch(settings, settings.AppPath)
		if !scriptLaunch {
			t.Fatalf("associated host was not treated as a script launch (admin=%v)", admin)
		}
		if got := showCommand(settings, scriptLaunch); got != swHide {
			t.Fatalf("show command = %d, want %d (admin=%v)", got, swHide, admin)
		}
		if got := launchWorkingDirectory(settings, settings.AppPath, settings.AppPath); got != `C:\Scripts` {
			t.Fatalf("working directory = %q (admin=%v)", got, admin)
		}
		file, params, err := launchCommand(settings.AppPath, settings.Arguments)
		if err != nil || file != settings.AppPath || params != settings.Arguments {
			t.Fatalf("saved command changed: file=%q params=%q err=%v (admin=%v)", file, params, err, admin)
		}
	}
}
