//go:build windows

package launcher

import "testing"

func TestKillTargetPathsForWrappedScript(t *testing.T) {
	target, scriptPath, err := killTargetPaths(Settings{
		AppPath:      powershellHostPath(),
		ResolvedPath: powershellHostPath(),
		ScriptPath:   `C:\Tools\script.ps1`,
	})
	if err != nil {
		t.Fatalf("killTargetPaths returned error: %v", err)
	}
	if target != "" {
		t.Fatalf("target = %q", target)
	}
	if scriptPath != `C:\Tools\script.ps1` {
		t.Fatalf("script path = %q", scriptPath)
	}
}

func TestKillTargetPathsForExecutable(t *testing.T) {
	target, scriptPath, err := killTargetPaths(Settings{AppPath: `C:\Tools\app.exe`})
	if err != nil {
		t.Fatalf("killTargetPaths returned error: %v", err)
	}
	if target != `C:\Tools\app.exe` {
		t.Fatalf("target = %q", target)
	}
	if scriptPath != "" {
		t.Fatalf("script path = %q", scriptPath)
	}
}
