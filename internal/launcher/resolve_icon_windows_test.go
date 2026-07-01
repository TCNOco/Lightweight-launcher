//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSettingsUsesScriptFileIconSourceOnWindows(t *testing.T) {
	cases := []struct {
		name     string
		fileName string
		contents string
	}{
		{name: "powershell", fileName: "script.ps1", contents: "Write-Output 'hello'\n"},
		{name: "batch", fileName: "script.bat", contents: "@echo off\r\n"},
		{name: "command", fileName: "script.cmd", contents: "@echo off\r\n"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), testCase.fileName)
			writeTestFile(t, path, testCase.contents)

			settings, err := ResolveSettings(Settings{AppPath: path})
			if err != nil {
				t.Fatalf("ResolveSettings returned error: %v", err)
			}
			assertScriptIconSource(t, settings, path)
		})
	}
}

func TestResolveSettingsUsesAutoHotkeyScriptFileIconSourceOnWindows(t *testing.T) {
	dir := t.TempDir()
	ahkExe := filepath.Join(dir, "AutoHotkey", "v2", "AutoHotkey64.exe")
	writeTestFile(t, ahkExe, "")
	t.Setenv("ProgramFiles", dir)
	t.Setenv("ProgramW6432", "")
	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("LOCALAPPDATA", "")

	path := filepath.Join(dir, "script.ahk")
	writeTestFile(t, path, "#Requires AutoHotkey v2.0\nMsgBox \"Hello\"")
	settings, err := ResolveSettings(Settings{AppPath: path})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	assertScriptIconSource(t, settings, path)
}

func TestResolveSettingsRefreshesSmallExecutableIconImageOnWindows(t *testing.T) {
	iconSource := filepath.Join(windowsRoot(), "System32", "notepad.exe")
	if _, err := os.Stat(iconSource); err != nil {
		t.Skipf("system icon source not available: %v", err)
	}

	const tinyIcon = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII="
	settings, err := ResolveSettings(Settings{
		AppPath:             filepath.Join(t.TempDir(), "Update.exe"),
		IconImage:           tinyIcon,
		IconSource:          iconSource,
		IconType:            IconTypeExecutable,
		PreferredIconSource: iconSource,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.IconImage == tinyIcon {
		t.Fatal("small cached icon image was reused instead of refreshed")
	}
	if !strings.HasPrefix(settings.IconImage, "data:image/png;base64,") {
		t.Fatalf("icon image prefix = %q", settings.IconImage[:min(len(settings.IconImage), 32)])
	}
}

func assertScriptIconSource(t *testing.T, settings Settings, path string) {
	t.Helper()
	if !samePath(settings.IconSource, path) {
		t.Fatalf("icon source = %q, want script path %q", settings.IconSource, path)
	}
	if settings.IconType != IconTypeExecutable {
		t.Fatalf("icon type = %q", settings.IconType)
	}
	if !strings.HasPrefix(settings.IconImage, "data:image/png;base64,") {
		t.Fatalf("icon image prefix = %q", settings.IconImage[:min(len(settings.IconImage), 32)])
	}
}
