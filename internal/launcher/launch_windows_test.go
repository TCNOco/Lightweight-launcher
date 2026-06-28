//go:build windows

package launcher

import "testing"

func TestLaunchCommandForScripts(t *testing.T) {
	file, params := launchCommand(`C:\Tools\script.ps1`, "-A 1")
	if file != "powershell.exe" {
		t.Fatalf("file = %q", file)
	}
	if params != `-NoProfile -ExecutionPolicy Bypass -File "C:\Tools\script.ps1" -A 1` {
		t.Fatalf("params = %q", params)
	}

	file, params = launchCommand(`C:\Tools\script.bat`, "")
	if file != "cmd.exe" {
		t.Fatalf("file = %q", file)
	}
	if params != `/c "C:\Tools\script.bat"` {
		t.Fatalf("params = %q", params)
	}
}
