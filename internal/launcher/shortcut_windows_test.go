//go:build windows

package launcher

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResolveShortcut(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.exe")
	if err := os.WriteFile(target, []byte("placeholder"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	shortcutPath := filepath.Join(dir, "target.lnk")
	args := "--one two"
	workingDir := filepath.Join(dir, "work")
	if err := os.Mkdir(workingDir, 0o755); err != nil {
		t.Fatalf("make working dir: %v", err)
	}
	if err := createShortcut(shortcutPath, target, args, workingDir); err != nil {
		t.Fatalf("create shortcut: %v", err)
	}

	shortcut, err := ResolveShortcut(shortcutPath)
	if err != nil {
		t.Fatalf("ResolveShortcut returned error: %v", err)
	}
	if filepath.Clean(shortcut.TargetPath) != filepath.Clean(target) {
		t.Fatalf("target = %q", shortcut.TargetPath)
	}
	if shortcut.Arguments != args {
		t.Fatalf("arguments = %q", shortcut.Arguments)
	}
	if filepath.Clean(shortcut.WorkingDirectory) != filepath.Clean(workingDir) {
		t.Fatalf("working directory = %q", shortcut.WorkingDirectory)
	}
}

func TestResolveSettingsExpandsShortcutIntoLaunchSettings(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.exe")
	if err := os.WriteFile(target, []byte("placeholder"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	shortcutPath := filepath.Join(dir, "target.lnk")
	args := `-NoProfile -ExecutionPolicy Bypass -Command "iex (irm ahk.tc.ht)"`
	workingDir := filepath.Join(dir, "Desktop")
	if err := os.Mkdir(workingDir, 0o755); err != nil {
		t.Fatalf("make working dir: %v", err)
	}
	if err := createShortcut(shortcutPath, target, args, workingDir); err != nil {
		t.Fatalf("create shortcut: %v", err)
	}

	settings, err := ResolveSettings(Settings{AppPath: shortcutPath})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.AppPath != filepath.Clean(target) {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != filepath.Clean(target) {
		t.Fatalf("resolved path = %q", settings.ResolvedPath)
	}
	if settings.Arguments != args {
		t.Fatalf("arguments = %q", settings.Arguments)
	}
	if settings.StartIn != filepath.Clean(workingDir) {
		t.Fatalf("start in = %q", settings.StartIn)
	}
}

func createShortcut(shortcutPath, targetPath, args, workingDir string) error {
	shortcut64 := base64.StdEncoding.EncodeToString([]byte(shortcutPath))
	target64 := base64.StdEncoding.EncodeToString([]byte(targetPath))
	args64 := base64.StdEncoding.EncodeToString([]byte(args))
	working64 := base64.StdEncoding.EncodeToString([]byte(workingDir))
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$shortcutPath = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$targetPath = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$arguments = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$workingDir = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($shortcutPath)
$shortcut.TargetPath = $targetPath
$shortcut.Arguments = $arguments
$shortcut.WorkingDirectory = $workingDir
$shortcut.Save()
`, shortcut64, target64, args64, working64)

	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, trimOutput(out))
	}
	return nil
}
