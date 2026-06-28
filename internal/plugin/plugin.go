package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/launcher"
	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/sdws"
)

const longPressDuration = 500 * time.Millisecond

type runtime struct {
	client *sdws.Client

	mu      sync.Mutex
	presses map[string]*pressState
}

type pressState struct {
	settings    launcher.Settings
	timer       *time.Timer
	longHandled bool
}

type streamDeckEvent struct {
	Event   string          `json:"event"`
	Action  string          `json:"action,omitempty"`
	Context string          `json:"context,omitempty"`
	Device  string          `json:"device,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type commonPayload struct {
	Settings launcher.Settings `json:"settings"`
}

type sendToPluginPayload struct {
	Event    string            `json:"event"`
	Settings launcher.Settings `json:"settings"`
}

type propertyInspectorResponse struct {
	Event    string             `json:"event"`
	Settings *launcher.Settings `json:"settings,omitempty"`
	Error    string             `json:"error,omitempty"`
}

func Run(args Args) error {
	client, err := sdws.Dial("127.0.0.1", args.Port)
	if err != nil {
		return err
	}
	defer client.Close()

	rt := &runtime{
		client:  client,
		presses: make(map[string]*pressState),
	}

	if err := client.WriteJSON(map[string]string{
		"event": args.RegisterEvent,
		"uuid":  args.PluginUUID,
	}); err != nil {
		return fmt.Errorf("register plugin: %w", err)
	}

	for {
		data, err := client.ReadText()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}

		var event streamDeckEvent
		if err := json.Unmarshal(data, &event); err != nil {
			log.Printf("ignoring malformed event: %v", err)
			continue
		}
		rt.handleEvent(event)
	}
}

func (rt *runtime) handleEvent(event streamDeckEvent) {
	switch event.Event {
	case "keyDown":
		rt.handleKeyDown(event)
	case "keyUp":
		rt.handleKeyUp(event)
	case "sendToPlugin":
		rt.handleSendToPlugin(event)
	}
}

func (rt *runtime) handleKeyDown(event streamDeckEvent) {
	settings := settingsFromPayload(event.Payload)
	state := &pressState{settings: settings}

	if settings.LongPressToExit {
		context := event.Context
		state.timer = time.AfterFunc(longPressDuration, func() {
			rt.mu.Lock()
			press, ok := rt.presses[context]
			if ok {
				press.longHandled = true
			}
			rt.mu.Unlock()
			if ok {
				rt.kill(context, press.settings)
			}
		})
	}

	rt.mu.Lock()
	if old := rt.presses[event.Context]; old != nil && old.timer != nil {
		old.timer.Stop()
	}
	rt.presses[event.Context] = state
	rt.mu.Unlock()
}

func (rt *runtime) handleKeyUp(event streamDeckEvent) {
	rt.mu.Lock()
	state := rt.presses[event.Context]
	delete(rt.presses, event.Context)
	rt.mu.Unlock()

	if state == nil {
		settings := settingsFromPayload(event.Payload)
		rt.launch(event.Context, settings)
		return
	}
	if state.timer != nil {
		state.timer.Stop()
	}
	if state.longHandled {
		return
	}
	rt.launch(event.Context, state.settings)
}

func (rt *runtime) handleSendToPlugin(event streamDeckEvent) {
	var payload sendToPluginPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		rt.sendToPropertyInspector(event, propertyInspectorResponse{
			Event: "pathResolved",
			Error: "Invalid property inspector payload.",
		})
		return
	}

	switch payload.Event {
	case "resolvePath":
		resolved, err := launcher.ResolveSettings(payload.Settings)
		response := propertyInspectorResponse{Event: "pathResolved"}
		if err != nil {
			response.Error = err.Error()
		} else {
			response.Settings = &resolved
		}
		rt.sendToPropertyInspector(event, response)
	}
}

func (rt *runtime) launch(context string, settings launcher.Settings) {
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		log.Printf("resolve launch settings failed: %v", err)
		rt.showAlert(context)
		return
	}

	if resolved.KillExisting {
		if err := launcher.KillExisting(resolved); err != nil {
			log.Printf("kill existing failed: %v", err)
			rt.showAlert(context)
			return
		}
	}

	if err := launcher.Launch(resolved); err != nil {
		log.Printf("launch failed: %v", err)
		rt.showAlert(context)
		return
	}
}

func (rt *runtime) kill(context string, settings launcher.Settings) {
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		log.Printf("resolve kill settings failed: %v", err)
		rt.showAlert(context)
		return
	}
	if err := launcher.KillExisting(resolved); err != nil {
		log.Printf("kill failed: %v", err)
		rt.showAlert(context)
		return
	}
	rt.showOK(context)
}

func (rt *runtime) sendToPropertyInspector(event streamDeckEvent, payload propertyInspectorResponse) {
	if err := rt.client.WriteJSON(map[string]any{
		"event":   "sendToPropertyInspector",
		"action":  event.Action,
		"context": event.Context,
		"payload": payload,
	}); err != nil {
		log.Printf("sendToPropertyInspector failed: %v", err)
	}
}

func (rt *runtime) showAlert(context string) {
	if err := rt.client.WriteJSON(map[string]string{
		"event":   "showAlert",
		"context": context,
	}); err != nil {
		log.Printf("showAlert failed: %v", err)
	}
}

func (rt *runtime) showOK(context string) {
	if err := rt.client.WriteJSON(map[string]string{
		"event":   "showOk",
		"context": context,
	}); err != nil {
		log.Printf("showOk failed: %v", err)
	}
}

func settingsFromPayload(raw json.RawMessage) launcher.Settings {
	var payload commonPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return launcher.Settings{}
	}
	return payload.Settings
}
