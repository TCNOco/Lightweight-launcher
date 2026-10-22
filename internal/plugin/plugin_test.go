package plugin

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/launcher"
)

func TestCompletePressLaunchesShortPress(t *testing.T) {
	rt := &runtime{presses: map[string]*pressState{}}
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	rt.presses["ctx"] = &pressState{
		settings: launcher.Settings{AppPath: `C:\Tools\app.exe`},
		timer:    timer,
	}

	settings, shouldLaunch := rt.completePress("ctx", launcher.Settings{})
	if !shouldLaunch {
		t.Fatal("short press should launch")
	}
	if settings.AppPath != `C:\Tools\app.exe` {
		t.Fatalf("settings = %#v", settings)
	}
}

func TestCompletePressSuppressesLaunchWhenLongTimerFired(t *testing.T) {
	rt := &runtime{presses: map[string]*pressState{}}
	timer := time.NewTimer(0)
	<-timer.C

	rt.presses["ctx"] = &pressState{
		settings: launcher.Settings{AppPath: `C:\Tools\app.exe`},
		timer:    timer,
	}

	_, shouldLaunch := rt.completePress("ctx", launcher.Settings{})
	if shouldLaunch {
		t.Fatal("long press should not launch on key up")
	}
}

func TestKeyPressLaunchesDoNotBlockLaterEvents(t *testing.T) {
	for _, secondContext := range []string{"other", "first"} {
		t.Run(secondContext, func(t *testing.T) {
			pendingUAC := make(chan struct{})
			adminStarted := make(chan struct{})
			firstFinished := make(chan struct{})
			started := make(chan launcher.Settings, 2)
			rt := &runtime{
				presses: map[string]*pressState{},
				launchTarget: func(settings launcher.Settings) error {
					started <- settings
					if settings.RunAsAdmin {
						close(adminStarted)
						<-pendingUAC
						close(firstFinished)
					}
					return nil
				},
			}
			// Release the simulated prompt even if an assertion fails.
			defer close(pendingUAC)

			useAppIcon := false
			first := launcher.Settings{
				AppPath:    `C:\Tools\admin.exe`,
				RunAsAdmin: true,
				UseAppIcon: &useAppIcon,
			}
			second := launcher.Settings{
				LaunchKind: launcher.LaunchKindCommand,
				Command:    "echo second",
				UseAppIcon: &useAppIcon,
			}
			released := make(chan struct{})
			go func() {
				for _, press := range []struct {
					context  string
					settings launcher.Settings
				}{
					{"first", first},
					{secondContext, second},
				} {
					payload, _ := json.Marshal(commonPayload{Settings: press.settings})
					rt.handleEvent(streamDeckEvent{Event: "keyDown", Context: press.context, Payload: payload})
					// The launch must retain the settings captured on key down.
					rt.handleEvent(streamDeckEvent{Event: "keyUp", Context: press.context})
					if press.settings.RunAsAdmin {
						<-adminStarted
					}
				}
				close(released)
			}()

			select {
			case <-released:
			case <-time.After(2 * time.Second):
				t.Fatal("button events blocked while the first launch waited for UAC")
			}
			var gotAdmin, gotCommand bool
			for range 2 {
				select {
				case settings := <-started:
					switch {
					case settings.RunAsAdmin && settings.AppPath == first.AppPath:
						gotAdmin = true
					case !settings.RunAsAdmin && settings.LaunchKind == launcher.LaunchKindCommand && settings.Command == second.Command:
						gotCommand = true
					default:
						t.Fatalf("unexpected launch settings: %#v", settings)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("later launch did not start while the first launch waited for UAC")
				}
			}
			if !gotAdmin || !gotCommand {
				t.Fatalf("launches started: admin=%v command=%v", gotAdmin, gotCommand)
			}
			select {
			case <-firstFinished:
				t.Fatal("first launch finished before the simulated UAC response")
			default:
			}
		})
	}
}

func TestLongPressOperationForSettings(t *testing.T) {
	if got := longPressOperationForSettings(launcher.Settings{LongPressToExit: true}); got != longPressKill {
		t.Fatalf("process long press operation = %d, want kill", got)
	}
	if got := longPressOperationForSettings(launcher.Settings{LaunchKind: launcher.LaunchKindSteam}); got != longPressOpenInstallDir {
		t.Fatalf("steam long press operation = %d, want open install dir", got)
	}
	if got := longPressOperationForSettings(launcher.Settings{}); got != longPressNone {
		t.Fatalf("default long press operation = %d, want none", got)
	}
}

func TestSetImageMessageTargetsActionContext(t *testing.T) {
	message := setImageMessage("actionContext", "data:image/png;base64,abc")
	data, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal setImage message: %v", err)
	}

	var parsed struct {
		Event   string `json:"event"`
		Context string `json:"context"`
		Payload struct {
			Image  string `json:"image"`
			Target int    `json:"target"`
			State  int    `json:"state"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal setImage message: %v", err)
	}
	if parsed.Event != "setImage" {
		t.Fatalf("event = %q", parsed.Event)
	}
	if parsed.Context != "actionContext" {
		t.Fatalf("context = %q", parsed.Context)
	}
	if parsed.Payload.Image != "data:image/png;base64,abc" {
		t.Fatalf("image = %q", parsed.Payload.Image)
	}
	if parsed.Payload.Target != setImageTargetHardwareAndSoftware {
		t.Fatalf("target = %d", parsed.Payload.Target)
	}
	if parsed.Payload.State != 0 {
		t.Fatalf("state = %d", parsed.Payload.State)
	}
}

func TestRunResolvedLaunchScheduleRunsInOrder(t *testing.T) {
	var events []string
	var sleeps []time.Duration
	settings := launcher.Settings{
		LaunchKind: launcher.LaunchKindMulti,
		LaunchSteps: []launcher.LaunchStep{
			{
				DelayAfterMs: 25,
				Settings: launcher.Settings{
					DisplayName:  "First",
					LaunchKind:   launcher.LaunchKindCommand,
					KillExisting: true,
				},
			},
			{
				DelayAfterMs: 50,
				Settings: launcher.Settings{
					DisplayName: "Second",
					LaunchKind:  launcher.LaunchKindProcess,
				},
			},
		},
	}

	err := runResolvedLaunchSchedule(settings, scheduleOps{
		kill: func(settings launcher.Settings) error {
			events = append(events, "kill:"+settings.DisplayName)
			return nil
		},
		launch: func(settings launcher.Settings) error {
			events = append(events, "launch:"+settings.DisplayName)
			return nil
		},
		sleep: func(delay time.Duration) {
			sleeps = append(sleeps, delay)
		},
	})
	if err != nil {
		t.Fatalf("runResolvedLaunchSchedule returned error: %v", err)
	}
	wantEvents := []string{"kill:First", "launch:First", "launch:Second"}
	if fmt.Sprint(events) != fmt.Sprint(wantEvents) {
		t.Fatalf("events = %#v, want %#v", events, wantEvents)
	}
	if len(sleeps) != 1 || sleeps[0] != 25*time.Millisecond {
		t.Fatalf("sleeps = %#v", sleeps)
	}
}

func TestRunResolvedLaunchScheduleStopsOnLaunchError(t *testing.T) {
	var events []string
	err := runResolvedLaunchSchedule(launcher.Settings{
		LaunchKind: launcher.LaunchKindMulti,
		LaunchSteps: []launcher.LaunchStep{
			{Settings: launcher.Settings{DisplayName: "First", LaunchKind: launcher.LaunchKindProcess}},
			{Settings: launcher.Settings{DisplayName: "Second", LaunchKind: launcher.LaunchKindProcess}},
		},
	}, scheduleOps{
		launch: func(settings launcher.Settings) error {
			events = append(events, settings.DisplayName)
			return fmt.Errorf("boom")
		},
		sleep: func(time.Duration) {},
	})
	if err == nil || err.Error() != "step 1 launch: boom" {
		t.Fatalf("error = %v", err)
	}
	if fmt.Sprint(events) != fmt.Sprint([]string{"First"}) {
		t.Fatalf("events = %#v", events)
	}
}

func TestResetAppPathSelectionClearsPathDerivedFields(t *testing.T) {
	settings := resetAppPathSelection(launcher.Settings{
		LaunchKind:          launcher.LaunchKindSteam,
		DisplayName:         "Discord",
		AppPath:             `C:\Users\tcno\AppData\Local\Discord\Update.exe`,
		ResolvedPath:        `C:\Users\tcno\AppData\Local\Discord\Update.exe`,
		ScriptPath:          `C:\Scripts\old.ahk`,
		StartIn:             `C:\Users\tcno\AppData\Local\Discord`,
		Arguments:           "--processStart Discord.exe",
		StartInEdited:       true,
		ArgumentsEdited:     true,
		IconImage:           "data:image/png;base64,old",
		IconSource:          `C:\Users\tcno\AppData\Local\Discord\app.ico`,
		IconIndex:           2,
		IconType:            launcher.IconTypeImage,
		PreferredIconSource: `C:\Users\tcno\AppData\Local\Discord\app.ico`,
		PreferredIconIndex:  2,
		UWPAppID:            "package!app",
		UWPPackageFamily:    "package",
		SteamAppID:          "570",
		SteamInstallDir:     `A:\SteamLibrary\steamapps\common\dota 2 beta`,
		Command:             "echo old",
		CommandShell:        launcher.CommandShellPowerShell,
		LaunchSteps: []launcher.LaunchStep{
			{ID: "old", Settings: launcher.Settings{LaunchKind: launcher.LaunchKindCommand, Command: "echo old"}},
		},
	}, `C:\Users\tcno\Downloads\files\center.ahk`)

	if settings.LaunchKind != launcher.LaunchKindProcess || settings.DisplayName != "" {
		t.Fatalf("typed launch fields were not reset: %#v", settings)
	}
	if settings.AppPath != `C:\Users\tcno\Downloads\files\center.ahk` {
		t.Fatalf("app path = %q", settings.AppPath)
	}
	if settings.ResolvedPath != "" || settings.ScriptPath != "" {
		t.Fatalf("resolved/script paths were not cleared: %#v", settings)
	}
	if settings.StartIn != "" || settings.Arguments != "" {
		t.Fatalf("launch fields were not cleared: start in %q arguments %q", settings.StartIn, settings.Arguments)
	}
	if settings.StartInEdited || settings.ArgumentsEdited {
		t.Fatalf("edited flags were not cleared: %#v", settings)
	}
	if settings.IconImage != "" || settings.IconSource != "" || settings.IconIndex != 0 || settings.IconType != "" ||
		settings.PreferredIconSource != "" || settings.PreferredIconIndex != 0 {
		t.Fatalf("icon fields were not cleared: %#v", settings)
	}
	if settings.UWPAppID != "" || settings.UWPPackageFamily != "" || settings.SteamAppID != "" || settings.SteamInstallDir != "" {
		t.Fatalf("typed app fields were not cleared: %#v", settings)
	}
	if settings.Command != "" || settings.CommandShell != "" || len(settings.LaunchSteps) != 0 {
		t.Fatalf("command or schedule fields were not cleared: %#v", settings)
	}
}

func TestCatalogCacheIsIsolatedByLaunchKind(t *testing.T) {
	rt := &runtime{
		presses:   map[string]*pressState{},
		catalogs:  map[string]*catalogState{},
		iconCache: map[string]launcher.AppEntry{},
	}

	processApps := rt.mergeAppCatalog(launcher.LaunchKindProcess, []launcher.AppEntry{
		{Name: "Notepad", Kind: launcher.LaunchKindProcess, Path: `C:\Windows\System32\notepad.exe`, TargetPath: `C:\Windows\System32\notepad.exe`},
	}, nil, true)
	uwpApps := rt.mergeAppCatalog(launcher.LaunchKindUWP, []launcher.AppEntry{
		{Name: "Settings", Kind: launcher.LaunchKindUWP, ID: "windows.immersivecontrolpanel_cw5n1h2txyewy!app"},
	}, nil, true)

	if len(processApps) != 1 || processApps[0].Name != "Notepad" {
		t.Fatalf("process catalog = %#v", processApps)
	}
	if len(uwpApps) != 1 || uwpApps[0].Name != "Settings" {
		t.Fatalf("uwp catalog = %#v", uwpApps)
	}

	processSnapshot, _, processDone, _ := rt.catalogSnapshot(launcher.LaunchKindProcess)
	uwpSnapshot, _, uwpDone, _ := rt.catalogSnapshot(launcher.LaunchKindUWP)
	if !processDone || !uwpDone {
		t.Fatalf("catalog done flags were not isolated: process=%v uwp=%v", processDone, uwpDone)
	}
	if len(processSnapshot) != 1 || processSnapshot[0].Name != "Notepad" {
		t.Fatalf("process snapshot = %#v", processSnapshot)
	}
	if len(uwpSnapshot) != 1 || uwpSnapshot[0].Name != "Settings" {
		t.Fatalf("uwp snapshot = %#v", uwpSnapshot)
	}
}
