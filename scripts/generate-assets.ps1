param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64"
)

$ErrorActionPreference = "Stop"

$root = Resolve-Path (Join-Path $PSScriptRoot "..")
$imgs = Join-Path $root "co.tcno.streamdeck.lightweightlauncher.sdPlugin\imgs"
$cmdDir = Join-Path $root "cmd\lightweight-launcher"
$icoPath = Join-Path $cmdDir "lightweight-launcher.ico"
$rcPath = Join-Path $cmdDir "lightweight-launcher.rc"
$sysoPath = Join-Path $cmdDir "rsrc_windows_amd64.syso"

New-Item -ItemType Directory -Force -Path $imgs, $cmdDir | Out-Null
Add-Type -AssemblyName System.Drawing

function New-LauncherPng {
    param(
        [string]$Path,
        [int]$Size,
        [int]$FontPercent = 34
    )

    $bitmap = New-Object Drawing.Bitmap $Size, $Size, ([Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $graphics = [Drawing.Graphics]::FromImage($bitmap)
    $graphics.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $graphics.TextRenderingHint = [Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    $graphics.Clear([Drawing.Color]::Transparent)

    $accent = [Drawing.Color]::FromArgb(255, 26, 139, 255)
    $accent2 = [Drawing.Color]::FromArgb(255, 52, 211, 153)
    $foreground = [Drawing.Color]::FromArgb(255, 245, 247, 250)

    $stroke = [Math]::Max(2, [int]($Size * 0.11))
    $margin = [Math]::Max(2, [int]($Size * 0.16))
    $rect = New-Object Drawing.Rectangle $margin, $margin, ($Size - ($margin * 2)), ($Size - ($margin * 2))
    $brush = New-Object Drawing.Drawing2D.LinearGradientBrush $rect, $accent, $accent2, 35
    $pen = New-Object Drawing.Pen $brush, $stroke
    $graphics.DrawEllipse($pen, $rect)

    $fontSize = [Math]::Max(7, [int]($Size * ($FontPercent / 100)))
    $font = New-Object Drawing.Font "Segoe UI", $fontSize, ([Drawing.FontStyle]::Bold), ([Drawing.GraphicsUnit]::Pixel)
    $format = New-Object Drawing.StringFormat
    $format.Alignment = [Drawing.StringAlignment]::Center
    $format.LineAlignment = [Drawing.StringAlignment]::Center
    $textBrush = New-Object Drawing.SolidBrush $foreground
    $graphics.DrawString("LL", $font, $textBrush, (New-Object Drawing.RectangleF 0, 0, $Size, $Size), $format)

    $bitmap.Save($Path, [Drawing.Imaging.ImageFormat]::Png)

    $textBrush.Dispose()
    $format.Dispose()
    $font.Dispose()
    $pen.Dispose()
    $brush.Dispose()
    $graphics.Dispose()
    $bitmap.Dispose()
}

function New-MonochromeSvg {
    param(
        [string]$Path,
        [int]$Size
    )

    $stroke = [Math]::Max(2, [int]($Size * 0.11))
    $radius = [Math]::Round(($Size / 2) - $stroke - 1, 2)
    $fontSize = [Math]::Max(6, [int]($Size * 0.34))
    $svg = @"
<svg xmlns="http://www.w3.org/2000/svg" width="$Size" height="$Size" viewBox="0 0 $Size $Size">
  <circle cx="$($Size / 2)" cy="$($Size / 2)" r="$radius" fill="none" stroke="#fff" stroke-width="$stroke"/>
  <text x="50%" y="50%" fill="#fff" font-family="Segoe UI, Arial, sans-serif" font-size="$fontSize" font-weight="700" text-anchor="middle" dominant-baseline="central">LL</text>
</svg>
"@
    [IO.File]::WriteAllText($Path, $svg.Trim(), [Text.UTF8Encoding]::new($false))
}

function Write-UInt16LE {
    param([IO.BinaryWriter]$Writer, [int]$Value)
    $Writer.Write([uint16]$Value)
}

function Write-UInt32LE {
    param([IO.BinaryWriter]$Writer, [int]$Value)
    $Writer.Write([uint32]$Value)
}

function New-LauncherIco {
    param(
        [string]$Path
    )

    $sizes = @(16, 24, 32, 48, 64, 128, 256)
    $entries = @()
    $tempDir = Join-Path ([IO.Path]::GetTempPath()) ("ll-icon-" + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tempDir | Out-Null

    try {
        foreach ($size in $sizes) {
            $pngPath = Join-Path $tempDir "$size.png"
            New-LauncherPng -Path $pngPath -Size $size -FontPercent 36
            $entries += [pscustomobject]@{
                Size = $size
                Bytes = [IO.File]::ReadAllBytes($pngPath)
            }
        }

        $stream = New-Object IO.FileStream $Path, ([IO.FileMode]::Create), ([IO.FileAccess]::Write)
        $writer = New-Object IO.BinaryWriter $stream
        try {
            Write-UInt16LE $writer 0
            Write-UInt16LE $writer 1
            Write-UInt16LE $writer $entries.Count

            $offset = 6 + ($entries.Count * 16)
            foreach ($entry in $entries) {
                $dim = if ($entry.Size -eq 256) { 0 } else { $entry.Size }
                $writer.Write([byte]$dim)
                $writer.Write([byte]$dim)
                $writer.Write([byte]0)
                $writer.Write([byte]0)
                Write-UInt16LE $writer 1
                Write-UInt16LE $writer 32
                Write-UInt32LE $writer $entry.Bytes.Length
                Write-UInt32LE $writer $offset
                $offset += $entry.Bytes.Length
            }

            foreach ($entry in $entries) {
                $writer.Write([byte[]]$entry.Bytes)
            }
        } finally {
            $writer.Dispose()
            $stream.Dispose()
        }
    } finally {
        Remove-Item -LiteralPath $tempDir -Recurse -Force
    }
}

function New-WindowsResource {
    param(
        [string]$IconPath,
        [string]$RcPath,
        [string]$SysoPath,
        [string]$Arch
    )

    $iconName = Split-Path -Leaf $IconPath
    $rc = "1 ICON `"$iconName`""
    [IO.File]::WriteAllText($RcPath, $rc, [Text.UTF8Encoding]::new($false))

    if ($Arch -ne "amd64") {
        return
    }

    $windres = Get-Command windres -ErrorAction SilentlyContinue
    if (-not $windres) {
        Write-Warning "windres was not found; existing executable icon resource was left unchanged."
        return
    }

    Push-Location (Split-Path -Parent $RcPath)
    try {
        & $windres.Source -i (Split-Path -Leaf $RcPath) -O coff -F pe-x86-64 -o $SysoPath
        if ($LASTEXITCODE -ne 0) {
            throw "windres failed with exit code $LASTEXITCODE"
        }
    } finally {
        Pop-Location
    }
}

Remove-Item -LiteralPath (Join-Path $imgs "categoryIcon.png") -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath (Join-Path $imgs "categoryIcon@2x.png") -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath (Join-Path $imgs "actionIcon.png") -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath (Join-Path $imgs "actionIcon@2x.png") -Force -ErrorAction SilentlyContinue

New-LauncherPng -Path (Join-Path $imgs "pluginIcon.png") -Size 256
New-LauncherPng -Path (Join-Path $imgs "pluginIcon@2x.png") -Size 512
New-MonochromeSvg -Path (Join-Path $imgs "categoryIconSvg.svg") -Size 28
New-MonochromeSvg -Path (Join-Path $imgs "categoryIconSvg@2x.svg") -Size 56
New-MonochromeSvg -Path (Join-Path $imgs "actionIconSvg.svg") -Size 20
New-MonochromeSvg -Path (Join-Path $imgs "actionIconSvg@2x.svg") -Size 40
New-LauncherPng -Path (Join-Path $imgs "actionDefault.png") -Size 72
New-LauncherPng -Path (Join-Path $imgs "actionDefault@2x.png") -Size 144
New-LauncherIco -Path $icoPath
New-WindowsResource -IconPath $icoPath -RcPath $rcPath -SysoPath $sysoPath -Arch $Arch

Write-Host "Generated Stream Deck image assets in $imgs"
Write-Host "Generated Windows executable icon at $icoPath"
