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
  const classes = new Set();
  elements.set(id, {
    value: "",
    checked: false,
    hidden: id === "appPicker" || id === "appPickerStatus",
    textContent: "",
    innerHTML: "",
    readOnly: false,
    placeholder: "",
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
    addEventListener() {},
  });
}

function createMockElement(tagName = "div") {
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
    focus() {},
    appendChild(child) {
      this.children.push(child);
      return child;
    },
    setAttribute(name, value) {
      this[name] = value;
    },
    addEventListener() {},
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
  window: {
    location: { search: "?context=propertyInspectorContext" },
    setTimeout() {},
  },
  document: {
    getElementById: (id) => elements.get(id),
    querySelectorAll: (selector) => (selector === "[data-process-only]" ? [] : []),
    createElement: createMockElement,
    addEventListener() {},
  },
};

sandbox.WebSocket = function WebSocket(url) {
  this.url = url;
  this.readyState = sandbox.WebSocket.OPEN;
  this.send = (message) => messages.push(JSON.parse(message));
  sandbox.socket = this;
};
sandbox.WebSocket.OPEN = 1;

vm.createContext(sandbox);
vm.runInContext(source, sandbox);

sandbox.connectElgatoStreamDeckSocket(
  "1234",
  "propertyInspectorUUID",
  "registerPropertyInspector",
  {},
  {
    action: "co.tcno.streamdeck.lightweightlauncher.process",
    context: "actionInstanceContext",
    payload: { settings: {} },
  }
);
sandbox.socket.onopen();
const status = elements.get("status");
assert.strictEqual(status.hidden, true);
assert.strictEqual(status.textContent, "");
sandbox.sendToPlugin({ event: "pickAppPath", settings: {} });
sandbox.setSettings({ appPath: "C:\\Windows\\System32\\notepad.exe" });

assert.strictEqual(messages[0].event, "registerPropertyInspector");
assert.strictEqual(messages[0].uuid, "propertyInspectorUUID");
assert.strictEqual(messages[1].event, "sendToPlugin");
assert.strictEqual(messages[1].context, "propertyInspectorUUID");
assert.strictEqual(messages[1].action, "co.tcno.streamdeck.lightweightlauncher.process");
assert.strictEqual(messages[1].payload.actionContext, "actionInstanceContext");
assert.strictEqual(messages[2].event, "setSettings");
assert.strictEqual(messages[2].context, "propertyInspectorUUID");
assert.strictEqual(sandbox.currentActionSettings().useAppIcon, true);
elements.get("startHidden").checked = true;
assert.strictEqual(sandbox.currentActionSettings().startHidden, true);
sandbox.renderStatus("Something failed.", "error");
assert.strictEqual(status.hidden, false);
assert.strictEqual(status.textContent, "Something failed.");
assert.strictEqual(status.classList.contains("error"), true);
