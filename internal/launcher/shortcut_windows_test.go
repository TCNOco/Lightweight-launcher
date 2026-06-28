//go:build windows

package launcher

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestResolveShortcutsHandlesSingleShortcut(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.exe")
	if err := os.WriteFile(target, []byte("placeholder"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	shortcutPath := filepath.Join(dir, "target.lnk")
	args := "--single"
	workingDir := filepath.Join(dir, "work")
	if err := os.Mkdir(workingDir, 0o755); err != nil {
		t.Fatalf("make working dir: %v", err)
	}
	if err := createShortcut(shortcutPath, target, args, workingDir); err != nil {
		t.Fatalf("create shortcut: %v", err)
	}

	shortcuts, err := ResolveShortcuts([]string{shortcutPath})
	if err != nil {
		t.Fatalf("ResolveShortcuts returned error: %v", err)
	}
	shortcut, ok := shortcuts[strings.ToLower(filepath.Clean(shortcutPath))]
	if !ok {
		t.Fatalf("shortcut was not returned: %#v", shortcuts)
	}
	if filepath.Clean(shortcut.TargetPath) != filepath.Clean(target) {
		t.Fatalf("target = %q", shortcut.TargetPath)
	}
	if shortcut.Arguments != args {
		t.Fatalf("arguments = %q", shortcut.Arguments)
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

func TestResolveShortcutsHandlesLargeBatches(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.exe")
	if err := os.WriteFile(target, []byte("placeholder"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	shortcutDir := filepath.Join(dir, "shortcuts")
	if err := os.Mkdir(shortcutDir, 0o755); err != nil {
		t.Fatalf("make shortcut dir: %v", err)
	}

	paths := make([]string, 0, shortcutResolveBatchSize+2)
	specs := make([]testShortcutSpec, 0, shortcutResolveBatchSize+2)
	for i := 0; i < shortcutResolveBatchSize+2; i++ {
		shortcutPath := filepath.Join(shortcutDir, fmt.Sprintf("target-%02d.lnk", i))
		paths = append(paths, shortcutPath)
		specs = append(specs, testShortcutSpec{Path: shortcutPath, Arguments: fmt.Sprintf("--item=%d", i)})
	}
	if err := createShortcuts(specs, target, dir); err != nil {
		t.Fatalf("create shortcuts: %v", err)
	}

	shortcuts, err := ResolveShortcuts(paths)
	if err != nil {
		t.Fatalf("ResolveShortcuts returned error: %v", err)
	}
	if len(shortcuts) != len(paths) {
		t.Fatalf("shortcut count = %d, want %d", len(shortcuts), len(paths))
	}
}

type testShortcutSpec struct {
	Path      string
	Arguments string
}

func createShortcuts(shortcuts []testShortcutSpec, targetPath, workingDir string) error {
	data, err := json.Marshal(shortcuts)
	if err != nil {
		return err
	}
	shortcuts64 := base64.StdEncoding.EncodeToString(data)
	target64 := base64.StdEncoding.EncodeToString([]byte(targetPath))
	working64 := base64.StdEncoding.EncodeToString([]byte(workingDir))
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$shortcuts = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s')) | ConvertFrom-Json
$targetPath = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$workingDir = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$shell = New-Object -ComObject WScript.Shell
foreach ($item in $shortcuts) {
  $shortcut = $shell.CreateShortcut([string]$item.Path)
  $shortcut.TargetPath = $targetPath
  $shortcut.Arguments = [string]$item.Arguments
  $shortcut.WorkingDirectory = $workingDir
  $shortcut.Save()
}
`, shortcuts64, target64, working64)

	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, trimOutput(out))
	}
	return nil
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
