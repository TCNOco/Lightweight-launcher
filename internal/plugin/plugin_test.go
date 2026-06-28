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
