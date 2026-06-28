//go:build windows

package launcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Shortcut struct {
	TargetPath       string
	Arguments        string
	WorkingDirectory string
	IconLocation     string
}

type shortcutResult struct {
	Path string
	Shortcut
}

func ResolveShortcut(path string) (Shortcut, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	encodedPath := base64.StdEncoding.EncodeToString([]byte(path))
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$path = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($path)
[PSCustomObject]@{
  TargetPath = $shortcut.TargetPath
  Arguments = $shortcut.Arguments
  WorkingDirectory = $shortcut.WorkingDirectory
  IconLocation = $shortcut.IconLocation
} | ConvertTo-Json -Compress
`, encodedPath)

	out, err := powershellOutput(ctx, script)
	if ctx.Err() != nil {
		return Shortcut{}, ctx.Err()
	}
	if err != nil {
		return Shortcut{}, fmt.Errorf("resolve shortcut: %w: %s", err, trimOutput(out))
	}

	var result Shortcut
	if err := json.Unmarshal(out, &result); err != nil {
		return Shortcut{}, fmt.Errorf("parse shortcut details: %w", err)
	}
	return result, nil
}

func ResolveShortcuts(paths []string) (map[string]Shortcut, error) {
	results := make(map[string]Shortcut, len(paths))
	if len(paths) == 0 {
		return results, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	data, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	encodedPaths := base64.StdEncoding.EncodeToString(data)
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$paths = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s')) | ConvertFrom-Json
$shell = New-Object -ComObject WScript.Shell
$results = foreach ($path in $paths) {
  try {
    $shortcut = $shell.CreateShortcut([string]$path)
    [PSCustomObject]@{
      Path = [string]$path
      TargetPath = $shortcut.TargetPath
      Arguments = $shortcut.Arguments
      WorkingDirectory = $shortcut.WorkingDirectory
      IconLocation = $shortcut.IconLocation
    }
  } catch {
  }
}
@($results) | ConvertTo-Json -Compress
`, encodedPaths)

	out, err := powershellOutput(ctx, script)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("resolve shortcuts: %w: %s", err, trimOutput(out))
	}
	if len(out) == 0 {
		return results, nil
	}

	var records []shortcutResult
	if err := json.Unmarshal(out, &records); err != nil {
		return nil, fmt.Errorf("parse shortcut details: %w", err)
	}
	for _, record := range records {
		if record.Path == "" {
			continue
		}
		results[strings.ToLower(filepath.Clean(record.Path))] = record.Shortcut
	}
	return results, nil
}

func powershellOutput(ctx context.Context, script string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return cmd.CombinedOutput()
}
