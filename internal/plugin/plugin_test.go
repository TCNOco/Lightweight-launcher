package plugin

import (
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
