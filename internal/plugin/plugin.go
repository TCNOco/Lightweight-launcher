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
const maxAppIconBatch = 80
const appCandidateBatchSize = 8
const appCatalogCacheDuration = time.Hour

var (
	defaultImageOnce sync.Once
	defaultImageData string
	defaultImageErr  error
)

type runtime struct {
	client *sdws.Client

	mu             sync.Mutex
	presses        map[string]*pressState
	appCatalog     []launcher.AppEntry
	appCatalogErr  error
	appCatalogDone bool
	appCatalogBusy bool
	appCatalogTime time.Time
	iconCache      map[string]launcher.AppEntry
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
	Event         string              `json:"event"`
	ActionContext string              `json:"actionContext,omitempty"`
	Settings      launcher.Settings   `json:"settings"`
	Apps          []launcher.AppEntry `json:"apps,omitempty"`
}

type propertyInspectorResponse struct {
	Event    string              `json:"event"`
	Target   string              `json:"target,omitempty"`
	Settings *launcher.Settings  `json:"settings,omitempty"`
	Apps     []launcher.AppEntry `json:"apps,omitempty"`
	Done     bool                `json:"done,omitempty"`
	Error    string              `json:"error,omitempty"`
}

func Run(args Args) error {
	client, err := sdws.Dial("127.0.0.1", args.Port)
	if err != nil {
		return err
	}
	defer client.Close()

	rt := &runtime{
		client:    client,
		presses:   make(map[string]*pressState),
		iconCache: make(map[string]launcher.AppEntry),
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
	case "loadAppIcons":
		go rt.loadAppIcons(event, payload.Apps)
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

	settings = resetAppPathSelection(settings, path)
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		response.Error = err.Error()
	} else {
		response.Settings = &resolved
		rt.applyActionImage(actionContext, resolved)
	}
	rt.sendToPropertyInspector(event, response)
}

func resetAppPathSelection(settings launcher.Settings, path string) launcher.Settings {
	settings.AppPath = path
	settings.ResolvedPath = ""
	settings.ScriptPath = ""
	settings.StartIn = ""
	settings.Arguments = ""
	settings.StartInEdited = false
	settings.ArgumentsEdited = false
	settings.IconImage = ""
	settings.IconSource = ""
	settings.IconIndex = 0
	settings.PreferredIconSource = ""
	settings.PreferredIconIndex = 0
	return settings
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
	apps, err, done, started := rt.catalogSnapshot()
	if len(apps) > 0 || err != nil || done {
		response := propertyInspectorResponse{Event: "appsListed", Done: done}
		if err != nil {
			response.Error = err.Error()
		} else {
			response.Apps = apps
		}
		rt.sendToPropertyInspector(event, response)
	}
	if started {
		go rt.buildAppCatalog(event)
	}
}

func (rt *runtime) loadAppIcons(event streamDeckEvent, apps []launcher.AppEntry) {
	if len(apps) > maxAppIconBatch {
		apps = apps[:maxAppIconBatch]
	}
	cached, missing := rt.cachedIconsOrMissing(apps)
	if len(cached) > 0 {
		rt.mergeAppCatalog(cached, nil, false)
		rt.sendToPropertyInspector(event, propertyInspectorResponse{
			Event: "appIconsLoaded",
			Apps:  cached,
		})
	}

	launcher.StreamAppIcons(missing, func(icon launcher.AppEntry) {
		update := []launcher.AppEntry{icon}
		rt.cacheAppIcons(update)
		rt.mergeAppCatalog(update, nil, false)
		rt.sendToPropertyInspector(event, propertyInspectorResponse{
			Event: "appIconsLoaded",
			Apps:  update,
		})
	})
	rt.sendToPropertyInspector(event, propertyInspectorResponse{
		Event: "appIconsLoaded",
		Done:  true,
	})
}

func (rt *runtime) catalogSnapshot() ([]launcher.AppEntry, error, bool, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	expired := rt.appCatalogTime.IsZero() || time.Since(rt.appCatalogTime) >= appCatalogCacheDuration
	started := false
	if expired && !rt.appCatalogBusy {
		rt.appCatalogBusy = true
		rt.appCatalogDone = false
		rt.appCatalogErr = nil
		started = true
	}

	apps := rt.hydratedAppCatalogLocked()
	return apps, rt.appCatalogErr, rt.appCatalogDone && !expired, started
}

func (rt *runtime) buildAppCatalog(event streamDeckEvent) {
	apps := launcher.StreamAppCandidates(appCandidateBatchSize, func(batch []launcher.AppEntry) {
		rt.updateAppCatalog(event, "appsListed", batch, nil, false, false)
	})
	apps = rt.replaceAppCatalog(apps, nil)
	rt.sendAppCatalog(event, "appsUpdated", apps, nil, true)
}

func (rt *runtime) updateAppCatalog(event streamDeckEvent, responseEvent string, updates []launcher.AppEntry, err error, catalogDone bool, responseDone bool) {
	apps := rt.mergeAppCatalog(updates, err, catalogDone)
	if responseEvent == "appsListed" && len(updates) > 0 {
		apps = updates
	}
	rt.sendAppCatalog(event, responseEvent, apps, err, responseDone)
}

func (rt *runtime) mergeAppCatalog(updates []launcher.AppEntry, err error, catalogDone bool) []launcher.AppEntry {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.appCatalog = launcher.MergeAppEntries(rt.appCatalog, updates)
	if err != nil {
		rt.appCatalogErr = err
	}
	if catalogDone {
		rt.appCatalogDone = true
		rt.appCatalogBusy = false
		rt.appCatalogTime = time.Now()
	}
	return rt.hydratedAppCatalogLocked()
}

func (rt *runtime) replaceAppCatalog(apps []launcher.AppEntry, err error) []launcher.AppEntry {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.appCatalog = launcher.MergeAppEntries(nil, apps)
	if err != nil {
		rt.appCatalogErr = err
	}
	rt.appCatalogDone = true
	rt.appCatalogBusy = false
	rt.appCatalogTime = time.Now()
	return rt.hydratedAppCatalogLocked()
}

func (rt *runtime) sendAppCatalog(event streamDeckEvent, responseEvent string, apps []launcher.AppEntry, err error, responseDone bool) {
	response := propertyInspectorResponse{Event: responseEvent, Apps: apps, Done: responseDone}
	if err != nil {
		response.Error = err.Error()
	}
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) hydratedAppCatalogLocked() []launcher.AppEntry {
	apps := append([]launcher.AppEntry(nil), rt.appCatalog...)
	for i, app := range apps {
		key := iconCacheKey(app)
		if cached, ok := rt.iconCache[key]; ok && cached.IconImage != "" {
			apps[i].IconImage = cached.IconImage
			apps[i].IconSource = cached.IconSource
			apps[i].IconIndex = cached.IconIndex
		}
	}
	return apps
}

func (rt *runtime) cachedIconsOrMissing(apps []launcher.AppEntry) ([]launcher.AppEntry, []launcher.AppEntry) {
	var cached []launcher.AppEntry
	var missing []launcher.AppEntry

	rt.mu.Lock()
	defer rt.mu.Unlock()
	for _, app := range apps {
		key := iconCacheKey(app)
		if hit, ok := rt.iconCache[key]; ok {
			cached = append(cached, hit)
			continue
		}
		missing = append(missing, app)
	}
	return cached, missing
}

func (rt *runtime) cacheAppIcons(apps []launcher.AppEntry) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.iconCache == nil {
		rt.iconCache = make(map[string]launcher.AppEntry)
	}
	for _, app := range apps {
		if app.IconImage == "" {
			continue
		}
		key := iconCacheKey(app)
		rt.iconCache[key] = app
	}
}

func iconCacheKey(app launcher.AppEntry) string {
	return fmt.Sprintf("%s|%d|%s", filepath.Clean(app.IconSource), app.IconIndex, filepath.Clean(app.Path))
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
