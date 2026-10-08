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

function New-PluginArchive {
    param(
        [Parameter(Mandatory = $true)]
        [string]$SourceDir,
        [Parameter(Mandatory = $true)]
        [string]$DestinationPath
    )

    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem

    $sourceRoot = (Resolve-Path $SourceDir).Path.TrimEnd("\", "/")
    $rootName = Split-Path $sourceRoot -Leaf

    if (Test-Path $DestinationPath) {
        Remove-Item -LiteralPath $DestinationPath -Force
    }

    $archive = [System.IO.Compression.ZipFile]::Open($DestinationPath, [System.IO.Compression.ZipArchiveMode]::Create)
    try {
        Get-ChildItem -LiteralPath $sourceRoot -Recurse -File | ForEach-Object {
            $relativePath = $_.FullName.Substring($sourceRoot.Length + 1).Replace("\", "/")
            $entryPath = "$rootName/$relativePath"
            [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
                $archive,
                $_.FullName,
                $entryPath,
                [System.IO.Compression.CompressionLevel]::Optimal
            ) | Out-Null
        }
    } finally {
        $archive.Dispose()
    }
}

function Test-PluginArchive {
    param(
        [Parameter(Mandatory = $true)]
        [string]$ArchivePath,
        [Parameter(Mandatory = $true)]
        [string]$PluginName
    )

    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem

    $archive = [System.IO.Compression.ZipFile]::OpenRead($ArchivePath)
    try {
        $entries = @($archive.Entries | ForEach-Object { $_.FullName })
        if ($entries.Count -eq 0) {
            throw "Package archive is empty."
        }
        if ($entries | Where-Object { $_.Contains("\") }) {
            throw "Package archive contains Windows path separators."
        }
        if ($entries -notcontains "$PluginName/manifest.json") {
            throw "Package archive is missing $PluginName/manifest.json."
        }
    } finally {
        $archive.Dispose()
    }
}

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
if ($LASTEXITCODE -ne 0) {
    throw "Go build failed with exit code $LASTEXITCODE."
}
& (Join-Path $PSScriptRoot "test-launcher-binary.ps1") -ExecutablePath $exePath

if (Test-Path $packagePath) {
    Remove-Item -LiteralPath $packagePath -Force
}

New-PluginArchive -SourceDir $pluginDir -DestinationPath $packagePath
Test-PluginArchive -ArchivePath $packagePath -PluginName $pluginName

Write-Host "Built $exePath"
Write-Host "Packaged $packagePath"
