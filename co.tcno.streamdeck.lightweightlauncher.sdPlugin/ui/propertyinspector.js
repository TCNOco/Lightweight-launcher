const ACTIONS = {
  process: "co.tcno.streamdeck.lightweightlauncher.process",
  uwp: "co.tcno.streamdeck.lightweightlauncher.uwp",
  steam: "co.tcno.streamdeck.lightweightlauncher.steam",
  multi: "co.tcno.streamdeck.lightweightlauncher.multilaunch",
};

const DEFAULT_SETTINGS = {
  launchKind: "process",
  displayName: "",
  appPath: "",
  resolvedPath: "",
  scriptPath: "",
  startIn: "",
  arguments: "",
  runAsAdmin: false,
  killExisting: false,
  startNoActivate: false,
  startHidden: false,
  useAppIcon: true,
  iconImage: "",
  iconSource: "",
  iconIndex: 0,
  iconType: "",
  preferredIconSource: "",
  preferredIconIndex: 0,
  longPressToExit: false,
  startInEdited: false,
  argumentsEdited: false,
  uwpAppId: "",
  uwpPackageFamilyName: "",
  steamAppId: "",
  steamInstallDir: "",
  command: "",
  commandShell: "cmd",
  launchSteps: [],
};

const ACTION_CONFIG = {
  process: {
    label: "App path",
    placeholder: "C:\\Program Files\\...",
    pickerLabel: "apps",
    empty: "No apps found.",
    loading: "Loading apps...",
    selectedPrefix: "Selected",
  },
  uwp: {
    label: "UWP app",
    placeholder: "Choose a UWP app",
    pickerLabel: "UWP apps",
    empty: "No UWP apps found.",
    loading: "Loading UWP apps...",
    selectedPrefix: "Selected UWP app",
  },
  steam: {
    label: "Steam game",
    placeholder: "Choose a Steam game",
    pickerLabel: "Steam games",
    empty: "No Steam games found.",
    loading: "Loading Steam games...",
    selectedPrefix: "Selected Steam game",
  },
  multi: {
    label: "Launch schedule",
    placeholder: "",
    pickerLabel: "apps",
    empty: "No apps found.",
    loading: "Loading apps...",
    selectedPrefix: "Selected",
  },
};

const DEFAULT_LABEL = "";
const APP_ICON_BATCH_LIMIT = 32;

let websocket = null;
let action = null;
let actionContext = null;
let propertyInspectorUUID = null;
let registerEvent = null;

const elements = {
  appFieldLabel: () => document.getElementById("appFieldLabel"),
  singlePanel: () => document.getElementById("singlePanel"),
  multiPanel: () => document.getElementById("multiPanel"),
  addLaunchStep: () => document.getElementById("addLaunchStep"),
  launchSteps: () => document.getElementById("launchSteps"),
  appPath: () => document.getElementById("appPath"),
  startIn: () => document.getElementById("startIn"),
  args: () => document.getElementById("arguments"),
  browseApps: () => document.getElementById("browseApps"),
  browseAppPath: () => document.getElementById("browseAppPath"),
  browseStartIn: () => document.getElementById("browseStartIn"),
  runAsAdmin: () => document.getElementById("runAsAdmin"),
  killExisting: () => document.getElementById("killExisting"),
  startNoActivate: () => document.getElementById("startNoActivate"),
  startHidden: () => document.getElementById("startHidden"),
  useAppIcon: () => document.getElementById("useAppIcon"),
  longPressToExit: () => document.getElementById("longPressToExit"),
  status: () => document.getElementById("status"),
  appPicker: () => document.getElementById("appPicker"),
  appSearch: () => document.getElementById("appSearch"),
  closeAppPicker: () => document.getElementById("closeAppPicker"),
  appPickerStatus: () => document.getElementById("appPickerStatus"),
  appPickerStatusText: () => document.getElementById("appPickerStatusText"),
  appList: () => document.getElementById("appList"),
  appListEmpty: () => document.getElementById("appListEmpty"),
  processOnly: () => Array.from(document.querySelectorAll("[data-process-only]")),
};

const settings = { ...DEFAULT_SETTINGS };
let resolveTimer = null;
let appCatalog = [];
let filteredApps = [];
let appCatalogLoaded = false;
let appCatalogLoading = false;
let appCatalogFullyLoaded = false;
let requestedAppIcons = new Set();
let appIconRequestInFlight = false;
let appCatalogKind = "";
let activeMultiStepId = "";
let multiPickerStepId = "";

function safeJsonParse(value) {
  if (value && typeof value === "object") {
    return value;
  }

  try {
    return value ? JSON.parse(value) : null;
  } catch {
    return null;
  }
}

function activeLaunchKind() {
  if (action === ACTIONS.uwp) {
    return "uwp";
  }
  if (action === ACTIONS.steam) {
    return "steam";
  }
  if (action === ACTIONS.multi) {
    return "multi";
  }
  return "process";
}

function actionConfig(kind = activeLaunchKind()) {
  return ACTION_CONFIG[kind] || ACTION_CONFIG.process;
}

function isProcessAction() {
  return activeLaunchKind() === "process";
}

function isMultiAction() {
  return activeLaunchKind() === "multi";
}

function activePickerCatalogKind() {
  if (isMultiAction() && multiPickerStepId) {
    const step = findLaunchStep(multiPickerStepId);
    return catalogKindForStep(step);
  }
  const kind = activeLaunchKind();
  return kind === "multi" || kind === "command" ? "process" : kind;
}

function currentActionSettings() {
  const kind = activeLaunchKind();
  const base = {
    ...settings,
    launchKind: kind,
    useAppIcon: elements.useAppIcon().checked,
    iconImage: settings.iconImage || "",
    iconSource: settings.iconSource || "",
    iconIndex: Number.isInteger(settings.iconIndex) ? settings.iconIndex : 0,
    iconType: settings.iconType || "",
    preferredIconSource: settings.preferredIconSource || "",
    preferredIconIndex: Number.isInteger(settings.preferredIconIndex) ? settings.preferredIconIndex : 0,
  };

  if (kind === "multi") {
    return {
      ...base,
      appPath: "",
      resolvedPath: "",
      scriptPath: "",
      startIn: "",
      arguments: "",
      runAsAdmin: false,
      killExisting: false,
      startNoActivate: false,
      startHidden: false,
      longPressToExit: false,
      startInEdited: false,
      argumentsEdited: false,
      displayName: settings.displayName || "",
      command: "",
      commandShell: "",
      launchSteps: normalizedLaunchSteps(settings.launchSteps),
    };
  }

  if (kind === "process") {
    return {
      ...base,
      appPath: elements.appPath().value.trim(),
      resolvedPath: settings.resolvedPath || "",
      scriptPath: settings.scriptPath || "",
      startIn: elements.startIn().value.trim(),
      arguments: elements.args().value.trim(),
      runAsAdmin: elements.runAsAdmin().checked,
      killExisting: elements.killExisting().checked,
      startNoActivate: elements.startNoActivate().checked,
      startHidden: elements.startHidden().checked,
      longPressToExit: elements.longPressToExit().checked,
      startInEdited: !!settings.startInEdited,
      argumentsEdited: !!settings.argumentsEdited,
      displayName: settings.displayName || "",
      command: "",
      commandShell: "",
      launchSteps: [],
    };
  }

  if (kind === "uwp") {
    return {
      ...base,
      appPath: settings.appPath || "",
      resolvedPath: settings.resolvedPath || settings.appPath || "",
      scriptPath: "",
      startIn: "",
      arguments: "",
      runAsAdmin: false,
      killExisting: false,
      startNoActivate: false,
      startHidden: false,
      longPressToExit: false,
      startInEdited: false,
      argumentsEdited: false,
      displayName: settings.displayName || elements.appPath().value.trim(),
      uwpAppId: settings.uwpAppId || "",
      uwpPackageFamilyName: settings.uwpPackageFamilyName || packageFamilyFromUWPAppID(settings.uwpAppId),
      command: "",
      commandShell: "",
      launchSteps: [],
    };
  }

  return {
    ...base,
    appPath: settings.appPath || "",
    resolvedPath: settings.resolvedPath || settings.appPath || "",
    scriptPath: "",
    startIn: settings.steamInstallDir || "",
    arguments: "",
    runAsAdmin: false,
    killExisting: false,
    startNoActivate: false,
    startHidden: false,
    longPressToExit: false,
    startInEdited: false,
    argumentsEdited: false,
    displayName: settings.displayName || elements.appPath().value.trim(),
    steamAppId: settings.steamAppId || "",
    steamInstallDir: settings.steamInstallDir || "",
    command: "",
    commandShell: "",
    launchSteps: [],
  };
}

function renderStatus(message, state = "") {
  const node = elements.status();
  if (!node) {
    return;
  }
  const isProblem = state === "error";
  node.textContent = isProblem ? message || "" : "";
  node.hidden = !isProblem;
  node.classList.remove("ok", "error");
  if (isProblem) {
    node.classList.add("error");
  }
}

function sendToPlugin(payload) {
  if (!websocket || websocket.readyState !== WebSocket.OPEN) {
    return;
  }

  if (!propertyInspectorUUID || !action) {
    renderStatus("Property inspector context is not ready.", "error");
    return;
  }

  websocket.send(
    JSON.stringify({
      event: "sendToPlugin",
      context: propertyInspectorUUID,
      action,
      payload: {
        actionContext,
        ...payload,
      },
    })
  );
}

function setSettings(settingsPayload) {
  if (!websocket || websocket.readyState !== WebSocket.OPEN || !propertyInspectorUUID) {
    return;
  }

  websocket.send(
    JSON.stringify({
      event: "setSettings",
      context: propertyInspectorUUID,
      payload: settingsPayload,
    })
  );
}

function sendResolvedPathRequest() {
  const kind = activeLaunchKind();
  const payload = currentActionSettings();
  if (kind === "process" && !payload.appPath) {
    renderStatus("Enter an app path.", "error");
    return;
  }
  if (kind === "uwp" && !payload.uwpAppId) {
    renderStatus("Choose a UWP app.", "error");
    return;
  }
  if (kind === "steam" && !payload.steamAppId) {
    renderStatus("Choose a Steam game.", "error");
    return;
  }
  if (kind === "multi" && payload.launchSteps.length === 0) {
    renderStatus("Add at least one launch step.", "error");
    return;
  }

  renderStatus("Resolving path...");
  sendToPlugin({
    event: "resolvePath",
    catalogKind: kind,
    settings: payload,
  });
}

function applyActionMode() {
  const kind = activeLaunchKind();
  const config = actionConfig();
  const process = kind === "process";
  const multi = kind === "multi";

  elements.singlePanel().hidden = multi;
  elements.multiPanel().hidden = !multi;
  if (!multi && appCatalogKind && appCatalogKind !== activePickerCatalogKind()) {
    resetCatalogState();
  }
  if (multi) {
    renderMultiSteps();
    return;
  }

  elements.appFieldLabel().textContent = config.label;
  elements.appPath().placeholder = config.placeholder;
  elements.appPath().readOnly = !process;
  elements.browseAppPath().hidden = !process;
  elements.appSearch().placeholder = `Search ${config.pickerLabel}`;
  elements.appPicker().setAttribute("aria-label", `Detected ${config.pickerLabel}`);

  for (const node of elements.processOnly()) {
    node.hidden = !process;
  }
}

function resetCatalogState() {
  appCatalog = [];
  filteredApps = [];
  appCatalogLoaded = false;
  appCatalogLoading = false;
  appCatalogFullyLoaded = false;
  requestedAppIcons = new Set();
  appIconRequestInFlight = false;
  appCatalogKind = "";
}

function applySettings(next) {
  const merged = {
    ...DEFAULT_SETTINGS,
    ...next,
    launchKind: activeLaunchKind(),
  };

  Object.assign(settings, merged);
  settings.launchSteps = normalizedLaunchSteps(merged.launchSteps);
  applyActionMode();

  elements.appPath().value = isProcessAction() ? merged.appPath || "" : merged.displayName || "";
  elements.startIn().value = merged.startIn || "";
  elements.args().value = merged.arguments || "";
  elements.runAsAdmin().checked = !!merged.runAsAdmin;
  elements.killExisting().checked = !!merged.killExisting;
  elements.startNoActivate().checked = !!merged.startNoActivate;
  elements.startHidden().checked = !!merged.startHidden;
  elements.useAppIcon().checked = merged.useAppIcon !== false;
  elements.longPressToExit().checked = !!merged.longPressToExit;

  if (!selectedLaunchValue()) {
    renderStatus(DEFAULT_LABEL);
  }
  if (isMultiAction()) {
    renderMultiSteps();
  }
}

function persistSettings() {
  const next = currentActionSettings();
  Object.assign(settings, next);
  setSettings(next);
}

function selectedLaunchValue() {
  const kind = activeLaunchKind();
  if (kind === "uwp") {
    return settings.uwpAppId;
  }
  if (kind === "steam") {
    return settings.steamAppId;
  }
  if (kind === "multi") {
    return normalizedLaunchSteps(settings.launchSteps).length > 0 ? "multi" : "";
  }
  return elements.appPath().value.trim();
}

function handleMessage(event) {
  const json = safeJsonParse(event.data);
  if (!json || typeof json !== "object") {
    return;
  }

  if (json.event === "didReceiveSettings") {
    if (json.payload && json.payload.settings) {
      applySettings(json.payload.settings);
    }
    return;
  }

  if (json.event !== "sendToPropertyInspector") {
    return;
  }

  const payload = json.payload || {};
  const expectedCatalogKind = appCatalogKind || activePickerCatalogKind();
  if (payload.catalogKind && payload.catalogKind !== expectedCatalogKind) {
    return;
  }

  if (payload.stepId && payload.settings) {
    updateLaunchStepSettings(payload.stepId, payload.settings);
    renderMultiSteps();
    persistSettings();
  } else if (payload.settings) {
    applySettings(payload.settings);
    setSettings(payload.settings);
  }

  if (payload.event === "pathResolved" && payload.settings) {
    renderStatus(`Resolved: ${payload.settings.displayName || payload.settings.resolvedPath || payload.settings.appPath || "path ok"}`, "ok");
    return;
  }

  if (payload.event === "pathPicked" && payload.settings) {
    const pickedPath = payload.target === "startIn" ? payload.settings.startIn : payload.settings.appPath;
    renderStatus(`Selected: ${pickedPath || "path ok"}`, "ok");
    return;
  }

  if (payload.event === "pathResolved" && payload.error) {
    const message = payload.error || "Unable to resolve path.";
    renderStatus(`Error: ${message}`, "error");
    return;
  }

  if (payload.event === "pathPicked" && payload.error) {
    const message = payload.error || "Unable to pick path.";
    renderStatus(`Error: ${message}`, "error");
    return;
  }

  if (payload.event === "pathPickCanceled") {
    renderStatus("Selection canceled.");
    return;
  }

  if (payload.event === "appsListed") {
  appCatalogLoading = false;
  if (payload.error) {
      renderAppListMessage(`Error: ${payload.error}`);
      return;
    }
    appCatalog = mergeAppCatalog(appCatalog, Array.isArray(payload.apps) ? payload.apps : []);
    appCatalogFullyLoaded = appCatalogFullyLoaded || !!payload.done;
    appCatalogLoaded = true;
    renderAppList();
    updateAppPickerStatus();
    return;
  }

  if (payload.event === "appsUpdated") {
    appCatalogLoading = false;
    if (payload.error) {
      renderAppListMessage(`Error: ${payload.error}`);
      return;
    }
    appCatalog = mergeAppCatalog([], Array.isArray(payload.apps) ? payload.apps : []);
    appCatalogFullyLoaded = true;
    appCatalogLoaded = true;
    renderAppList();
    updateAppPickerStatus();
    return;
  }

  if (payload.event === "appIconsLoaded") {
    updateAppIcons(Array.isArray(payload.apps) ? payload.apps : []);
    if (payload.done) {
      appIconRequestInFlight = false;
    }
    if (!elements.appPicker().hidden) {
      renderAppList();
    } else if (payload.done) {
      requestNextAppIconBatch();
    }
    updateAppPickerStatus();
    return;
  }

  if (payload.message) {
    renderStatus(String(payload.message), payload.state || "");
  }
}

function debounceResolve(value) {
  clearTimeout(resolveTimer);
  resolveTimer = window.setTimeout(() => {
    if (value === elements.appPath().value.trim()) {
      sendResolvedPathRequest();
    }
  }, 300);
}

function openAppPicker(stepId = "") {
  multiPickerStepId = isMultiAction() ? stepId : "";
  const catalogKind = activePickerCatalogKind();
  ensureAppCatalogKind(catalogKind);
  elements.appPicker().hidden = false;
  elements.appSearch().value = "";
  renderAppList();
  updateAppPickerStatus();
  window.setTimeout(() => elements.appSearch().focus(), 0);

  if (!appCatalogLoading) {
    appCatalogLoading = true;
    if (!appCatalogLoaded) {
      renderAppListMessage(actionConfig(catalogKind).loading);
    } else {
      updateAppPickerStatus();
    }
    sendToPlugin({
      event: "listApps",
      catalogKind,
      settings: pickerSettings(),
    });
  }
}

function closeAppPicker() {
  elements.appPicker().hidden = true;
  updateAppPickerStatus();
}

function renderAppListMessage(message) {
  elements.appList().innerHTML = "";
  elements.appListEmpty().textContent = message;
  elements.appListEmpty().hidden = false;
  updateAppPickerStatus();
}

function renderAppList() {
  const list = elements.appList();
  const empty = elements.appListEmpty();
  const query = elements.appSearch().value.trim().toLowerCase();
  const terms = query ? query.split(/\s+/).filter(Boolean) : [];

  filteredApps = appCatalog.filter((app) => {
    if (terms.length === 0) {
      return true;
    }
    const haystack = [app.name, app.path, app.targetPath, app.source, app.id, app.installDir]
      .filter(Boolean)
      .join(" ")
      .toLowerCase();
    return terms.every((term) => haystack.includes(term));
  });

  list.innerHTML = "";
  empty.hidden = filteredApps.length > 0 || appCatalogLoading;
  empty.textContent = appCatalogLoaded ? actionConfig(activePickerCatalogKind()).empty : actionConfig(activePickerCatalogKind()).loading;

  for (const app of filteredApps) {
    list.appendChild(renderAppItem(app));
  }

  requestNextAppIconBatch();
  updateAppPickerStatus();
}

function updateAppPickerStatus() {
  const node = elements.appPickerStatus();
  const text = elements.appPickerStatusText();
  if (!node || !text || elements.appPicker().hidden) {
    return;
  }

  const appCount = appCatalog.length;
  const iconStats = appIconStats();
  const label = actionConfig(activePickerCatalogKind()).pickerLabel;
  let message = "";
  let state = "";

  if (appCatalogLoading || !appCatalogFullyLoaded) {
    message = appCount > 0 ? `Finding ${label}... ${appCount} found` : `Finding ${label}...`;
    state = "loading";
  } else if (appIconRequestInFlight || iconStats.pending > 0) {
    message = iconStats.total > 0 ? `Loading icons... ${iconStats.loaded}/${iconStats.total}` : "Loading icons...";
    state = "loading";
  } else if (appCatalogLoaded) {
    message = `${appCount} ${label} ready`;
    state = "done";
  }

  node.hidden = !message;
  text.textContent = message;
  node.classList.remove("loading", "done");
  if (state) {
    node.classList.add(state);
  }
}

function appIconStats() {
  let total = 0;
  let loaded = 0;
  let pending = 0;
  for (const app of appCatalog) {
    if (app.resolving) {
      continue;
    }
    const key = appIconRequestKey(app);
    if (!key) {
      continue;
    }
    total++;
    if (app.iconImage) {
      loaded++;
    } else if (!requestedAppIcons.has(key)) {
      pending++;
    }
  }
  return { total, loaded, pending };
}

function renderAppItem(app) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "app-item";
  button.setAttribute("role", "option");
  button.disabled = !!app.resolving;
  button.title = app.resolving ? "Resolving shortcut..." : app.installDir || app.targetPath || app.path || app.name || "";
  button.addEventListener("click", () => selectCatalogApp(app));

  const icon = document.createElement(app.iconImage ? "img" : "span");
  icon.className = app.iconImage ? "app-item-icon" : "app-item-icon app-item-icon-fallback";
  if (app.iconImage) {
    icon.src = app.iconImage;
    icon.alt = "";
  } else {
    icon.textContent = (app.name || "?").slice(0, 1).toUpperCase();
  }

  const text = document.createElement("span");
  text.className = "app-item-text";

  const name = document.createElement("span");
  name.className = "app-item-name";
  name.textContent = app.name || app.path || "App";

  const path = document.createElement("span");
  path.className = "app-item-path";
  path.textContent = app.resolving ? "Resolving..." : app.installDir || app.targetPath || app.path || "";

  text.appendChild(name);
  text.appendChild(path);
  button.appendChild(icon);
  button.appendChild(text);
  return button;
}

function selectCatalogApp(app) {
  if (!app || (!app.path && !app.id) || app.resolving) {
    return;
  }

  if (isMultiAction() && multiPickerStepId) {
    selectCatalogAppForStep(multiPickerStepId, app);
    return;
  }

  const kind = activeLaunchKind();
  closeAppPicker();
  resetSelectionDerivedFields();
  settings.launchKind = kind;
  settings.displayName = app.name || "";
  settings.appPath = app.path || "";
  settings.resolvedPath = app.targetPath || app.path || "";
  settings.startIn = app.startIn || "";
  settings.arguments = app.arguments || "";
  settings.iconImage = app.iconImage || "";
  settings.iconSource = app.iconSource || "";
  settings.iconIndex = Number.isInteger(app.iconIndex) ? app.iconIndex : 0;
  settings.iconType = app.iconType || "";
  settings.preferredIconSource = app.iconSource || "";
  settings.preferredIconIndex = Number.isInteger(app.iconIndex) ? app.iconIndex : 0;
  settings.startInEdited = false;
  settings.argumentsEdited = false;

  if (kind === "uwp") {
    settings.uwpAppId = app.id || app.path || "";
    settings.uwpPackageFamilyName = packageFamilyFromUWPAppID(settings.uwpAppId);
  } else if (kind === "steam") {
    settings.steamAppId = app.id || steamAppIDFromPath(app.path);
    settings.steamInstallDir = app.installDir || "";
    settings.startIn = settings.steamInstallDir;
  }

  elements.appPath().value = kind === "process" ? settings.appPath : settings.displayName;
  elements.startIn().value = settings.startIn || "";
  elements.args().value = settings.arguments || "";
  persistSettings();
  sendResolvedPathRequest();
}

function selectCatalogAppForStep(stepId, app) {
  const step = findLaunchStep(stepId);
  if (!step) {
    return;
  }
  const kind = catalogKindForStep(step);
  closeAppPicker();
  const next = stepSettingsFromCatalogApp(kind, app);
  updateLaunchStepSettings(stepId, next);
  renderMultiSteps();
  persistSettings();
  sendResolvedPathRequest();
  multiPickerStepId = "";
}

function resetAppPathSelectionFields() {
  resetSelectionDerivedFields();
  settings.launchKind = "process";
  settings.displayName = "";
  settings.appPath = elements.appPath().value.trim();
  settings.uwpAppId = "";
  settings.uwpPackageFamilyName = "";
  settings.steamAppId = "";
  settings.steamInstallDir = "";
  settings.command = "";
  settings.commandShell = "";
  settings.launchSteps = [];
}

function resetSelectionDerivedFields() {
  elements.startIn().value = "";
  elements.args().value = "";
  settings.resolvedPath = "";
  settings.scriptPath = "";
  settings.startIn = "";
  settings.arguments = "";
  settings.startInEdited = false;
  settings.argumentsEdited = false;
  settings.iconImage = "";
  settings.iconSource = "";
  settings.iconIndex = 0;
  settings.iconType = "";
  settings.preferredIconSource = "";
  settings.preferredIconIndex = 0;
}

function ensureAppCatalogKind(kind) {
  kind = kind === "uwp" || kind === "steam" ? kind : "process";
  if (appCatalogKind === kind) {
    return;
  }
  resetCatalogState();
  appCatalogKind = kind;
}

function pickerSettings() {
  if (isMultiAction() && multiPickerStepId) {
    const step = findLaunchStep(multiPickerStepId);
    return step ? step.settings : defaultStepSettings("process");
  }
  return currentActionSettings();
}

function normalizedLaunchSteps(steps) {
  if (!Array.isArray(steps)) {
    return [];
  }
  return steps.map((step) => ({
    id: step.id || createStepId(),
    delayAfterMs: Math.max(0, Number.parseInt(step.delayAfterMs, 10) || 0),
    settings: normalizedStepSettings(step.settings || {}),
  }));
}

function normalizedStepSettings(stepSettings) {
  const kind = normalizeStepKind(stepSettings.launchKind);
  return {
    ...DEFAULT_SETTINGS,
    ...stepSettings,
    launchKind: kind,
    useAppIcon: stepSettings.useAppIcon !== false,
    commandShell: stepSettings.commandShell === "powershell" ? "powershell" : "cmd",
    launchSteps: [],
  };
}

function defaultStepSettings(kind = "process") {
  return normalizedStepSettings({
    launchKind: normalizeStepKind(kind),
    commandShell: "cmd",
    useAppIcon: true,
  });
}

function normalizeStepKind(kind) {
  if (kind === "uwp" || kind === "steam" || kind === "command") {
    return kind;
  }
  return "process";
}

function createStepId() {
  return `step-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

function findLaunchStep(stepId) {
  return normalizedLaunchSteps(settings.launchSteps).find((step) => step.id === stepId);
}

function updateLaunchStepSettings(stepId, nextSettings) {
  settings.launchSteps = normalizedLaunchSteps(settings.launchSteps).map((step) =>
    step.id === stepId ? { ...step, settings: normalizedStepSettings(nextSettings) } : step
  );
}

function catalogKindForStep(step) {
  const kind = normalizeStepKind(step?.settings?.launchKind);
  return kind === "uwp" || kind === "steam" ? kind : "process";
}

function renderMultiSteps() {
  const list = elements.launchSteps();
  if (!list) {
    return;
  }
  list.innerHTML = "";
  const steps = normalizedLaunchSteps(settings.launchSteps);
  settings.launchSteps = steps;
  if (steps.length === 0) {
    const empty = document.createElement("p");
    empty.className = "app-empty";
    empty.textContent = "No launch steps yet.";
    list.appendChild(empty);
    return;
  }
  steps.forEach((step, index) => list.appendChild(renderLaunchStep(step, index, steps.length)));
}

function renderLaunchStep(step, index, count) {
  const card = document.createElement("section");
  card.className = "launch-step";
  card.dataset.stepId = step.id;

  const header = document.createElement("div");
  header.className = "step-header";
  const type = document.createElement("select");
  type.className = "step-type";
  for (const [value, label] of [
    ["process", "Process"],
    ["uwp", "UWP"],
    ["steam", "Steam"],
    ["command", "Command"],
  ]) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = label;
    type.appendChild(option);
  }
  type.value = normalizeStepKind(step.settings.launchKind);
  type.addEventListener("change", () => {
    updateLaunchStepSettings(step.id, defaultStepSettings(type.value));
    activeMultiStepId = step.id;
    renderMultiSteps();
    persistSettings();
  });

  const actions = document.createElement("div");
  actions.className = "step-actions";
  actions.appendChild(stepActionButton("^", "Move step up", () => moveLaunchStep(index, -1), index === 0));
  actions.appendChild(stepActionButton("v", "Move step down", () => moveLaunchStep(index, 1), index === count - 1));
  actions.appendChild(stepActionButton("+", "Duplicate step", () => duplicateLaunchStep(index), false));
  actions.appendChild(stepActionButton("x", "Delete step", () => deleteLaunchStep(index), false));
  header.appendChild(type);
  header.appendChild(actions);
  card.appendChild(header);

  const grid = document.createElement("div");
  grid.className = "step-grid";
  if (normalizeStepKind(step.settings.launchKind) === "command") {
    renderCommandStepFields(grid, step);
  } else {
    renderAppStepFields(grid, step);
  }
  renderDelayField(grid, step);
  renderStepOptions(grid, step);
  card.appendChild(grid);
  return card;
}

function stepActionButton(text, title, onClick, disabled) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = text;
  button.title = title;
  button.disabled = disabled;
  button.addEventListener("click", onClick);
  return button;
}

function renderAppStepFields(grid, step) {
  const kind = normalizeStepKind(step.settings.launchKind);
  const row = stepRow(kind === "process" ? "App path" : kind === "uwp" ? "UWP app" : "Steam game");
  const inputRow = document.createElement("div");
  inputRow.className = kind === "process" ? "step-input-row" : "step-input-row no-file";
  const input = document.createElement("input");
  input.type = "text";
  input.autocomplete = "off";
  input.spellcheck = false;
  input.readOnly = kind !== "process";
  input.value = kind === "process" ? step.settings.appPath || "" : step.settings.displayName || "";
  input.placeholder = kind === "process" ? "C:\\Program Files\\..." : "Choose an app";
  input.addEventListener("input", () => {
    if (kind !== "process") {
      return;
    }
    const next = resetStepSelectionFields(step.settings, input.value.trim());
    updateLaunchStepSettings(step.id, next);
    persistSettings();
    debounceStepResolve(step.id, input.value.trim());
  });

  const picker = document.createElement("button");
  picker.type = "button";
  picker.className = "step-picker-button";
  picker.title = "Choose from detected apps";
  picker.textContent = "+";
  picker.addEventListener("click", () => openAppPicker(step.id));
  inputRow.appendChild(input);
  inputRow.appendChild(picker);

  if (kind === "process") {
    const browse = document.createElement("button");
    browse.type = "button";
    browse.className = "step-browse-button";
    browse.title = "Browse for an app, shortcut, or script";
    browse.textContent = "...";
    browse.addEventListener("click", () => {
      renderStatus("Opening file picker...");
      sendToPlugin({ event: "pickAppPath", stepId: step.id, settings: step.settings });
    });
    inputRow.appendChild(browse);
  }
  row.appendChild(inputRow);
  grid.appendChild(row);

  if (kind === "process") {
    renderStartInField(grid, step);
    renderArgumentsField(grid, step);
  }
}

function renderCommandStepFields(grid, step) {
  const shellRow = stepRow("Shell");
  const shell = document.createElement("select");
  for (const [value, label] of [
    ["cmd", "CMD"],
    ["powershell", "PowerShell"],
  ]) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = label;
    shell.appendChild(option);
  }
  shell.value = step.settings.commandShell === "powershell" ? "powershell" : "cmd";
  shell.addEventListener("change", () => {
    updateStepSetting(step.id, "commandShell", shell.value);
    persistSettings();
    sendStepResolveRequest(step.id);
  });
  shellRow.appendChild(shell);
  grid.appendChild(shellRow);

  const commandRow = stepRow("Command");
  const command = document.createElement("textarea");
  command.value = step.settings.command || "";
  command.spellcheck = false;
  command.addEventListener("input", () => {
    updateStepSetting(step.id, "command", command.value);
    persistSettings();
    debounceStepResolve(step.id, command.value);
  });
  commandRow.appendChild(command);
  grid.appendChild(commandRow);
  renderStartInField(grid, step);
}

function renderStartInField(grid, step) {
  const row = stepRow("Start in");
  const inputRow = document.createElement("div");
  inputRow.className = "step-input-row no-file";
  const input = document.createElement("input");
  input.type = "text";
  input.autocomplete = "off";
  input.spellcheck = false;
  input.value = step.settings.startIn || "";
  input.placeholder = "C:\\Program Files\\App";
  input.addEventListener("input", () => {
    updateStepSetting(step.id, "startIn", input.value.trim());
    updateStepSetting(step.id, "startInEdited", true);
    persistSettings();
  });
  const browse = document.createElement("button");
  browse.type = "button";
  browse.className = "step-browse-button";
  browse.title = "Browse for a startup folder";
  browse.textContent = "...";
  browse.addEventListener("click", () => {
    renderStatus("Opening folder picker...");
    sendToPlugin({ event: "pickStartIn", stepId: step.id, settings: step.settings });
  });
  inputRow.appendChild(input);
  inputRow.appendChild(browse);
  row.appendChild(inputRow);
  grid.appendChild(row);
}

function renderArgumentsField(grid, step) {
  const row = stepRow("Arguments");
  const input = document.createElement("input");
  input.type = "text";
  input.autocomplete = "off";
  input.spellcheck = false;
  input.value = step.settings.arguments || "";
  input.placeholder = "--example --flag";
  input.addEventListener("input", () => {
    updateStepSetting(step.id, "arguments", input.value.trim());
    updateStepSetting(step.id, "argumentsEdited", true);
    persistSettings();
  });
  row.appendChild(input);
  grid.appendChild(row);
}

function renderDelayField(grid, step) {
  const row = stepRow("Delay after");
  const input = document.createElement("input");
  input.type = "number";
  input.min = "0";
  input.step = "0.1";
  input.value = String((step.delayAfterMs || 0) / 1000);
  input.addEventListener("input", () => {
    settings.launchSteps = normalizedLaunchSteps(settings.launchSteps).map((candidate) =>
      candidate.id === step.id
        ? { ...candidate, delayAfterMs: Math.max(0, Math.round((Number.parseFloat(input.value) || 0) * 1000)) }
        : candidate
    );
    persistSettings();
  });
  row.appendChild(input);
  grid.appendChild(row);
}

function renderStepOptions(grid, step) {
  const kind = normalizeStepKind(step.settings.launchKind);
  const options = document.createElement("div");
  options.className = "step-options";
  if (kind === "process") {
    options.appendChild(stepSwitch("Run as admin", step.settings.runAsAdmin, () => toggleStepSetting(step.id, "runAsAdmin")));
    options.appendChild(stepSwitch("Kill existing instances", step.settings.killExisting, () => toggleStepSetting(step.id, "killExisting")));
    options.appendChild(stepSwitch("Start without tabbing in", step.settings.startNoActivate, () => toggleStepSetting(step.id, "startNoActivate")));
    options.appendChild(stepSwitch("Start hidden", step.settings.startHidden, () => toggleStepSetting(step.id, "startHidden")));
    options.appendChild(stepSwitch("Use app icon", step.settings.useAppIcon !== false, () => toggleStepSetting(step.id, "useAppIcon")));
  } else if (kind === "command") {
    options.appendChild(stepSwitch("Run as admin", step.settings.runAsAdmin, () => toggleStepSetting(step.id, "runAsAdmin")));
    options.appendChild(stepSwitch("Start without tabbing in", step.settings.startNoActivate, () => toggleStepSetting(step.id, "startNoActivate")));
    options.appendChild(stepSwitch("Start hidden", step.settings.startHidden, () => toggleStepSetting(step.id, "startHidden")));
  } else {
    options.appendChild(stepSwitch("Use app icon", step.settings.useAppIcon !== false, () => toggleStepSetting(step.id, "useAppIcon")));
  }
  grid.appendChild(options);
}

function stepRow(labelText) {
  const row = document.createElement("label");
  row.className = "step-row";
  const label = document.createElement("span");
  label.className = "step-row-label";
  label.textContent = labelText;
  row.appendChild(label);
  return row;
}

function stepSwitch(labelText, checked, onChange) {
  const label = document.createElement("label");
  label.className = "switch";
  const input = document.createElement("input");
  input.type = "checkbox";
  input.checked = !!checked;
  input.addEventListener("change", onChange);
  const text = document.createElement("span");
  text.textContent = labelText;
  label.appendChild(input);
  label.appendChild(text);
  return label;
}

function updateStepSetting(stepId, key, value) {
  settings.launchSteps = normalizedLaunchSteps(settings.launchSteps).map((step) =>
    step.id === stepId ? { ...step, settings: { ...step.settings, [key]: value } } : step
  );
}

function toggleStepSetting(stepId, key) {
  const step = findLaunchStep(stepId);
  if (!step) {
    return;
  }
  updateStepSetting(stepId, key, !step.settings[key]);
  persistSettings();
  if (key === "useAppIcon") {
    sendResolvedPathRequest();
  }
}

function moveLaunchStep(index, direction) {
  const steps = normalizedLaunchSteps(settings.launchSteps);
  const nextIndex = index + direction;
  if (nextIndex < 0 || nextIndex >= steps.length) {
    return;
  }
  [steps[index], steps[nextIndex]] = [steps[nextIndex], steps[index]];
  settings.launchSteps = steps;
  renderMultiSteps();
  persistSettings();
  sendResolvedPathRequest();
}

function duplicateLaunchStep(index) {
  const steps = normalizedLaunchSteps(settings.launchSteps);
  const copy = JSON.parse(JSON.stringify(steps[index]));
  copy.id = createStepId();
  steps.splice(index + 1, 0, copy);
  settings.launchSteps = steps;
  renderMultiSteps();
  persistSettings();
  sendResolvedPathRequest();
}

function deleteLaunchStep(index) {
  const steps = normalizedLaunchSteps(settings.launchSteps);
  steps.splice(index, 1);
  settings.launchSteps = steps;
  renderMultiSteps();
  persistSettings();
  sendResolvedPathRequest();
}

function addLaunchStep() {
  settings.launchSteps = normalizedLaunchSteps(settings.launchSteps);
  const step = {
    id: createStepId(),
    delayAfterMs: 0,
    settings: defaultStepSettings("process"),
  };
  settings.launchSteps.push(step);
  activeMultiStepId = step.id;
  renderMultiSteps();
  persistSettings();
}

function resetStepSelectionFields(stepSettings, appPath) {
  return {
    ...defaultStepSettings("process"),
    appPath,
    useAppIcon: stepSettings.useAppIcon !== false,
  };
}

function stepSettingsFromCatalogApp(kind, app) {
  const next = defaultStepSettings(kind);
  next.displayName = app.name || "";
  next.appPath = app.path || "";
  next.resolvedPath = app.targetPath || app.path || "";
  next.startIn = app.startIn || "";
  next.arguments = app.arguments || "";
  next.iconImage = app.iconImage || "";
  next.iconSource = app.iconSource || "";
  next.iconIndex = Number.isInteger(app.iconIndex) ? app.iconIndex : 0;
  next.iconType = app.iconType || "";
  next.preferredIconSource = app.iconSource || "";
  next.preferredIconIndex = Number.isInteger(app.iconIndex) ? app.iconIndex : 0;
  if (kind === "uwp") {
    next.uwpAppId = app.id || app.path || "";
    next.uwpPackageFamilyName = packageFamilyFromUWPAppID(next.uwpAppId);
  } else if (kind === "steam") {
    next.steamAppId = app.id || steamAppIDFromPath(app.path);
    next.steamInstallDir = app.installDir || "";
    next.startIn = next.steamInstallDir;
  }
  return next;
}

function debounceStepResolve(stepId, value) {
  clearTimeout(resolveTimer);
  resolveTimer = window.setTimeout(() => {
    const step = findLaunchStep(stepId);
    if (!step) {
      return;
    }
    const current = step.settings.command || step.settings.appPath || "";
    if (value === current) {
      sendStepResolveRequest(stepId);
    }
  }, 300);
}

function sendStepResolveRequest(stepId) {
  const step = findLaunchStep(stepId);
  if (!step) {
    return;
  }
  sendToPlugin({
    event: "resolvePath",
    stepId,
    settings: step.settings,
  });
}

function updateAppIcons(apps) {
  appCatalog = mergeAppCatalog(appCatalog, apps);
}

function mergeAppCatalog(base, updates) {
  const merged = [];
  const indexByKey = new Map();

  for (const app of base) {
    addMergedApp(merged, indexByKey, app);
  }
  for (const update of updates) {
    addMergedApp(merged, indexByKey, update);
  }

  const compacted = compactAppCatalog(merged);
  compacted.sort((left, right) => {
    const nameResult = String(left.name || "").localeCompare(String(right.name || ""), undefined, {
      sensitivity: "base",
    });
    if (nameResult !== 0) {
      return nameResult;
    }
    return String(left.path || "").localeCompare(String(right.path || ""), undefined, {
      sensitivity: "base",
    });
  });
  return compacted;
}

function compactAppCatalog(apps) {
  const exeTargets = new Set();
  for (const app of apps) {
    if (catalogKindForApp(app) !== "process" || !app?.path || !isExePath(app.path)) {
      continue;
    }
    exeTargets.add(appPathValueKey(app.targetPath || app.path));
  }

  const shortcutTargets = new Set();
  return apps.filter((app) => {
    if (!String(app?.path || app?.id || "").trim()) {
      return false;
    }
    if (catalogKindForApp(app) !== "process") {
      return true;
    }
    if (isShortcutPath(app.path) && app.targetPath && exeTargets.has(appPathValueKey(app.targetPath))) {
      return false;
    }
    if (isShortcutPath(app.path) && app.targetPath) {
      const key = appPathValueKey(app.targetPath);
      if (shortcutTargets.has(key)) {
        return false;
      }
      shortcutTargets.add(key);
    }
    return true;
  });
}

function addMergedApp(merged, indexByKey, app) {
  app = normalizeCatalogApp(app);
  if (!app || (!app.path && !app.id)) {
    return;
  }
  const keys = appIdentityKeys(app);
  const existingIndex = keys.find((key) => indexByKey.has(key));
  if (existingIndex) {
    const index = indexByKey.get(existingIndex);
    removeOldAppPathAlias(merged, indexByKey, index, app);
    merged[index] = mergeAppEntry(merged[index], app);
    for (const key of appIdentityKeys(merged[index])) {
      indexByKey.set(key, index);
    }
    return;
  }

  const index = merged.length;
  merged.push(app);
  for (const key of keys) {
    indexByKey.set(key, index);
  }
}

function removeOldAppPathAlias(merged, indexByKey, keepIndex, app) {
  if (catalogKindForApp(app) !== "process" || !app?.targetPath) {
    return;
  }
  const oldKey = appPathKey(app.shortcut || app.path);
  const newKey = appIdentityKey(app);
  if (!oldKey || oldKey === newKey || !indexByKey.has(oldKey)) {
    return;
  }
  const oldIndex = indexByKey.get(oldKey);
  if (oldIndex === keepIndex) {
    return;
  }
  merged[oldIndex] = {};
  indexByKey.delete(oldKey);
}

function normalizeCatalogApp(app) {
  if (!app || typeof app !== "object") {
    return app;
  }
  if (catalogKindForApp(app) !== "process" || !isShortcutPath(app.path) || !app.targetPath || !isExePath(app.targetPath)) {
    return app;
  }
  return {
    ...app,
    path: app.targetPath,
    shortcut: app.shortcut || app.path,
  };
}

function mergeAppEntry(base, update) {
  const keepExePath = shouldKeepExecutablePath(base, update);
  const keepShortcutPath = shouldKeepShortcutPath(base, update);
  const keepPath = keepExePath || keepShortcutPath;
  return {
    ...base,
    ...nonEmptyAppFields(update),
    name: keepPath && base.name ? base.name : update.name || base.name || "",
    path: keepPath ? base.path : update.path || base.path || "",
    arguments: keepShortcutPath && base.arguments ? base.arguments : update.arguments || base.arguments || "",
    source: keepShortcutPath && base.source ? base.source : update.source || base.source || "",
    iconImage: update.iconImage || base.iconImage || "",
    resolving: !!update.resolving && !update.targetPath,
  };
}

function nonEmptyAppFields(app) {
  const out = {};
  for (const key of ["name", "kind", "id", "path", "targetPath", "installDir", "startIn", "arguments", "iconSource", "iconType", "source", "shortcut"]) {
    if (app[key]) {
      out[key] = app[key];
    }
  }
  if (Number.isInteger(app.iconIndex)) {
    out.iconIndex = app.iconIndex;
  }
  return out;
}

function shouldKeepExecutablePath(base, update) {
  if (catalogKindForApp(base) !== "process" || !isExePath(base?.path) || !update?.shortcut || !update?.targetPath) {
    return false;
  }
  return appPathValueKey(base.targetPath || base.path) === appPathValueKey(update.targetPath);
}

function shouldKeepShortcutPath(base, update) {
  if (catalogKindForApp(base) !== "process" || !isShortcutPath(base?.path) || !isShortcutPath(update?.path) || !base?.targetPath || !update?.targetPath) {
    return false;
  }
  if (appPathValueKey(base.path) === appPathValueKey(update.path)) {
    return false;
  }
  return appPathValueKey(base.targetPath) === appPathValueKey(update.targetPath);
}

function appIdentityKeys(app) {
  const keys = [];
  const primary = appIdentityKey(app);
  if (primary) {
    keys.push(primary);
  }
  const pathKey = appPathKey(app.path);
  if (pathKey && pathKey !== primary) {
    keys.push(pathKey);
  }
  const shortcutKey = appPathKey(app.shortcut);
  if (shortcutKey && !keys.includes(shortcutKey)) {
    keys.push(shortcutKey);
  }
  return keys;
}

function appIdentityKey(app) {
  const kind = catalogKindForApp(app);
  if (kind !== "process" && app?.id) {
    return `kind:${kind}:${String(app.id).toLowerCase()}`;
  }
  if (app?.targetPath) {
    return `target:${String(app.targetPath).toLowerCase()}`;
  }
  return appPathKey(app?.path);
}

function appPathKey(path) {
  return path ? `path:${String(path).toLowerCase()}` : "";
}

function requestNextAppIconBatch() {
  if (!appCatalogLoaded || appIconRequestInFlight) {
    return;
  }

  const apps = [];
  for (const app of appCatalog) {
    if (app.resolving) {
      continue;
    }
    const key = appIconRequestKey(app);
    if (!key || app.iconImage || !app.iconSource || requestedAppIcons.has(key)) {
      continue;
    }
    requestedAppIcons.add(key);
    apps.push({
      kind: catalogKindForApp(app),
      id: app.id || "",
      path: app.path || "",
      targetPath: app.targetPath || "",
      installDir: app.installDir || "",
      iconSource: app.iconSource,
      iconIndex: Number.isInteger(app.iconIndex) ? app.iconIndex : 0,
      iconType: app.iconType || "",
    });
    if (apps.length >= APP_ICON_BATCH_LIMIT) {
      break;
    }
  }

  if (apps.length === 0) {
    return;
  }
  appIconRequestInFlight = true;
  sendToPlugin({
    event: "loadAppIcons",
    catalogKind: appCatalogKind || activePickerCatalogKind(),
    apps,
  });
}

function appIconRequestKey(app) {
  const source = String(app?.iconSource || "").trim();
  if (!source) {
    return "";
  }
  const kind = catalogKindForApp(app);
  const id = String(app?.id || app?.path || "").trim();
  if (!id) {
    return "";
  }
  const index = Number.isInteger(app.iconIndex) ? app.iconIndex : 0;
  const iconType = app.iconType || "";
  return `${kind}\u0000${id.toLowerCase()}\u0000${source.toLowerCase()}\u0000${index}\u0000${iconType}`;
}

function catalogKindForApp(app) {
  const kind = String(app?.kind || "").trim().toLowerCase();
  if (kind === "uwp" || kind === "steam") {
    return kind;
  }
  return "process";
}

function isExePath(path) {
  return String(path || "").trim().toLowerCase().endsWith(".exe");
}

function isShortcutPath(path) {
  return String(path || "").trim().toLowerCase().endsWith(".lnk");
}

function appPathValueKey(path) {
  return String(path || "").trim().toLowerCase();
}

function packageFamilyFromUWPAppID(appID) {
  const text = String(appID || "");
  const index = text.indexOf("!");
  return index > 0 ? text.slice(0, index) : "";
}

function steamAppIDFromPath(path) {
  const match = String(path || "").match(/steam:\/\/rungameid\/(\d+)/i);
  return match ? match[1] : "";
}

function handleAppPickerKeydown(event) {
  if (elements.appPicker().hidden) {
    return;
  }

  if (event.key === "Escape") {
    closeAppPicker();
    event.preventDefault();
    return;
  }

  if (event.key === "Enter" && filteredApps.length > 0) {
    selectCatalogApp(filteredApps[0]);
    event.preventDefault();
    return;
  }

  if (isEditableTarget(event.target)) {
    return;
  }

  const search = elements.appSearch();
  if (event.key === "Backspace") {
    search.value = search.value.slice(0, -1);
    renderAppList();
    search.focus();
    event.preventDefault();
    return;
  }

  if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
    search.value += event.key;
    renderAppList();
    search.focus();
    event.preventDefault();
  }
}

function isEditableTarget(target) {
  if (!target) {
    return false;
  }
  const tagName = String(target.tagName || "").toLowerCase();
  return tagName === "input" || tagName === "textarea" || target.isContentEditable;
}

function bindInputs() {
  elements.appPath().addEventListener("input", () => {
    if (!isProcessAction()) {
      return;
    }
    resetAppPathSelectionFields();
    persistSettings();
    debounceResolve(elements.appPath().value.trim());
  });

  elements.browseAppPath().addEventListener("click", () => {
    renderStatus("Opening file picker...");
    sendToPlugin({
      event: "pickAppPath",
      settings: currentActionSettings(),
    });
  });

  elements.browseApps().addEventListener("click", openAppPicker);
  elements.addLaunchStep().addEventListener("click", addLaunchStep);
  elements.closeAppPicker().addEventListener("click", closeAppPicker);
  elements.appSearch().addEventListener("input", renderAppList);
  elements.appSearch().addEventListener("keydown", (event) => {
    if (event.key === "Enter" && filteredApps.length > 0) {
      selectCatalogApp(filteredApps[0]);
      event.preventDefault();
    }
  });
  document.addEventListener("keydown", handleAppPickerKeydown);

  elements.browseStartIn().addEventListener("click", () => {
    renderStatus("Opening folder picker...");
    sendToPlugin({
      event: "pickStartIn",
      settings: currentActionSettings(),
    });
  });

  elements.startIn().addEventListener("input", () => {
    settings.startInEdited = true;
    persistSettings();
  });
  elements.args().addEventListener("input", () => {
    settings.argumentsEdited = true;
    persistSettings();
  });

  [
    elements.runAsAdmin(),
    elements.killExisting(),
    elements.startNoActivate(),
    elements.startHidden(),
    elements.useAppIcon(),
    elements.longPressToExit(),
  ].forEach((el) =>
    el.addEventListener("change", () => {
      persistSettings();
      if (el === elements.useAppIcon() && selectedLaunchValue()) {
        sendResolvedPathRequest();
      }
    })
  );
}

function connectElgatoStreamDeckSocket(
  inPort,
  inPluginUUID,
  inRegisterEvent,
  inInfo,
  inActionInfo
) {
  const port = Number.parseInt(inPort, 10);
  if (!port) {
    renderStatus("Invalid Stream Deck port.", "error");
    return;
  }

  propertyInspectorUUID = inPluginUUID || safeQs("pluginUUID");
  registerEvent = inRegisterEvent || safeQs("registerEvent");
  action = safeQs("action") || ACTIONS.process;

  const actionInfo = safeJsonParse(inActionInfo) || safeJsonParse(safeQs("actionInfo")) || {};
  if (actionInfo?.action) {
    action = actionInfo.action;
  }
  if (actionInfo?.context) {
    actionContext = actionInfo.context;
  }

  applyActionMode();
  resetCatalogState();

  if (actionInfo?.payload?.settings) {
    applySettings(actionInfo.payload.settings);
  } else {
    applySettings({});
  }

  const info = safeJsonParse(inInfo) || safeJsonParse(safeQs("info"));
  if (info && !action && info?.action) {
    action = info.action;
    applyActionMode();
  }

  websocket = new WebSocket(`ws://127.0.0.1:${port}`);
  websocket.onopen = () => {
    renderStatus(DEFAULT_LABEL, "ok");
    websocket.send(
      JSON.stringify({
        event: registerEvent || "registerPropertyInspector",
        uuid: propertyInspectorUUID,
      })
    );
  };
  websocket.onmessage = handleMessage;
}

function safeQs(name) {
  const params = new URLSearchParams(window.location.search);
  return params.get(name);
}

document.addEventListener("DOMContentLoaded", () => {
  bindInputs();
  renderStatus(DEFAULT_LABEL);
  applyActionMode();

  const params = new URLSearchParams(window.location.search);
  const port = params.get("port");
  const inPluginUUID = params.get("pluginUUID");
  const inRegisterEvent = params.get("registerEvent");
  const inActionInfo = params.get("actionInfo");
  const inInfo = params.get("info");
  if (params.get("action")) {
    action = params.get("action");
  }
  if (inPluginUUID && inRegisterEvent && port) {
    connectElgatoStreamDeckSocket(port, inPluginUUID, inRegisterEvent, inInfo, inActionInfo);
  }
});

window.connectElgatoStreamDeckSocket = connectElgatoStreamDeckSocket;
