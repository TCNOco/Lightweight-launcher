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
  "runAsAdmin",
  "killExisting",
  "startNoActivate",
  "longPressToExit",
  "status",
]) {
  elements.set(id, {
    value: "",
    checked: false,
    textContent: "",
    classList: { remove() {}, add() {} },
    addEventListener() {},
  });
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
sandbox.sendToPlugin({ event: "pickAppPath", settings: {} });
sandbox.setSettings({ appPath: "C:\\Windows\\System32\\notepad.exe" });

assert.strictEqual(messages[0].event, "registerPropertyInspector");
assert.strictEqual(messages[0].uuid, "propertyInspectorUUID");
assert.strictEqual(messages[1].event, "sendToPlugin");
assert.strictEqual(messages[1].context, "propertyInspectorUUID");
assert.strictEqual(messages[1].action, "co.tcno.streamdeck.lightweightlauncher.process");
assert.strictEqual(messages[2].event, "setSettings");
assert.strictEqual(messages[2].context, "propertyInspectorUUID");
