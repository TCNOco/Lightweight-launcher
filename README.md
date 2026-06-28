# Lightweight Launcher

A small Windows-only Elgato Stream Deck plugin for launching apps, shortcuts, PowerShell scripts, and batch files from a key.

## Features

- Launch `.exe`, `.lnk`, `.ps1`, `.bat`, and `.cmd` targets.
- Resolve Windows shortcuts into target path, arguments, and working directory.
- Optional run as admin, kill existing instances, and no-activate launch hint.
- Optional long press to exit after 500 ms.
- Native Go executable, no Node runtime.

## Build

```powershell
.\scripts\build-plugin.ps1
```

The script runs tests, builds `co.tcno.streamdeck.lightweightlauncher.sdPlugin\bin\lightweight-launcher.exe`, and writes `dist\LightweightLauncher.streamDeckPlugin`.

Use `-SkipTests` to package without running tests, or `-Arch arm64` for Windows ARM64.

## Install

Double-click `dist\LightweightLauncher.streamDeckPlugin`, or copy `co.tcno.streamdeck.lightweightlauncher.sdPlugin` into the Stream Deck plugins folder during development.

## Development

```powershell
$env:GOCACHE = Join-Path (Get-Location) ".gocache"
$env:GOMODCACHE = Join-Path (Get-Location) ".gomodcache"
go test ./...
```

The plugin manifest UUID is `co.tcno.streamdeck.lightweightlauncher`, and the action UUID is `co.tcno.streamdeck.lightweightlauncher.process`.
