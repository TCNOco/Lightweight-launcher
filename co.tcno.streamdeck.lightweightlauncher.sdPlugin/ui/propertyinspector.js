const DEFAULT_SETTINGS = {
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
  longPressToExit: false,
  startInEdited: false,
  argumentsEdited: false,
};

const DEFAULT_LABEL = "";

let websocket = null;
let action = null;
let actionContext = null;
let propertyInspectorUUID = null;
let registerEvent = null;

const elements = {
  appPath: () => document.getElementById("appPath"),
  startIn: () => document.getElementById("startIn"),
  args: () => document.getElementById("arguments"),
  browseAppPath: () => document.getElementById("browseAppPath"),
  browseStartIn: () => document.getElementById("browseStartIn"),
  runAsAdmin: () => document.getElementById("runAsAdmin"),
  killExisting: () => document.getElementById("killExisting"),
  startNoActivate: () => document.getElementById("startNoActivate"),
  startHidden: () => document.getElementById("startHidden"),
  useAppIcon: () => document.getElementById("useAppIcon"),
  longPressToExit: () => document.getElementById("longPressToExit"),
  status: () => document.getElementById("status"),
};

const settings = { ...DEFAULT_SETTINGS };
let resolveTimer = null;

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

function currentActionSettings() {
  return {
    appPath: elements.appPath().value.trim(),
    resolvedPath: settings.resolvedPath || "",
    scriptPath: settings.scriptPath || "",
    startIn: elements.startIn().value.trim(),
    arguments: elements.args().value.trim(),
    runAsAdmin: elements.runAsAdmin().checked,
    killExisting: elements.killExisting().checked,
    startNoActivate: elements.startNoActivate().checked,
    startHidden: elements.startHidden().checked,
    useAppIcon: elements.useAppIcon().checked,
    iconImage: settings.iconImage || "",
    iconSource: settings.iconSource || "",
    iconIndex: Number.isInteger(settings.iconIndex) ? settings.iconIndex : 0,
    longPressToExit: elements.longPressToExit().checked,
    startInEdited: !!settings.startInEdited,
    argumentsEdited: !!settings.argumentsEdited,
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
  const appPath = elements.appPath().value.trim();
  if (!appPath) {
    renderStatus("Enter an app path.", "error");
    return;
  }

  renderStatus("Resolving path...");
  sendToPlugin({
    event: "resolvePath",
    settings: currentActionSettings(),
  });
}

function applySettings(next) {
  const merged = {
    ...DEFAULT_SETTINGS,
    ...next,
  };

  Object.assign(settings, merged);

  elements.appPath().value = merged.appPath || "";
  elements.startIn().value = merged.startIn || "";
  elements.args().value = merged.arguments || "";
  elements.runAsAdmin().checked = !!merged.runAsAdmin;
  elements.killExisting().checked = !!merged.killExisting;
  elements.startNoActivate().checked = !!merged.startNoActivate;
  elements.startHidden().checked = !!merged.startHidden;
  elements.useAppIcon().checked = merged.useAppIcon !== false;
  elements.longPressToExit().checked = !!merged.longPressToExit;

  if (!settings.appPath) {
    renderStatus(DEFAULT_LABEL);
  }
}

function persistSettings() {
  const next = currentActionSettings();
  Object.assign(settings, next);
  setSettings(next);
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
  if (payload.settings) {
    applySettings(payload.settings);
    setSettings(payload.settings);
  }

  if (payload.event === "pathResolved" && payload.settings) {
    renderStatus(`Resolved: ${payload.settings.resolvedPath || payload.settings.appPath || "path ok"}`, "ok");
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

function bindInputs() {
  elements.appPath().addEventListener("input", () => {
    settings.resolvedPath = "";
    settings.iconImage = "";
    settings.iconSource = "";
    settings.iconIndex = 0;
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
  ].forEach(
    (el) =>
      el.addEventListener("change", () => {
        persistSettings();
        if (el === elements.useAppIcon() && elements.appPath().value.trim()) {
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
  action = safeQs("action") || "co.tcno.streamdeck.lightweightlauncher.process";

  const actionInfo = safeJsonParse(inActionInfo) || safeJsonParse(safeQs("actionInfo")) || {};
  if (actionInfo?.action) {
    action = actionInfo.action;
  }
  if (actionInfo?.context) {
    actionContext = actionInfo.context;
  }

  if (actionInfo?.payload?.settings) {
    applySettings(actionInfo.payload.settings);
  }

  const info = safeJsonParse(inInfo) || safeJsonParse(safeQs("info"));
  if (info && !action && info?.action) {
    action = info.action;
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
