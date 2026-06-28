//go:build windows

package launcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

type Shortcut struct {
	TargetPath       string
	Arguments        string
	WorkingDirectory string
	IconLocation     string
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

	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script).CombinedOutput()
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
