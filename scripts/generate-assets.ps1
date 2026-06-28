param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64"
)

$ErrorActionPreference = "Stop"

$root = Resolve-Path (Join-Path $PSScriptRoot "..")
$imgs = Join-Path $root "co.tcno.streamdeck.lightweightlauncher.sdPlugin\imgs"
$manifestPath = Join-Path $root "co.tcno.streamdeck.lightweightlauncher.sdPlugin\manifest.json"
$cmdDir = Join-Path $root "cmd\lightweight-launcher"
$icoPath = Join-Path $cmdDir "lightweight-launcher.ico"
$rcPath = Join-Path $cmdDir "lightweight-launcher.rc"
$sysoPath = Join-Path $cmdDir "rsrc_windows_amd64.syso"

New-Item -ItemType Directory -Force -Path $imgs, $cmdDir | Out-Null
Add-Type -AssemblyName System.Drawing

function Format-SvgNumber {
    param([double]$Value)

    return $Value.ToString("0.###", [Globalization.CultureInfo]::InvariantCulture)
}

function New-LauncherBitmap {
    param(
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

    $textBrush.Dispose()
    $format.Dispose()
    $font.Dispose()
    $pen.Dispose()
    $brush.Dispose()
    $graphics.Dispose()

    return $bitmap
}

function New-LauncherPng {
    param(
        [string]$Path,
        [int]$Size,
        [int]$FontPercent = 34
    )

    $bitmap = New-LauncherBitmap -Size $Size -FontPercent $FontPercent
    try {
        $bitmap.Save($Path, [Drawing.Imaging.ImageFormat]::Png)
    } finally {
        $bitmap.Dispose()
    }
}

function Convert-GraphicsPathToSvgPath {
    param(
        [Drawing.Drawing2D.GraphicsPath]$Path
    )

    $points = $Path.PathPoints
    $types = $Path.PathTypes
    $parts = New-Object Collections.Generic.List[string]
    $index = 0

    while ($index -lt $points.Length) {
        $type = [int]$types[$index]
        $kind = $type -band 0x07
        $closed = ($type -band 0x80) -ne 0
        $point = $points[$index]

        switch ($kind) {
            0 {
                $parts.Add(("M{0} {1}" -f (Format-SvgNumber $point.X), (Format-SvgNumber $point.Y)))
                $index++
            }
            1 {
                $parts.Add(("L{0} {1}" -f (Format-SvgNumber $point.X), (Format-SvgNumber $point.Y)))
                if ($closed) {
                    $parts.Add("Z")
                }
                $index++
            }
            3 {
                if ($index + 2 -ge $points.Length) {
                    $index = $points.Length
                    break
                }
                $p1 = $points[$index]
                $p2 = $points[$index + 1]
                $p3 = $points[$index + 2]
                $parts.Add(("C{0} {1} {2} {3} {4} {5}" -f `
                    (Format-SvgNumber $p1.X), (Format-SvgNumber $p1.Y), `
                    (Format-SvgNumber $p2.X), (Format-SvgNumber $p2.Y), `
                    (Format-SvgNumber $p3.X), (Format-SvgNumber $p3.Y)))
                if (([int]$types[$index + 2] -band 0x80) -ne 0) {
                    $parts.Add("Z")
                }
                $index += 3
            }
            default {
                $index++
            }
        }
    }

    return [string]::Join(" ", $parts)
}

function New-LauncherTextSvgPath {
    $fontSize = 34
    $fontFamily = New-Object Drawing.FontFamily "Segoe UI"
    $format = New-Object Drawing.StringFormat
    $format.Alignment = [Drawing.StringAlignment]::Center
    $format.LineAlignment = [Drawing.StringAlignment]::Center
    $layout = New-Object Drawing.RectangleF 0, 0, 100, 100
    $path = New-Object Drawing.Drawing2D.GraphicsPath

    try {
        $path.AddString("LL", $fontFamily, [int][Drawing.FontStyle]::Bold, $fontSize, $layout, $format)
        return Convert-GraphicsPathToSvgPath -Path $path
    } finally {
        $path.Dispose()
        $format.Dispose()
        $fontFamily.Dispose()
    }
}

function New-IconDibBytes {
    param(
        [Drawing.Bitmap]$Bitmap
    )

    $width = $Bitmap.Width
    $height = $Bitmap.Height
    $pixelBytes = $width * $height * 4
    $maskStride = [int]([Math]::Floor(($width + 31) / 32)) * 4
    $maskBytes = $maskStride * $height
    $stream = New-Object IO.MemoryStream
    $writer = New-Object IO.BinaryWriter $stream

    try {
        $writer.Write([uint32]40)
        $writer.Write([int32]$width)
        $writer.Write([int32]($height * 2))
        $writer.Write([uint16]1)
        $writer.Write([uint16]32)
        $writer.Write([uint32]0)
        $writer.Write([uint32]$pixelBytes)
        $writer.Write([int32]0)
        $writer.Write([int32]0)
        $writer.Write([uint32]0)
        $writer.Write([uint32]0)

        for ($y = $height - 1; $y -ge 0; $y--) {
            for ($x = 0; $x -lt $width; $x++) {
                $color = $Bitmap.GetPixel($x, $y)
                $writer.Write([byte]$color.B)
                $writer.Write([byte]$color.G)
                $writer.Write([byte]$color.R)
                $writer.Write([byte]$color.A)
            }
        }

        if ($maskBytes -gt 0) {
            $writer.Write([byte[]]::new($maskBytes))
        }

        return $stream.ToArray()
    } finally {
        $writer.Dispose()
        $stream.Dispose()
    }
}

function New-MonochromeSvg {
    param(
        [string]$Path,
        [int]$Size
    )

    $textPath = New-LauncherTextSvgPath
    $svg = @"
<svg xmlns="http://www.w3.org/2000/svg" width="$Size" height="$Size" viewBox="0 0 100 100" fill="none">
  <circle cx="50" cy="50" r="34" stroke="#fff" stroke-width="11"/>
  <path fill="#fff" d="$textPath"/>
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

    foreach ($size in $sizes) {
        $bitmap = New-LauncherBitmap -Size $size -FontPercent 36
        try {
            $entries += [pscustomobject]@{
                Size = $size
                Bytes = New-IconDibBytes -Bitmap $bitmap
            }
        } finally {
            $bitmap.Dispose()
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
}

function ConvertTo-ResourceVersion {
    param([string]$Version)

    $parts = @($Version -split "\." | ForEach-Object {
        if ($_ -match "^\d+$") {
            [int]$_
        } else {
            0
        }
    })
    while ($parts.Count -lt 4) {
        $parts += 0
    }
    return ($parts[0..3] -join ",")
}

function Escape-ResourceString {
    param([string]$Value)

    return $Value.Replace('\', '\\').Replace('"', '\"')
}

function New-WindowsResource {
    param(
        [string]$IconPath,
        [string]$RcPath,
        [string]$SysoPath,
        [string]$Arch,
        [string]$Version,
        [string]$ProductName,
        [string]$CompanyName,
        [string]$Description,
        [string]$Copyright,
        [string]$Comments
    )

    $iconName = Split-Path -Leaf $IconPath
    $fileVersion = ConvertTo-ResourceVersion $Version
    $productName = Escape-ResourceString $ProductName
    $companyName = Escape-ResourceString $CompanyName
    $description = Escape-ResourceString $Description
    $copyright = Escape-ResourceString $Copyright
    $comments = Escape-ResourceString $Comments
    $versionText = Escape-ResourceString $Version
    $rc = @"
1 ICON "$iconName"

1 VERSIONINFO
FILEVERSION $fileVersion
PRODUCTVERSION $fileVersion
FILEFLAGSMASK 0x3fL
FILEFLAGS 0x0L
FILEOS 0x40004L
FILETYPE 0x1L
FILESUBTYPE 0x0L
BEGIN
    BLOCK "StringFileInfo"
    BEGIN
        BLOCK "040904B0"
        BEGIN
            VALUE "Comments", "$comments\0"
            VALUE "CompanyName", "$companyName\0"
            VALUE "FileDescription", "$description\0"
            VALUE "FileVersion", "$versionText\0"
            VALUE "InternalName", "lightweight-launcher\0"
            VALUE "LegalCopyright", "$copyright\0"
            VALUE "OriginalFilename", "lightweight-launcher.exe\0"
            VALUE "ProductName", "$productName\0"
            VALUE "ProductVersion", "$versionText\0"
        END
    END
    BLOCK "VarFileInfo"
    BEGIN
        VALUE "Translation", 0x0409, 1200
    END
END
"@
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
$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
$copyright = "Copyright (c) 2026 $($manifest.Author)"
New-WindowsResource -IconPath $icoPath -RcPath $rcPath -SysoPath $sysoPath -Arch $Arch -Version $manifest.Version -ProductName $manifest.Name -CompanyName $manifest.Author -Description $manifest.Description -Copyright $copyright -Comments $manifest.Description

Write-Host "Generated Stream Deck image assets in $imgs"
Write-Host "Generated Windows executable icon at $icoPath"
