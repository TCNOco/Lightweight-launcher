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
  "appList",
  "appListEmpty",
]) {
  const listeners = {};
  elements.set(id, {
    value: "",
    checked: false,
    hidden: id === "appPicker",
    textContent: "",
    innerHTML: "",
    listeners,
    focus() {},
    appendChild() {},
    classList: {
      remove() {},
      add() {},
    },
    addEventListener(type, handler) {
      listeners[type] = handler;
    },
  });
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
assert.strictEqual(messages[0].payload.apps.length, 32);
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
assert.strictEqual(messages[1].payload.apps.length, 3);
assert.strictEqual(messages[1].payload.apps[0].path, "C:\\Apps\\App32.exe");
