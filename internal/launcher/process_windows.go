//go:build windows

package launcher

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unicode/utf16"
)

func KillExisting(settings Settings) error {
	target, scriptPath, err := killTargetPaths(settings)
	if err != nil {
		return err
	}
	return runKillScript(target, scriptPath, os.Getpid())
}

func killTargetPaths(settings Settings) (string, string, error) {
	target := settings.ResolvedPath
	if target == "" {
		target = settings.AppPath
	}
	target = normalizePath(target)
	if target == "" {
		return "", "", errors.New("missing kill target")
	}
	if settings.LaunchKind == LaunchKindUWP || isUWPShellPath(target) {
		return "", "", errors.New("killing UWP apps is not supported")
	}

	scriptPath := normalizePath(settings.ScriptPath)
	if scriptPath == "" && isScriptExtension(filepath.Ext(target)) {
		scriptPath = target
	}
	if scriptPath != "" {
		target = ""
	}

	return target, scriptPath, nil
}

func runKillScript(targetPath, scriptPath string, currentPID int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	target64 := base64.StdEncoding.EncodeToString([]byte(targetPath))
	script64 := base64.StdEncoding.EncodeToString([]byte(scriptPath))
	command := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$target = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$script = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$current = %d
Get-CimInstance Win32_Process | Where-Object {
  $_.ProcessId -ne $current -and (
    ($target -and $_.ExecutablePath -and [string]::Equals($_.ExecutablePath, $target, [StringComparison]::OrdinalIgnoreCase)) -or
    ($script -and $_.CommandLine -and $_.CommandLine.IndexOf($script, [StringComparison]::OrdinalIgnoreCase) -ge 0)
  )
} | ForEach-Object {
  Stop-Process -Id $_.ProcessId -Force -ErrorAction Stop
}
`, target64, script64, currentPID)

	encodedCommand := base64.StdEncoding.EncodeToString(utf16LE(command))
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodedCommand).CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("kill existing instances: %w: %s", err, trimOutput(out))
	}
	return nil
}

func utf16LE(value string) []byte {
	encoded := utf16.Encode([]rune(value))
	out := make([]byte, 0, len(encoded)*2)
	for _, item := range encoded {
		out = append(out, byte(item), byte(item>>8))
	}
	return out
}
