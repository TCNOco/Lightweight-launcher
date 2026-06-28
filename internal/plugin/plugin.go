package plugin

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/launcher"
	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/sdws"
)

const longPressDuration = 500 * time.Millisecond
const setImageTargetHardwareAndSoftware = 0

var (
	defaultImageOnce sync.Once
	defaultImageData string
	defaultImageErr  error
)

type runtime struct {
	client *sdws.Client

	mu             sync.Mutex
	presses        map[string]*pressState
	appCatalogOnce sync.Once
	appCatalog     []launcher.AppEntry
	appCatalogErr  error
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
	Event         string            `json:"event"`
	ActionContext string            `json:"actionContext,omitempty"`
	Settings      launcher.Settings `json:"settings"`
}

type propertyInspectorResponse struct {
	Event    string              `json:"event"`
	Target   string              `json:"target,omitempty"`
	Settings *launcher.Settings  `json:"settings,omitempty"`
	Apps     []launcher.AppEntry `json:"apps,omitempty"`
	Error    string              `json:"error,omitempty"`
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
	case "willAppear":
		rt.handleWillAppear(event)
	case "keyDown":
		rt.handleKeyDown(event)
	case "keyUp":
		rt.handleKeyUp(event)
	case "sendToPlugin":
		rt.handleSendToPlugin(event)
	}
}

func (rt *runtime) handleWillAppear(event streamDeckEvent) {
	settings := settingsFromPayload(event.Payload)
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		rt.applyActionImage(event.Context, settings)
		return
	}
	rt.applyActionImage(event.Context, resolved)
}

func (rt *runtime) handleKeyDown(event streamDeckEvent) {
	settings := settingsFromPayload(event.Payload)
	state := &pressState{settings: settings}

	if settings.LongPressToExit {
		context := event.Context
		state.timer = time.AfterFunc(longPressDuration, func() {
			rt.mu.Lock()
			state.longHandled = true
			settings := state.settings
			rt.mu.Unlock()
			rt.kill(context, settings)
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
	settings, shouldLaunch := rt.completePress(event.Context, settingsFromPayload(event.Payload))
	if !shouldLaunch {
		return
	}
	rt.launch(event.Context, settings)
}

func (rt *runtime) completePress(context string, fallback launcher.Settings) (launcher.Settings, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	state := rt.presses[context]
	delete(rt.presses, context)
	if state == nil {
		return fallback, true
	}
	if state.timer != nil && !state.timer.Stop() {
		state.longHandled = true
	}
	if state.longHandled {
		return state.settings, false
	}
	return state.settings, true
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
			rt.applyActionImage(payload.ActionContext, resolved)
		}
		rt.sendToPropertyInspector(event, response)
	case "pickAppPath":
		go rt.pickAppPath(event, payload.Settings, payload.ActionContext)
	case "pickStartIn":
		go rt.pickStartIn(event, payload.Settings)
	case "listApps":
		go rt.listApps(event)
	}
}

func (rt *runtime) pickAppPath(event streamDeckEvent, settings launcher.Settings, actionContext string) {
	path, err := launcher.PickAppPath(settings.AppPath)
	response := propertyInspectorResponse{Event: "pathPicked", Target: "appPath"}
	if err != nil {
		response.Error = err.Error()
		rt.sendToPropertyInspector(event, response)
		return
	}
	if path == "" {
		rt.sendToPropertyInspector(event, propertyInspectorResponse{Event: "pathPickCanceled", Target: "appPath"})
		return
	}

	settings.AppPath = path
	settings.ResolvedPath = ""
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		response.Error = err.Error()
	} else {
		response.Settings = &resolved
		rt.applyActionImage(actionContext, resolved)
	}
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) pickStartIn(event streamDeckEvent, settings launcher.Settings) {
	path, err := launcher.PickFolder(settings.StartIn)
	response := propertyInspectorResponse{Event: "pathPicked", Target: "startIn"}
	if err != nil {
		response.Error = err.Error()
		rt.sendToPropertyInspector(event, response)
		return
	}
	if path == "" {
		rt.sendToPropertyInspector(event, propertyInspectorResponse{Event: "pathPickCanceled", Target: "startIn"})
		return
	}

	settings.StartIn = path
	settings.StartInEdited = true
	response.Settings = &settings
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) listApps(event streamDeckEvent) {
	apps, err := rt.installedApps()
	response := propertyInspectorResponse{Event: "appsListed"}
	if err != nil {
		response.Error = err.Error()
	} else {
		response.Apps = apps
	}
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) installedApps() ([]launcher.AppEntry, error) {
	rt.appCatalogOnce.Do(func() {
		rt.appCatalog, rt.appCatalogErr = launcher.ListInstalledApps()
	})
	return rt.appCatalog, rt.appCatalogErr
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

func (rt *runtime) applyActionImage(context string, settings launcher.Settings) {
	if context == "" {
		return
	}

	image := settings.IconImage
	if image == "" {
		var err error
		image, err = defaultActionImage()
		if err != nil {
			log.Printf("load default action image failed: %v", err)
			return
		}
	}

	if err := rt.client.WriteJSON(setImageMessage(context, image)); err != nil {
		log.Printf("set image failed: %v", err)
	}
}

func setImageMessage(context string, image string) map[string]any {
	return map[string]any{
		"event":   "setImage",
		"context": context,
		"payload": map[string]any{
			"image":  image,
			"target": setImageTargetHardwareAndSoftware,
			"state":  0,
		},
	}
}

func defaultActionImage() (string, error) {
	defaultImageOnce.Do(func() {
		defaultImageData, defaultImageErr = loadDefaultActionImage()
	})
	return defaultImageData, defaultImageErr
}

func loadDefaultActionImage() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(filepath.Dir(exePath)), "imgs", "actionDefault@2x.png")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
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
