const fs = require("fs");
const vm = require("vm");
const path = require("path");
const assert = require("assert");

const source = fs.readFileSync(
  path.join(__dirname, "..", "co.tcno.streamdeck.lightweightlauncher.sdPlugin", "ui", "propertyinspector.js"),
  "utf8"
);

const messages = [];
const elements = new Map();

for (const id of [
  "appFieldLabel",
  "singlePanel",
  "multiPanel",
  "addLaunchStep",
  "launchSteps",
  "appPath",
  "startIn",
  "arguments",
  "browseApps",
  "browseAppPath",
  "browseStartIn",
  "runAsAdmin",
  "killExisting",
  "startNoActivate",
  "startHidden",
  "useAppIcon",
  "longPressToExit",
  "status",
  "appPicker",
  "appSearch",
  "closeAppPicker",
  "appPickerStatus",
  "appPickerStatusText",
  "appList",
  "appListEmpty",
]) {
  const listeners = {};
  const classes = new Set();
  elements.set(id, {
    value: "",
    checked: false,
    hidden: id === "appPicker" || id === "appPickerStatus",
    textContent: "",
    innerHTML: "",
    readOnly: false,
    placeholder: "",
    listeners,
    focus() {},
    appendChild() {},
    setAttribute(name, value) {
      this[name] = value;
    },
    classList: {
      remove(...names) {
        names.forEach((name) => classes.delete(name));
      },
      add(name) {
        classes.add(name);
      },
      contains(name) {
        return classes.has(name);
      },
    },
    addEventListener(type, handler) {
      listeners[type] = handler;
    },
  });
}

const processOnlyNodes = Array.from({ length: 6 }, () => ({ hidden: false }));

function createMockElement(tagName = "div") {
  const listeners = {};
  const classes = new Set();
  return {
    tagName: String(tagName).toUpperCase(),
    value: "",
    checked: false,
    hidden: false,
    disabled: false,
    readOnly: false,
    textContent: "",
    innerHTML: "",
    className: "",
    dataset: {},
    children: [],
    style: {},
    autocomplete: "",
    spellcheck: true,
    focus() {},
    appendChild(child) {
      this.children.push(child);
      return child;
    },
    setAttribute(name, value) {
      this[name] = value;
    },
    addEventListener(type, handler) {
      listeners[type] = handler;
    },
    listeners,
    classList: {
      remove(...names) {
        names.forEach((name) => classes.delete(name));
      },
      add(name) {
        classes.add(name);
      },
      contains(name) {
        return classes.has(name);
      },
    },
  };
}

const sandbox = {
  console,
  URLSearchParams,
  Set,
  JSON,
  socketShim: {
    readyState: 1,
    send(message) {
      messages.push(JSON.parse(message));
    },
  },
  WebSocket: {
    OPEN: 1,
  },
  clearTimeout() {},
  window: {
    location: { search: "" },
    setTimeout() {},
  },
  document: {
    getElementById: (id) => elements.get(id),
    querySelectorAll: (selector) => (selector === "[data-process-only]" ? processOnlyNodes : []),
    createElement: createMockElement,
    addEventListener() {},
  },
};

vm.createContext(sandbox);
vm.runInContext(source, sandbox);
vm.runInContext(
  `
  websocket = socketShim;
  propertyInspectorUUID = "propertyInspectorUUID";
  action = "co.tcno.streamdeck.lightweightlauncher.process";
  actionContext = "actionInstanceContext";
  `,
  sandbox
);
vm.runInContext("bindInputs()", sandbox);

const merged = vm.runInContext(
  `mergeAppCatalog(
    ${JSON.stringify([
      { name: "App", path: "C:\\Tools\\App.exe", targetPath: "C:\\Tools\\App.exe", iconSource: "C:\\Tools\\App.exe" },
      { name: "App Shortcut", path: "C:\\Shortcuts\\App.lnk" },
    ])},
    ${JSON.stringify([
      { name: "App Shortcut", path: "C:\\Shortcuts\\App.lnk", targetPath: "C:\\Tools\\App.exe", arguments: "--from-shortcut", iconSource: "C:\\Tools\\App.exe" },
    ])}
  )`,
  sandbox
);

assert.strictEqual(merged.length, 1);
assert.strictEqual(merged[0].path, "C:\\Tools\\App.exe");

const shortcutOnlyMerged = vm.runInContext(
  `mergeAppCatalog(
    ${JSON.stringify([
      { name: "App One", path: "C:\\Desktop\\App One.lnk", resolving: true },
      { name: "App Two", path: "C:\\ProgramData\\Microsoft\\Windows\\Start Menu\\Programs\\App Two.lnk" },
    ])},
    ${JSON.stringify([
      { name: "App One", path: "C:\\Desktop\\App One.lnk", targetPath: "C:\\Tools\\App.exe", arguments: "--one", iconSource: "C:\\Tools\\App.exe" },
      { name: "App Two", path: "C:\\ProgramData\\Microsoft\\Windows\\Start Menu\\Programs\\App Two.lnk", targetPath: "C:\\Tools\\App.exe", arguments: "--two", iconSource: "C:\\Tools\\App.exe" },
    ])}
  )`,
  sandbox
);

assert.strictEqual(shortcutOnlyMerged.length, 1);
assert.strictEqual(shortcutOnlyMerged[0].path, "C:\\Tools\\App.exe");
assert.strictEqual(shortcutOnlyMerged[0].resolving, false);

messages.length = 0;
sandbox.selectedApp = {
  name: "Discord",
  path: "C:\\Users\\tcno\\AppData\\Local\\Discord\\Update.exe",
  targetPath: "C:\\Users\\tcno\\AppData\\Local\\Discord\\Update.exe",
  startIn: "C:\\Users\\tcno\\AppData\\Local\\Discord",
  arguments: "--processStart Discord.exe",
  iconSource: "C:\\Users\\tcno\\AppData\\Local\\Discord\\app.ico",
  iconIndex: 0,
  iconImage: "data:image/png;base64,AA==",
};
vm.runInContext("selectCatalogApp(selectedApp)", sandbox);
assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.appPath, sandbox.selectedApp.path);
assert.strictEqual(messages[0].payload.preferredIconSource, sandbox.selectedApp.iconSource);
assert.strictEqual(messages[0].payload.iconSource, sandbox.selectedApp.iconSource);
assert.strictEqual(messages[0].payload.iconImage, "");
assert.strictEqual(messages[0].payload.startIn, sandbox.selectedApp.startIn);
assert.strictEqual(messages[0].payload.arguments, sandbox.selectedApp.arguments);
messages.length = 0;

elements.get("appPath").value = "C:\\Users\\tcno\\Downloads\\files\\center.ahk";
elements.get("appPath").listeners.input();

assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.appPath, "C:\\Users\\tcno\\Downloads\\files\\center.ahk");
assert.strictEqual(messages[0].payload.startIn, "");
assert.strictEqual(messages[0].payload.arguments, "");
assert.strictEqual(messages[0].payload.startInEdited, false);
assert.strictEqual(messages[0].payload.argumentsEdited, false);
assert.strictEqual(messages[0].payload.iconSource, "");
assert.strictEqual(messages[0].payload.preferredIconSource, "");
messages.length = 0;

vm.runInContext(
  `
  action = ACTIONS.uwp;
  applySettings({});
  `,
  sandbox
);
sandbox.selectedUWP = {
  name: "Calculator",
  kind: "uwp",
  id: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App",
  path: "shell:AppsFolder\\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App",
  targetPath: "shell:AppsFolder\\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App",
  iconSource: "C:\\Program Files\\WindowsApps\\Calculator\\Assets\\Logo.png",
  iconType: "image",
  iconImage: "data:image/png;base64,UWP=",
};
vm.runInContext("selectCatalogApp(selectedUWP)", sandbox);

assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.launchKind, "uwp");
assert.strictEqual(messages[0].payload.displayName, "Calculator");
assert.strictEqual(messages[0].payload.uwpAppId, sandbox.selectedUWP.id);
assert.strictEqual(messages[0].payload.uwpPackageFamilyName, "Microsoft.WindowsCalculator_8wekyb3d8bbwe");
assert.strictEqual(messages[0].payload.appPath, sandbox.selectedUWP.path);
assert.strictEqual(messages[0].payload.startIn, "");
assert.strictEqual(messages[0].payload.arguments, "");
assert.strictEqual(messages[0].payload.iconType, "image");
assert.strictEqual(messages[0].payload.iconImage, "");
assert.strictEqual(messages[1].payload.catalogKind, "uwp");
messages.length = 0;

vm.runInContext(
  `
  action = ACTIONS.steam;
  applySettings({});
  `,
  sandbox
);
sandbox.selectedSteam = {
  name: "Half-Life",
  kind: "steam",
  id: "70",
  path: "steam://rungameid/70",
  targetPath: "steam://rungameid/70",
  installDir: "D:\\Steam\\steamapps\\common\\Half-Life",
  iconSource: "C:\\Program Files (x86)\\Steam\\appcache\\librarycache\\70\\logo.png",
  iconType: "image",
  iconImage: "data:image/png;base64,STEAM=",
};
vm.runInContext("selectCatalogApp(selectedSteam)", sandbox);

assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.launchKind, "steam");
assert.strictEqual(messages[0].payload.displayName, "Half-Life");
assert.strictEqual(messages[0].payload.steamAppId, "70");
assert.strictEqual(messages[0].payload.steamInstallDir, sandbox.selectedSteam.installDir);
assert.strictEqual(messages[0].payload.appPath, "steam://rungameid/70");
assert.strictEqual(messages[0].payload.startIn, sandbox.selectedSteam.installDir);
assert.strictEqual(messages[0].payload.arguments, "");
assert.strictEqual(messages[0].payload.iconType, "image");
assert.strictEqual(messages[0].payload.iconImage, "");
assert.strictEqual(messages[1].payload.catalogKind, "steam");
messages.length = 0;

vm.runInContext(
  `
  action = ACTIONS.multi;
  applySettings({ launchSteps: [] });
  addLaunchStep();
  `,
  sandbox
);
assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.launchKind, "multi");
assert.strictEqual(messages[0].payload.launchSteps.length, 1);
assert.strictEqual(messages[0].payload.launchSteps[0].settings.launchKind, "process");
const multiStepId = messages[0].payload.launchSteps[0].id;
messages.length = 0;

sandbox.multiStepId = multiStepId;
vm.runInContext(
  `
  updateLaunchStepSettings(multiStepId, defaultStepSettings("command"));
  updateStepSetting(multiStepId, "commandShell", "powershell");
  updateStepSetting(multiStepId, "command", "Write-Output hi");
  updateStepSetting(multiStepId, "startHidden", true);
  persistSettings();
  `,
  sandbox
);
assert.strictEqual(messages[0].payload.launchKind, "multi");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.launchKind, "command");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.commandShell, "powershell");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.command, "Write-Output hi");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.startHidden, true);
messages.length = 0;

vm.runInContext(
  `
  applySettings({ launchSteps: [{ id: "step-app", settings: { launchKind: "process", useAppIcon: true } }] });
  multiPickerStepId = "step-app";
  selectCatalogApp(selectedApp);
  `,
  sandbox
);
assert.strictEqual(messages[0].event, "setSettings");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.appPath, sandbox.selectedApp.path);
assert.strictEqual(messages[0].payload.launchSteps[0].settings.arguments, sandbox.selectedApp.arguments);
assert.strictEqual(messages[0].payload.launchSteps[0].settings.iconImage, "");
assert.strictEqual(messages[0].payload.launchSteps[0].settings.preferredIconSource, sandbox.selectedApp.iconSource);
assert.strictEqual(messages[1].payload.event, "resolvePath");
assert.strictEqual(messages[1].payload.settings.launchKind, "multi");
messages.length = 0;

vm.runInContext(
  `
  applySettings({ launchSteps: [{ id: "steam-step", settings: { launchKind: "steam" } }] });
  openAppPicker("steam-step");
  `,
  sandbox
);
assert.strictEqual(messages[0].payload.event, "listApps");
assert.strictEqual(messages[0].payload.catalogKind, "steam");
messages.length = 0;

vm.runInContext(
  `
  action = ACTIONS.process;
  applySettings({});
  `,
  sandbox
);

const apps = Array.from({ length: 35 }, (_, index) => {
  const suffix = String(index).padStart(2, "0");
  return {
    name: `App ${suffix}`,
    path: `C:\\Apps\\App${suffix}.exe`,
    targetPath: `C:\\Apps\\App${suffix}.exe`,
    iconSource: `C:\\Apps\\App${suffix}.exe`,
    iconIndex: 0,
  };
});

elements.get("appPicker").hidden = false;
vm.runInContext(
  `
  appCatalog = ${JSON.stringify(apps)};
  appCatalogLoaded = true;
  appCatalogFullyLoaded = false;
  appCatalogLoading = true;
  requestedAppIcons = new Set();
  appIconRequestInFlight = false;
  updateAppPickerStatus();
  `,
  sandbox
);

assert.strictEqual(elements.get("appPickerStatus").hidden, false);
assert.strictEqual(elements.get("appPickerStatusText").textContent, "Finding apps... 35 found");
assert.strictEqual(elements.get("appPickerStatus").classList.contains("loading"), true);

vm.runInContext(
  `
  appCatalogFullyLoaded = true;
  appCatalogLoading = false;
  appIconRequestInFlight = true;
  updateAppPickerStatus();
  `,
  sandbox
);

assert.strictEqual(elements.get("appPickerStatusText").textContent, "Loading icons... 0/35");
assert.strictEqual(elements.get("appPickerStatus").classList.contains("loading"), true);

vm.runInContext(
  `
  appIconRequestInFlight = false;
  requestedAppIcons = new Set(appCatalog.map((app) => appIconRequestKey(app)));
  updateAppPickerStatus();
  `,
  sandbox
);

assert.strictEqual(elements.get("appPickerStatusText").textContent, "35 apps ready");
assert.strictEqual(elements.get("appPickerStatus").classList.contains("done"), true);
elements.get("appPicker").hidden = true;

vm.runInContext(
  `
  appCatalog = ${JSON.stringify(apps)};
  appCatalogLoaded = true;
  appCatalogFullyLoaded = false;
  appCatalogLoading = true;
  requestedAppIcons = new Set();
  appIconRequestInFlight = false;
  requestNextAppIconBatch();
  requestNextAppIconBatch();
  `,
  sandbox
);

assert.strictEqual(messages.length, 1);
assert.strictEqual(messages[0].payload.event, "loadAppIcons");
assert.strictEqual(messages[0].payload.catalogKind, "process");
assert.strictEqual(messages[0].payload.apps.length, 32);
assert.strictEqual(messages[0].payload.apps[0].kind, "process");
assert.strictEqual(messages[0].payload.apps[0].path, "C:\\Apps\\App00.exe");

sandbox.iconResponse = {
  data: JSON.stringify({
    event: "sendToPropertyInspector",
    payload: {
      event: "appIconsLoaded",
      apps: [
        {
          path: "C:\\Apps\\App00.exe",
          iconSource: "C:\\Apps\\App00.exe",
          iconIndex: 0,
          iconImage: "data:image/png;base64,AA==",
        },
      ],
    },
  }),
};

vm.runInContext("handleMessage(iconResponse)", sandbox);

assert.strictEqual(messages.length, 1);

sandbox.iconDoneResponse = {
  data: JSON.stringify({
    event: "sendToPropertyInspector",
    payload: {
      event: "appIconsLoaded",
      done: true,
    },
  }),
};

vm.runInContext("handleMessage(iconDoneResponse)", sandbox);

assert.strictEqual(messages.length, 2);
assert.strictEqual(messages[1].payload.event, "loadAppIcons");
assert.strictEqual(messages[1].payload.catalogKind, "process");
assert.strictEqual(messages[1].payload.apps.length, 3);
assert.strictEqual(messages[1].payload.apps[0].path, "C:\\Apps\\App32.exe");
