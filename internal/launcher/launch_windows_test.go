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

func TestQuoteWindowsArg(t *testing.T) {
	got := quoteWindowsArg(`C:\Path With Spaces\tool\`)
	if got != `"C:\Path With Spaces\tool\\"` {
		t.Fatalf("quoted arg = %q", got)
	}
}
