//go:build windows

package launcher

import (
	"context"
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func PickAppPath(initial string) (string, error) {
	script := pickerScript(initial, `
$dialog = New-Object System.Windows.Forms.OpenFileDialog
$dialog.Title = 'Choose app, shortcut, or script'
$dialog.Filter = 'Programs and scripts (*.exe;*.lnk;*.ps1;*.bat;*.cmd)|*.exe;*.lnk;*.ps1;*.bat;*.cmd|All files (*.*)|*.*'
$dialog.CheckFileExists = $true
$dialog.Multiselect = $false
if (-not [string]::IsNullOrWhiteSpace($initial)) {
  if (Test-Path -LiteralPath $initial -PathType Leaf) {
    $dialog.InitialDirectory = [IO.Path]::GetDirectoryName($initial)
    $dialog.FileName = [IO.Path]::GetFileName($initial)
  } elseif (Test-Path -LiteralPath $initial -PathType Container) {
    $dialog.InitialDirectory = $initial
  }
}
$result = $dialog.ShowDialog($owner)
if ($result -eq [System.Windows.Forms.DialogResult]::OK) {
  [Console]::Out.Write($dialog.FileName)
}
$dialog.Dispose()
`)
	return runPickerScript(script)
}

func PickFolder(initial string) (string, error) {
	script := pickerScript(initial, `
$dialog = New-Object System.Windows.Forms.FolderBrowserDialog
$dialog.Description = 'Choose startup folder'
$dialog.ShowNewFolderButton = $true
if (-not [string]::IsNullOrWhiteSpace($initial) -and (Test-Path -LiteralPath $initial -PathType Container)) {
  $dialog.SelectedPath = $initial
}
$result = $dialog.ShowDialog($owner)
if ($result -eq [System.Windows.Forms.DialogResult]::OK) {
  [Console]::Out.Write($dialog.SelectedPath)
}
$dialog.Dispose()
`)
	return runPickerScript(script)
}

func pickerScript(initial, body string) string {
	encodedInitial := base64.StdEncoding.EncodeToString([]byte(initial))
	return fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$initial = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('%s'))
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.ShowInTaskbar = $false
$owner.WindowState = [System.Windows.Forms.FormWindowState]::Minimized
%s
$owner.Dispose()
`, encodedInitial, body)
}

func runPickerScript(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("open native picker: %w: %s", err, trimOutput(out))
	}
	return strings.TrimSpace(string(out)), nil
}
