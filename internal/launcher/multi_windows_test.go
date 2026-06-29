//go:build windows

package launcher

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSettingsForCommandBuildsShellArguments(t *testing.T) {
	t.Setenv("LL_TEST_VALUE", "hello")
	t.Setenv("LL_TEST_START", `C:\LaunchRoot`)

	cmdSettings, err := ResolveSettings(Settings{
		LaunchKind:    LaunchKindCommand,
		CommandShell:  CommandShellCMD,
		Command:       "echo %LL_TEST_VALUE%",
		StartIn:       `%LL_TEST_START%`,
		StartInEdited: true,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if cmdSettings.AppPath != commandPromptHostPath() || cmdSettings.ResolvedPath != commandPromptHostPath() {
		t.Fatalf("cmd host paths = %q %q", cmdSettings.AppPath, cmdSettings.ResolvedPath)
	}
	if cmdSettings.Command != "echo hello" {
		t.Fatalf("command = %q", cmdSettings.Command)
	}
	if cmdSettings.Arguments != `/S /C "echo hello"` {
		t.Fatalf("cmd arguments = %q", cmdSettings.Arguments)
	}
	if cmdSettings.StartIn != filepath.Clean(`C:\LaunchRoot`) {
		t.Fatalf("start in = %q", cmdSettings.StartIn)
	}

	powerShellSettings, err := ResolveSettings(Settings{
		LaunchKind:   LaunchKindCommand,
		CommandShell: CommandShellPowerShell,
		Command:      "Write-Output $env:LL_TEST_VALUE; Write-Output %LL_TEST_VALUE%",
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if powerShellSettings.AppPath != powershellHostPath() {
		t.Fatalf("powershell host = %q", powerShellSettings.AppPath)
	}
	if powerShellSettings.Command != "Write-Output $env:LL_TEST_VALUE; Write-Output hello" {
		t.Fatalf("powershell command = %q", powerShellSettings.Command)
	}
	if powerShellSettings.Arguments != `-NoProfile -ExecutionPolicy Bypass -Command "Write-Output $env:LL_TEST_VALUE; Write-Output hello"` {
		t.Fatalf("powershell arguments = %q", powerShellSettings.Arguments)
	}
}

func TestResolveSettingsForMultiLaunchResolvesSteps(t *testing.T) {
	t.Setenv("LL_TEST_ARGUMENT", "expanded")

	settings, err := ResolveSettings(Settings{
		LaunchKind: LaunchKindMulti,
		LaunchSteps: []LaunchStep{
			{
				ID:           "first",
				DelayAfterMs: -20,
				Settings: Settings{
					LaunchKind:   LaunchKindCommand,
					CommandShell: CommandShellCMD,
					Command:      "echo first",
				},
			},
			{
				Settings: Settings{
					AppPath:   `%SystemRoot%\System32\notepad.exe`,
					Arguments: "--value=%LL_TEST_ARGUMENT%",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.LaunchKind != LaunchKindMulti {
		t.Fatalf("launch kind = %q", settings.LaunchKind)
	}
	if len(settings.LaunchSteps) != 2 {
		t.Fatalf("step count = %d", len(settings.LaunchSteps))
	}
	if settings.LaunchSteps[0].DelayAfterMs != 0 {
		t.Fatalf("negative delay was not clamped: %d", settings.LaunchSteps[0].DelayAfterMs)
	}
	if settings.LaunchSteps[0].Settings.LaunchKind != LaunchKindCommand {
		t.Fatalf("first step = %#v", settings.LaunchSteps[0].Settings)
	}
	if settings.LaunchSteps[1].ID == "" {
		t.Fatal("missing generated step id")
	}
	if settings.LaunchSteps[1].Settings.LaunchKind != LaunchKindProcess {
		t.Fatalf("second step kind = %q", settings.LaunchSteps[1].Settings.LaunchKind)
	}
	if settings.LaunchSteps[1].Settings.Arguments != "--value=expanded" {
		t.Fatalf("arguments = %q", settings.LaunchSteps[1].Settings.Arguments)
	}
	if !strings.HasSuffix(strings.ToLower(settings.LaunchSteps[1].Settings.AppPath), `\system32\notepad.exe`) {
		t.Fatalf("app path = %q", settings.LaunchSteps[1].Settings.AppPath)
	}
}

func TestResolveSettingsForMultiLaunchRejectsEmptyAndNestedSchedules(t *testing.T) {
	if _, err := ResolveSettings(Settings{LaunchKind: LaunchKindMulti}); err == nil {
		t.Fatal("empty schedule should fail")
	}

	_, err := ResolveSettings(Settings{
		LaunchKind: LaunchKindMulti,
		LaunchSteps: []LaunchStep{
			{
				Settings: Settings{
					LaunchKind:  LaunchKindMulti,
					LaunchSteps: []LaunchStep{{Settings: Settings{LaunchKind: LaunchKindCommand, Command: "echo nested"}}},
				},
			},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be another multi-launch") {
		t.Fatalf("nested schedule error = %v", err)
	}
}
