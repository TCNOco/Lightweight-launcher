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

type longPressOperation int

const (
	longPressNone longPressOperation = iota
	longPressKill
	longPressOpenInstallDir
)

var (
	defaultImageOnce sync.Once
	defaultImageData string
	defaultImageErr  error
)

type runtime struct {
	client       *sdws.Client
	launchTarget func(launcher.Settings) error

	mu        sync.Mutex
	presses   map[string]*pressState
	catalogs  map[string]*catalogState
	iconCache map[string]launcher.AppEntry
}

type catalogState struct {
	apps []launcher.AppEntry
	err  error
	done bool
	busy bool
	time time.Time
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
	CatalogKind   string              `json:"catalogKind,omitempty"`
	StepID        string              `json:"stepId,omitempty"`
	Settings      launcher.Settings   `json:"settings"`
	Apps          []launcher.AppEntry `json:"apps,omitempty"`
}

type propertyInspectorResponse struct {
	Event       string              `json:"event"`
	CatalogKind string              `json:"catalogKind,omitempty"`
	Target      string              `json:"target,omitempty"`
	StepID      string              `json:"stepId,omitempty"`
	Settings    *launcher.Settings  `json:"settings,omitempty"`
	Apps        []launcher.AppEntry `json:"apps,omitempty"`
	Done        bool                `json:"done,omitempty"`
	Error       string              `json:"error,omitempty"`
}

type scheduleOps struct {
	kill   func(launcher.Settings) error
	launch func(launcher.Settings) error
	sleep  func(time.Duration)
}

func Run(args Args) error {
	client, err := sdws.Dial("127.0.0.1", args.Port)
	if err != nil {
		return err
	}
	defer client.Close()

	rt := &runtime{
		client:       client,
		launchTarget: launcher.Launch,
		presses:      make(map[string]*pressState),
		catalogs:     make(map[string]*catalogState),
		iconCache:    make(map[string]launcher.AppEntry),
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

	switch longPressOperationForSettings(settings) {
	case longPressKill:
		context := event.Context
		state.timer = time.AfterFunc(longPressDuration, func() {
			rt.mu.Lock()
			state.longHandled = true
			settings := state.settings
			rt.mu.Unlock()
			rt.kill(context, settings)
		})
	case longPressOpenInstallDir:
		context := event.Context
		state.timer = time.AfterFunc(longPressDuration, func() {
			rt.mu.Lock()
			state.longHandled = true
			settings := state.settings
			rt.mu.Unlock()
			rt.openInstallDir(context, settings)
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
	// Shell launches can wait for UAC. Keep reading button events while they run.
	go rt.launch(event.Context, settings)
}

func longPressOperationForSettings(settings launcher.Settings) longPressOperation {
	if launcher.NormalizeLaunchKind(settings.LaunchKind) == launcher.LaunchKindSteam {
		return longPressOpenInstallDir
	}
	if settings.LongPressToExit {
		return longPressKill
	}
	return longPressNone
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
		response := propertyInspectorResponse{Event: "pathResolved", StepID: payload.StepID}
		if err != nil {
			response.Error = err.Error()
		} else {
			response.Settings = &resolved
			if payload.StepID == "" {
				rt.applyActionImage(payload.ActionContext, resolved)
			}
		}
		rt.sendToPropertyInspector(event, response)
	case "pickAppPath":
		go rt.pickAppPath(event, payload.Settings, payload.ActionContext, payload.StepID)
	case "pickStartIn":
		go rt.pickStartIn(event, payload.Settings, payload.StepID)
	case "listApps":
		go rt.listApps(event, catalogKindFromPayload(payload))
	case "loadAppIcons":
		go rt.loadAppIcons(event, catalogKindFromPayload(payload), payload.Apps)
	}
}

func catalogKindFromPayload(payload sendToPluginPayload) string {
	if payload.CatalogKind != "" {
		return launcher.NormalizeLaunchKind(payload.CatalogKind)
	}
	return launcher.NormalizeLaunchKind(payload.Settings.LaunchKind)
}

func (rt *runtime) pickAppPath(event streamDeckEvent, settings launcher.Settings, actionContext string, stepID string) {
	path, err := launcher.PickAppPath(settings.AppPath)
	response := propertyInspectorResponse{Event: "pathPicked", Target: "appPath", StepID: stepID}
	if err != nil {
		response.Error = err.Error()
		rt.sendToPropertyInspector(event, response)
		return
	}
	if path == "" {
		rt.sendToPropertyInspector(event, propertyInspectorResponse{Event: "pathPickCanceled", Target: "appPath", StepID: stepID})
		return
	}

	settings = resetAppPathSelection(settings, path)
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		response.Error = err.Error()
	} else {
		response.Settings = &resolved
		if stepID == "" {
			rt.applyActionImage(actionContext, resolved)
		}
	}
	rt.sendToPropertyInspector(event, response)
}

func resetAppPathSelection(settings launcher.Settings, path string) launcher.Settings {
	settings.LaunchKind = launcher.LaunchKindProcess
	settings.DisplayName = ""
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
	settings.IconType = ""
	settings.PreferredIconSource = ""
	settings.PreferredIconIndex = 0
	settings.UWPAppID = ""
	settings.UWPPackageFamily = ""
	settings.SteamAppID = ""
	settings.SteamInstallDir = ""
	settings.Command = ""
	settings.CommandShell = ""
	settings.LaunchSteps = nil
	return settings
}

func (rt *runtime) pickStartIn(event streamDeckEvent, settings launcher.Settings, stepID string) {
	path, err := launcher.PickFolder(settings.StartIn)
	response := propertyInspectorResponse{Event: "pathPicked", Target: "startIn", StepID: stepID}
	if err != nil {
		response.Error = err.Error()
		rt.sendToPropertyInspector(event, response)
		return
	}
	if path == "" {
		rt.sendToPropertyInspector(event, propertyInspectorResponse{Event: "pathPickCanceled", Target: "startIn", StepID: stepID})
		return
	}

	settings.StartIn = path
	settings.StartInEdited = true
	response.Settings = &settings
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) listApps(event streamDeckEvent, kind string) {
	apps, err, done, started := rt.catalogSnapshot(kind)
	if len(apps) > 0 || err != nil || done {
		response := propertyInspectorResponse{Event: "appsListed", CatalogKind: kind, Done: done}
		if err != nil {
			response.Error = err.Error()
		} else {
			response.Apps = apps
		}
		rt.sendToPropertyInspector(event, response)
	}
	if started {
		go rt.buildAppCatalog(event, kind)
	}
}

func (rt *runtime) loadAppIcons(event streamDeckEvent, kind string, apps []launcher.AppEntry) {
	if len(apps) > maxAppIconBatch {
		apps = apps[:maxAppIconBatch]
	}
	cached, missing := rt.cachedIconsOrMissing(apps)
	if len(cached) > 0 {
		rt.mergeAppCatalog(kind, cached, nil, false)
		rt.sendToPropertyInspector(event, propertyInspectorResponse{
			Event:       "appIconsLoaded",
			CatalogKind: kind,
			Apps:        cached,
		})
	}

	launcher.StreamCatalogIcons(kind, missing, func(icon launcher.AppEntry) {
		update := []launcher.AppEntry{icon}
		rt.cacheAppIcons(update)
		rt.mergeAppCatalog(kind, update, nil, false)
		rt.sendToPropertyInspector(event, propertyInspectorResponse{
			Event:       "appIconsLoaded",
			CatalogKind: kind,
			Apps:        update,
		})
	})
	rt.sendToPropertyInspector(event, propertyInspectorResponse{
		Event:       "appIconsLoaded",
		CatalogKind: kind,
		Done:        true,
	})
}

func (rt *runtime) catalogSnapshot(kind string) ([]launcher.AppEntry, error, bool, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	state := rt.catalogStateLocked(kind)
	expired := state.time.IsZero() || time.Since(state.time) >= appCatalogCacheDuration
	started := false
	if expired && !state.busy {
		state.busy = true
		state.done = false
		state.err = nil
		started = true
	}

	apps := rt.hydratedAppCatalogLocked(kind)
	return apps, state.err, state.done && !expired, started
}

func (rt *runtime) buildAppCatalog(event streamDeckEvent, kind string) {
	apps := launcher.StreamCatalogCandidates(kind, appCandidateBatchSize, func(batch []launcher.AppEntry) {
		rt.updateAppCatalog(event, kind, "appsListed", batch, nil, false, false)
	})
	apps = rt.replaceAppCatalog(kind, apps, nil)
	rt.sendAppCatalog(event, kind, "appsUpdated", apps, nil, true)
}

func (rt *runtime) updateAppCatalog(event streamDeckEvent, kind string, responseEvent string, updates []launcher.AppEntry, err error, catalogDone bool, responseDone bool) {
	apps := rt.mergeAppCatalog(kind, updates, err, catalogDone)
	if responseEvent == "appsListed" && len(updates) > 0 {
		apps = updates
	}
	rt.sendAppCatalog(event, kind, responseEvent, apps, err, responseDone)
}

func (rt *runtime) mergeAppCatalog(kind string, updates []launcher.AppEntry, err error, catalogDone bool) []launcher.AppEntry {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	state := rt.catalogStateLocked(kind)
	state.apps = launcher.MergeAppEntries(state.apps, updates)
	if err != nil {
		state.err = err
	}
	if catalogDone {
		state.done = true
		state.busy = false
		state.time = time.Now()
	}
	return rt.hydratedAppCatalogLocked(kind)
}

func (rt *runtime) replaceAppCatalog(kind string, apps []launcher.AppEntry, err error) []launcher.AppEntry {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	state := rt.catalogStateLocked(kind)
	state.apps = launcher.MergeAppEntries(nil, apps)
	if err != nil {
		state.err = err
	}
	state.done = true
	state.busy = false
	state.time = time.Now()
	return rt.hydratedAppCatalogLocked(kind)
}

func (rt *runtime) sendAppCatalog(event streamDeckEvent, kind string, responseEvent string, apps []launcher.AppEntry, err error, responseDone bool) {
	response := propertyInspectorResponse{Event: responseEvent, CatalogKind: kind, Apps: apps, Done: responseDone}
	if err != nil {
		response.Error = err.Error()
	}
	rt.sendToPropertyInspector(event, response)
}

func (rt *runtime) hydratedAppCatalogLocked(kind string) []launcher.AppEntry {
	state := rt.catalogStateLocked(kind)
	apps := append([]launcher.AppEntry(nil), state.apps...)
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

func (rt *runtime) catalogStateLocked(kind string) *catalogState {
	kind = launcher.NormalizeLaunchKind(kind)
	if rt.catalogs == nil {
		rt.catalogs = make(map[string]*catalogState)
	}
	state := rt.catalogs[kind]
	if state == nil {
		state = &catalogState{}
		rt.catalogs[kind] = state
	}
	return state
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
	return fmt.Sprintf("%s|%s|%s|%d|%s",
		launcher.NormalizeLaunchKind(app.Kind),
		launcher.NormalizeIconType(app.IconType),
		cleanCachePath(app.IconSource),
		app.IconIndex,
		firstNonEmpty(app.ID, cleanCachePath(app.Path)),
	)
}

func cleanCachePath(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (rt *runtime) launch(context string, settings launcher.Settings) {
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		log.Printf("resolve launch settings failed: %v", err)
		rt.showAlert(context)
		return
	}

	if resolved.LaunchKind == launcher.LaunchKindMulti {
		rt.launchSchedule(context, resolved)
		return
	}

	if resolved.KillExisting {
		if err := launcher.KillExisting(resolved); err != nil {
			log.Printf("kill existing failed: %v", err)
			rt.showAlert(context)
			return
		}
	}

	if err := rt.launchTarget(resolved); err != nil {
		log.Printf("launch failed: %v", err)
		rt.showAlert(context)
		return
	}
}

func (rt *runtime) launchSchedule(context string, settings launcher.Settings) {
	err := runResolvedLaunchSchedule(settings, scheduleOps{
		kill:   launcher.KillExisting,
		launch: rt.launchTarget,
		sleep:  time.Sleep,
	})
	if err != nil {
		log.Printf("multi-launch failed: %v", err)
		rt.showAlert(context)
	}
}

func runResolvedLaunchSchedule(settings launcher.Settings, ops scheduleOps) error {
	if launcher.NormalizeLaunchKind(settings.LaunchKind) != launcher.LaunchKindMulti {
		return fmt.Errorf("expected multi-launch settings")
	}
	if len(settings.LaunchSteps) == 0 {
		return fmt.Errorf("launch schedule is empty")
	}
	if ops.kill == nil {
		ops.kill = launcher.KillExisting
	}
	if ops.launch == nil {
		ops.launch = launcher.Launch
	}
	if ops.sleep == nil {
		ops.sleep = time.Sleep
	}

	for index, step := range settings.LaunchSteps {
		stepNumber := index + 1
		stepSettings := step.Settings
		if launcher.NormalizeLaunchKind(stepSettings.LaunchKind) == launcher.LaunchKindMulti {
			return fmt.Errorf("step %d cannot be another multi-launch", stepNumber)
		}
		if stepSettings.KillExisting {
			if err := ops.kill(stepSettings); err != nil {
				return fmt.Errorf("step %d kill existing: %w", stepNumber, err)
			}
		}
		if err := ops.launch(stepSettings); err != nil {
			return fmt.Errorf("step %d launch: %w", stepNumber, err)
		}
		if index < len(settings.LaunchSteps)-1 && step.DelayAfterMs > 0 {
			ops.sleep(time.Duration(step.DelayAfterMs) * time.Millisecond)
		}
	}
	return nil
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

func (rt *runtime) openInstallDir(context string, settings launcher.Settings) {
	resolved, err := launcher.ResolveSettings(settings)
	if err != nil {
		log.Printf("resolve install directory settings failed: %v", err)
		rt.showAlert(context)
		return
	}
	if err := launcher.OpenInstallDir(resolved); err != nil {
		log.Printf("open install directory failed: %v", err)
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
