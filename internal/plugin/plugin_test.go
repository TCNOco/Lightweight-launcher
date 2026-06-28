package plugin

import (
	"encoding/json"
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

func TestResetAppPathSelectionClearsPathDerivedFields(t *testing.T) {
	settings := resetAppPathSelection(launcher.Settings{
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
		PreferredIconSource: `C:\Users\tcno\AppData\Local\Discord\app.ico`,
		PreferredIconIndex:  2,
	}, `C:\Users\tcno\Downloads\files\center.ahk`)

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
	if settings.IconImage != "" || settings.IconSource != "" || settings.IconIndex != 0 ||
		settings.PreferredIconSource != "" || settings.PreferredIconIndex != 0 {
		t.Fatalf("icon fields were not cleared: %#v", settings)
	}
}
