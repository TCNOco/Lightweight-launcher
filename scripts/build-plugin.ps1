param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64",
    [switch]$SkipTests
)

$ErrorActionPreference = "Stop"

$root = Resolve-Path (Join-Path $PSScriptRoot "..")
$pluginName = "co.tcno.streamdeck.lightweightlauncher.sdPlugin"
$pluginDir = Join-Path $root $pluginName
$binDir = Join-Path $pluginDir "bin"
$distDir = Join-Path $root "dist"
$exePath = Join-Path $binDir "lightweight-launcher.exe"
$packagePath = Join-Path $distDir "LightweightLauncher.streamDeckPlugin"

New-Item -ItemType Directory -Force -Path $binDir, $distDir | Out-Null

& (Join-Path $PSScriptRoot "generate-assets.ps1") -Arch $Arch

$env:GOOS = "windows"
$env:GOARCH = $Arch
$env:CGO_ENABLED = "0"

if (-not $SkipTests) {
    $env:GOCACHE = Join-Path $root ".gocache"
    $env:GOMODCACHE = Join-Path $root ".gomodcache"
    go test ./...
    if (Get-Command node -ErrorAction SilentlyContinue) {
        node (Join-Path $root "tests\propertyinspector-context.test.js")
        node (Join-Path $root "tests\propertyinspector-app-picker.test.js")
    } else {
        Write-Warning "Node.js was not found; skipping property inspector tests."
    }
}

$env:GOCACHE = Join-Path $root ".gocache"
$env:GOMODCACHE = Join-Path $root ".gomodcache"
go build -trimpath -gcflags=all=-l -ldflags "-s -w" -o $exePath ./cmd/lightweight-launcher

$zipPath = Join-Path $distDir "LightweightLauncher.zip"
if (Test-Path $packagePath) {
    Remove-Item -LiteralPath $packagePath -Force
}
if (Test-Path $zipPath) {
    Remove-Item -LiteralPath $zipPath -Force
}

Compress-Archive -Path $pluginDir -DestinationPath $zipPath -Force
Move-Item -LiteralPath $zipPath -Destination $packagePath

Write-Host "Built $exePath"
Write-Host "Packaged $packagePath"
