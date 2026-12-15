# Lightweight Launcher

<p align="center">
  <img src="co.tcno.streamdeck.lightweightlauncher.sdPlugin/imgs/actionDefault@2x.png" alt="Lightweight Launcher icon" width="120" height="120">
</p>

<p align="center">
  <strong>A small Windows Stream Deck plugin for launching apps, shortcuts, and scripts.</strong>
</p>

<p align="center">
  <img alt="Stream Deck SDK" src="https://img.shields.io/badge/Stream%20Deck%20SDK-2-1f6feb">
  <img alt="Windows 10+" src="https://img.shields.io/badge/Windows-10%2B-0078d4">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00add8">
  <img alt="License GPL-3.0" src="https://img.shields.io/badge/License-GPL--3.0-2f855a">
</p>

Lightweight Launcher adds a **Process Launcher** action to the Elgato Stream Deck app. Drop it on a key, choose a target, and the plugin starts it from a native Go executable instead of a Node runtime.

The property inspector accepts normal Windows paths. If you choose a shortcut or script, the plugin resolves the launcher details before saving the settings.

## Demo

<video src="https://github.com/user-attachments/assets/c478a983-4f4c-4675-b276-3d5f52887904" controls width="822" height="524"></video>

Video not playing? Open [demo.webm](docs/demo.webm) (VP9) or [demo.mp4](docs/demo.mp4) (H.264).

## What It Launches

| Target | What happens |
| --- | --- |
| `.exe` | Launches the executable with the configured arguments and working directory. |
| `.lnk` | Reads the shortcut target, arguments, working directory, and icon location, then stores the resolved launch settings. |
| `.ps1` | Uses Windows PowerShell with `-NoProfile -ExecutionPolicy Bypass -File`. |
| `.bat` / `.cmd` | Uses `cmd.exe /D /C call`. |
| `.ahk` | Uses the registered Windows Open command for `.ahk` files, including the interpreter's launcher and fixed arguments. |

## Key Behavior

- Short press launches the configured target.
- Long press can exit the target after 500 ms.
- `Run as admin` uses the Windows `runas` shell verb.
- Each button press launches independently, so a pending UAC prompt does not hold up other buttons. Steps within a multi-launch still run in order.
- `Kill existing instances` stops matching processes before launch.
- Script killing matches the script path in the command line, so it does not kill every `powershell.exe` or `cmd.exe`.
- `Start without tabbing in` requests `SW_SHOWNOACTIVATE` through `ShellExecuteW`.
- `Start hidden` launches normal apps minimized and starts script hosts with no console window.
- `Use app icon` extracts the selected executable or shortcut icon and applies it to the key.
- The App path row can open either a native file picker or a searchable Start Menu/Desktop app list.

## Install

Build the plugin package:

```powershell
.\scripts\build-plugin.ps1
```

Then install:

```powershell
Start-Process .\dist\LightweightLauncher.streamDeckPlugin
```

During development, you can also copy the plugin folder into the Stream Deck plugin directory:

```powershell
Copy-Item `
  -Recurse `
  -Force `
  .\co.tcno.streamdeck.lightweightlauncher.sdPlugin `
  "$env:APPDATA\Elgato\StreamDeck\Plugins\co.tcno.streamdeck.lightweightlauncher.sdPlugin"
```

Restart the Stream Deck app after replacing a development copy.

## Use

1. Open the Stream Deck app.
2. Find **Lightweight Launcher** in the action list.
3. Drag **Process Launcher** onto a key.
4. Pick an app, shortcut, or script in **App path**.
5. Adjust **Start in**, **Arguments**, and the launch options.

The Stream Deck app still controls the key title. The plugin supplies the default key image and the launch behavior.

The Windows icon button beside **App path** crawls the Start Menu and Desktop folders only when pressed. The app list is sorted by name, shows extracted icons, and filters as you type.

## Build Options

```powershell
# Build amd64, run Go tests, run the property inspector tests when Node is available
.\scripts\build-plugin.ps1

# Package without tests
.\scripts\build-plugin.ps1 -SkipTests

# Build for Windows on ARM64
.\scripts\build-plugin.ps1 -Arch arm64
```

The build script:

- regenerates Stream Deck and executable icon assets;
- runs `go test ./...`;
- runs the property inspector tests when `node` is available;
- builds `co.tcno.streamdeck.lightweightlauncher.sdPlugin\bin\lightweight-launcher.exe`;
- writes `dist\LightweightLauncher.streamDeckPlugin`.

## Test

Use a workspace-local Go cache to avoid machine-wide cache changes:

```powershell
$env:GOCACHE = Join-Path (Get-Location) ".gocache"
$env:GOMODCACHE = Join-Path (Get-Location) ".gomodcache"
go test ./...
node .\tests\propertyinspector-context.test.js
node .\tests\propertyinspector-app-picker.test.js
```

## Project Layout

| Path | Purpose |
| --- | --- |
| `cmd/lightweight-launcher` | Stream Deck plugin executable entry point and Windows icon resource. |
| `internal/plugin` | Stream Deck websocket events, key press timing, launch, kill, and property inspector messages. |
| `internal/launcher` | Windows launch, shortcut, script association, picker, and process-kill logic. |
| `internal/sdws` | Minimal Stream Deck websocket client. |
| `co.tcno.streamdeck.lightweightlauncher.sdPlugin` | Plugin manifest, property inspector UI, icons, and packaged binary output. |
| `scripts` | Asset generation and plugin packaging scripts. |
| `tests` | Property inspector context regression test. |

## Troubleshooting

**Stream Deck says the plugin is not compatible with this operating system.**  
Build on Windows, then install the generated `.streamDeckPlugin`. The manifest declares Windows 10 or newer, and the packaged executable is built for the selected Windows architecture.

**The action appears in the wrong category.**  
Check `Category` in `co.tcno.streamdeck.lightweightlauncher.sdPlugin\manifest.json`. The expected category is `Lightweight Launcher`.

**The file picker never opens.**  
Install the latest package, restart the Stream Deck app, and check the plugin logs under:

```text
%APPDATA%\Elgato\StreamDeck\Plugins\co.tcno.streamdeck.lightweightlauncher.sdPlugin
```

**An AutoHotkey script does not start.**  
Install AutoHotkey and ensure `.ahk` files have a registered Open command. The plugin uses that command, so the installed interpreter's launcher handles `#Requires` and version selection. If the association is missing or its command is unsupported, choosing the script reports an error. Existing saved interpreter paths and script arguments remain usable.

**A binary scanner reports the plugin as AutoHotkey.**

Earlier builds embedded interpreter discovery strings in the Go executable. AutoHotkey-Finder's binary scan matched those strings and classified the launcher as AutoHotkey. Script launching now uses Windows file associations, removing that dedicated discovery code. Launching an `.ahk` script still starts the installed interpreter; games that require it to be closed can reject that process. Compatibility with ARC Raiders and its anti-cheat has not been verified.

## License

GPL-3.0. See [LICENSE](LICENSE).
