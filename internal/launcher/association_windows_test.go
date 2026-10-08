//go:build windows

package launcher

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAssociationCommandFromTemplate(t *testing.T) {
	t.Setenv("LL_TEST_ASSOC_ROOT", `C:\Tools With Spaces`)
	t.Setenv("LL1", `C:\Fixed Script`)
	const scriptPath = `C:\Scripts\task with spaces.ahk`
	tests := []struct {
		name       string
		command    string
		args       string
		wantFile   string
		wantParams string
	}{
		{
			name:       "direct interpreter",
			command:    `"C:\Tools\script-host.exe" "%1" %*`,
			args:       `--name "one two"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk" --name "one two"`,
		},
		{
			name:       "surrounding command whitespace",
			command:    `   "C:\Tools\script-host.exe" "%1" %*   `,
			args:       `--flag`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk" --flag`,
		},
		{
			name:       "version dispatch launcher",
			command:    `"C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe" /Launch "C:\Program Files\AutoHotkey\UX\launcher.ahk" "%1" %*`,
			args:       `"one two" three`,
			wantFile:   `C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe`,
			wantParams: `"/Launch" "C:\Program Files\AutoHotkey\UX\launcher.ahk" "C:\Scripts\task with spaces.ahk" "one two" three`,
		},
		{
			name:       "append args without star",
			command:    `"C:\Tools\script-host.exe" /ErrorStdOut "%1"`,
			args:       `one "two three"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"/ErrorStdOut" "C:\Scripts\task with spaces.ahk" one "two three"`,
		},
		{
			name:       "star preserves position",
			command:    `"C:\Tools\script-host.exe" %* "%1" /After`,
			args:       `--name "one two"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `--name "one two" "C:\Scripts\task with spaces.ahk" "/After"`,
		},
		{
			name:       "empty script args",
			command:    `"C:\Tools\script-host.exe" "%1" %*`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk"`,
		},
		{
			name:       "long filename placeholder",
			command:    `"C:\Tools\script-host.exe" "%L" %*`,
			args:       `""`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk" ""`,
		},
		{
			name:       "lowercase long filename placeholder",
			command:    `"C:\Tools\script-host.exe" "%l"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk"`,
		},
		{
			name:       "zero filename placeholder",
			command:    `"C:\Tools\script-host.exe" "%0"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Scripts\task with spaces.ahk"`,
		},
		{
			name:       "fixed quotes and raw user args",
			command:    `"C:\Tools\script-host.exe" /Debug "\"quoted\"" "%1" %*`,
			args:       `--name "one two" --empty ""`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"/Debug" "\"quoted\"" "C:\Scripts\task with spaces.ahk" --name "one two" --empty ""`,
		},
		{
			name:       "environment in fixed host and arguments",
			command:    `"%LL_TEST_ASSOC_ROOT%\script-host.exe" "%LL_TEST_ASSOC_ROOT%\launcher.ahk" "%1" %*`,
			args:       `--flag`,
			wantFile:   `C:\Tools With Spaces\script-host.exe`,
			wantParams: `"C:\Tools With Spaces\launcher.ahk" "C:\Scripts\task with spaces.ahk" --flag`,
		},
		{
			name:       "environment name beginning with L and a digit",
			command:    `"C:\Tools\script-host.exe" "%LL1%\launcher.ahk" "%1"`,
			wantFile:   `C:\Tools\script-host.exe`,
			wantParams: `"C:\Fixed Script\launcher.ahk" "C:\Scripts\task with spaces.ahk"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file, params, err := associationCommandFromTemplate(test.command, scriptPath, test.args)
			if err != nil {
				t.Fatalf("associationCommandFromTemplate returned error: %v", err)
			}
			if file != test.wantFile || params != test.wantParams {
				t.Fatalf("command = (%q, %q), want (%q, %q)", file, params, test.wantFile, test.wantParams)
			}
		})
	}
}

func TestQueryWindowsAssociationCommandReadOnly(t *testing.T) {
	command, err := queryWindowsAssociationCommand(".ahk")
	if err != nil {
		t.Skipf("registered .ahk Open command is unavailable: %v", err)
	}
	const scriptPath = `C:\Scripts\association smoke test.ahk`
	file, params, err := associationCommandFromTemplate(command, scriptPath, `--flag "one two"`)
	if err != nil {
		t.Fatalf("registered Open command %q could not be resolved: %v", command, err)
	}
	if file == "" || !strings.Contains(params, quoteWindowsArg(scriptPath)) || !strings.Contains(params, `--flag "one two"`) {
		t.Fatalf("registered Open command lost its host, script, or arguments: file=%q params=%q", file, params)
	}
}

func TestAssociationCommandFromTemplateRejectsUnsupportedCommands(t *testing.T) {
	commands := []string{
		"",
		"   ",
		`"" "%1" %*`,
		`"%1" %*`,
		`"C:\Tools\script-host.dll" "%1" %*`,
		`"C:\Tools\script-host.exe" /ErrorStdOut`,
		`"C:\Tools\script-host.exe" --script=%1 %*`,
		`"C:\Tools\script-host.exe" "%1" %2`,
		`"C:\Tools\script-host.exe" "%1" %9`,
		`"C:\Tools\script-host.exe" "%1" %~2`,
		`"C:\Tools\script-host.exe" --file=%Lsuffix`,
		`"C:\Tools\script-host.exe" "%1" --args=%*`,
		`"C:\Tools\script-host.exe" "%1" %* %*`,
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if _, _, err := associationCommandFromTemplate(command, `C:\Scripts\task.ahk`, "--flag"); err == nil {
				t.Fatalf("unsupported association command was accepted: %q", command)
			}
		})
	}
}

func TestAssociatedScriptCommandReportsAssociationErrors(t *testing.T) {
	previous := queryAssociationCommand
	defer func() { queryAssociationCommand = previous }()
	for _, test := range []struct {
		name    string
		command string
		err     error
	}{
		{name: "unregistered extension", err: errors.New("extension is not registered")},
		{name: "empty command"},
		{name: "missing filename", command: `"C:\Tools\script-host.exe" /ErrorStdOut`},
	} {
		t.Run(test.name, func(t *testing.T) {
			queryAssociationCommand = func(ext string) (string, error) {
				if ext != ".ahk" {
					t.Fatalf("association extension = %q", ext)
				}
				return test.command, test.err
			}
			if _, _, err := associatedScriptCommand(`C:\Scripts\task.ahk`, "--flag"); err == nil {
				t.Fatal("expected association error")
			}
			if _, err := ResolveSettings(Settings{AppPath: `C:\Scripts\task.ahk`}); err == nil {
				t.Fatal("settings accepted a script without a usable association")
			}
			if _, _, err := launchCommand(`C:\Scripts\task.ahk`, "--flag"); err == nil {
				t.Fatal("launch command accepted a script without a usable association")
			}
		})
	}
}

func TestResolveSettingsUsesScriptAssociationAndIsIdempotent(t *testing.T) {
	previous := queryAssociationCommand
	defer func() { queryAssociationCommand = previous }()
	for _, test := range []struct {
		name       string
		command    string
		wantHost   string
		wantParams string
	}{
		{
			name:       "direct host",
			command:    `"C:\Tools\script-host.exe" /ErrorStdOut "%1" %*`,
			wantHost:   `C:\Tools\script-host.exe`,
			wantParams: `"/ErrorStdOut" "C:\Scripts\task with spaces.ahk" one "two three"`,
		},
		{
			name:       "version dispatcher",
			command:    `"C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe" "C:\Program Files\AutoHotkey\UX\launcher.ahk" "%1" %*`,
			wantHost:   `C:\Program Files\AutoHotkey\UX\AutoHotkeyUX.exe`,
			wantParams: `"C:\Program Files\AutoHotkey\UX\launcher.ahk" "C:\Scripts\task with spaces.ahk" one "two three"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			queries := 0
			queryAssociationCommand = func(ext string) (string, error) {
				queries++
				if ext != ".ahk" {
					t.Fatalf("association extension = %q", ext)
				}
				return test.command, nil
			}
			disabled := false
			settings, err := ResolveSettings(Settings{
				AppPath:         `C:\Scripts\task with spaces.ahk`,
				Arguments:       `one "two three"`,
				UseAppIcon:      &disabled,
				StartHidden:     true,
				RunAsAdmin:      true,
				KillExisting:    true,
				LongPressToExit: true,
			})
			if err != nil {
				t.Fatalf("ResolveSettings returned error: %v", err)
			}
			if settings.AppPath != test.wantHost || settings.ResolvedPath != test.wantHost {
				t.Fatalf("host paths = (%q, %q), want %q", settings.AppPath, settings.ResolvedPath, test.wantHost)
			}
			if settings.ScriptPath != `C:\Scripts\task with spaces.ahk` || settings.StartIn != `C:\Scripts` {
				t.Fatalf("script path or start in changed: %#v", settings)
			}
			if settings.Arguments != test.wantParams {
				t.Fatalf("arguments = %q, want %q", settings.Arguments, test.wantParams)
			}
			if !settings.StartHidden || !settings.RunAsAdmin || !settings.KillExisting || !settings.LongPressToExit {
				t.Fatal("launch options were lost while resolving the associated host")
			}
			again, err := ResolveSettings(settings)
			if err != nil {
				t.Fatalf("second ResolveSettings returned error: %v", err)
			}
			if !reflect.DeepEqual(again, settings) {
				t.Fatalf("second resolution changed saved settings:\ngot  %#v\nwant %#v", again, settings)
			}
			if queries != 1 {
				t.Fatalf("association queried %d times, want one query before saving", queries)
			}
		})
	}
}

func TestResolveSettingsPreservesLegacyScriptHost(t *testing.T) {
	previous := queryAssociationCommand
	defer func() { queryAssociationCommand = previous }()
	queryAssociationCommand = func(string) (string, error) {
		t.Fatal("saved host settings should not query the current association")
		return "", errors.New("unexpected association query")
	}
	for _, host := range []string{`C:\Tools\AutoHotkey64.exe`, `C:\Tools\custom-script-host.exe`} {
		t.Run(host, func(t *testing.T) {
			disabled := false
			settings, err := ResolveSettings(Settings{
				AppPath:       host,
				ScriptPath:    `C:\Scripts\legacy task.ahk`,
				Arguments:     `/ErrorStdOut "C:\Scripts\legacy task.ahk" "one two"`,
				StartIn:       `C:\Custom Working Directory`,
				StartInEdited: true,
				UseAppIcon:    &disabled,
			})
			if err != nil {
				t.Fatalf("ResolveSettings returned error: %v", err)
			}
			if settings.AppPath != host || settings.ResolvedPath != host || settings.ScriptPath != `C:\Scripts\legacy task.ahk` {
				t.Fatalf("legacy host or script was lost: %#v", settings)
			}
			if settings.Arguments != `/ErrorStdOut "C:\Scripts\legacy task.ahk" "one two"` {
				t.Fatalf("legacy arguments = %q", settings.Arguments)
			}
			if settings.StartIn != `C:\Custom Working Directory` {
				t.Fatalf("edited working directory = %q", settings.StartIn)
			}
		})
	}
}

func TestResolveSettingsRejectsStaleScriptMetadataForOrdinaryExecutable(t *testing.T) {
	disabled := false
	settings, err := ResolveSettings(Settings{
		AppPath:    `C:\Tools\ordinary-app.exe`,
		ScriptPath: `C:\Scripts\old.ahk`,
		Arguments:  `"C:\Scripts\old.ahk.backup" --flag`,
		UseAppIcon: &disabled,
	})
	if err != nil {
		t.Fatalf("ResolveSettings returned error: %v", err)
	}
	if settings.ScriptPath != "" || settings.Arguments != "" || settings.StartIn != `C:\Tools` {
		t.Fatalf("stale script metadata was retained: %#v", settings)
	}
}

func TestIsScriptHostPathRequiresMatchingScriptToken(t *testing.T) {
	const host = `C:\Tools\custom-script-host.exe`
	const script = `C:\Scripts\task with spaces.ahk`
	for _, test := range []struct {
		name   string
		path   string
		script string
		args   string
		want   bool
	}{
		{name: "quoted filename", path: host, script: script, args: `/ErrorStdOut "C:\Scripts\task with spaces.ahk" --flag`, want: true},
		{name: "script suffix", path: host, script: script, args: `"C:\Scripts\task with spaces.ahk.bak"`},
		{name: "embedded filename", path: host, script: script, args: `--script="C:\Scripts\task with spaces.ahk"`},
		{name: "missing argument", path: host, script: script},
		{name: "missing metadata", path: host, args: `"C:\Scripts\task with spaces.ahk"`},
		{name: "other script type", path: host, script: `C:\Scripts\task.py`, args: `"C:\Scripts\task.py"`},
		{name: "non executable host", path: `C:\Tools\host.dll`, script: script, args: `"C:\Scripts\task with spaces.ahk"`},
		{name: "command prompt", path: commandPromptHostPath(), script: `C:\Scripts\task.cmd`, want: true},
		{name: "powershell", path: powershellHostPath(), script: `C:\Scripts\task.ps1`, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := isScriptHostPath(test.path, test.script, test.args); got != test.want {
				t.Fatalf("isScriptHostPath = %v, want %v", got, test.want)
			}
		})
	}
}
