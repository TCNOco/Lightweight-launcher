$ErrorActionPreference = "Stop"

$root = Resolve-Path (Join-Path $PSScriptRoot "..")
$imgs = Join-Path $root "co.tcno.streamdeck.lightweightlauncher.sdPlugin\imgs"
New-Item -ItemType Directory -Force -Path $imgs | Out-Null

Add-Type -AssemblyName System.Drawing

function New-LauncherIcon {
    param(
        [string]$Path,
        [int]$Size,
        [string]$Text,
        [bool]$KeyImage = $false
    )

    $bitmap = New-Object Drawing.Bitmap $Size, $Size
    $graphics = [Drawing.Graphics]::FromImage($bitmap)
    $graphics.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $graphics.TextRenderingHint = [Drawing.Text.TextRenderingHint]::AntiAliasGridFit

    $background = [Drawing.Color]::FromArgb(255, 27, 31, 36)
    $accent = [Drawing.Color]::FromArgb(255, 26, 139, 255)
    $accent2 = [Drawing.Color]::FromArgb(255, 52, 211, 153)
    $foreground = [Drawing.Color]::FromArgb(255, 245, 247, 250)

    $graphics.Clear($background)

    $margin = [Math]::Max(1, [int]($Size * 0.12))
    $rect = New-Object Drawing.Rectangle $margin, $margin, ($Size - ($margin * 2)), ($Size - ($margin * 2))
    $brush = New-Object Drawing.Drawing2D.LinearGradientBrush $rect, $accent, $accent2, 35
    $graphics.FillEllipse($brush, $rect)

    if ($KeyImage) {
        $inner = [Math]::Max(2, [int]($Size * 0.21))
        $innerRect = New-Object Drawing.Rectangle $inner, $inner, ($Size - ($inner * 2)), ($Size - ($inner * 2))
        $innerBrush = New-Object Drawing.SolidBrush ([Drawing.Color]::FromArgb(235, 17, 21, 26))
        $graphics.FillEllipse($innerBrush, $innerRect)
        $innerBrush.Dispose()
    }

    $fontSize = [Math]::Max(6, [int]($Size * 0.35))
    $font = New-Object Drawing.Font "Segoe UI", $fontSize, ([Drawing.FontStyle]::Bold), ([Drawing.GraphicsUnit]::Pixel)
    $format = New-Object Drawing.StringFormat
    $format.Alignment = [Drawing.StringAlignment]::Center
    $format.LineAlignment = [Drawing.StringAlignment]::Center
    $textBrush = New-Object Drawing.SolidBrush $foreground
    $graphics.DrawString($Text, $font, $textBrush, (New-Object Drawing.RectangleF 0, 0, $Size, $Size), $format)

    $bitmap.Save($Path, [Drawing.Imaging.ImageFormat]::Png)

    $textBrush.Dispose()
    $format.Dispose()
    $font.Dispose()
    $brush.Dispose()
    $graphics.Dispose()
    $bitmap.Dispose()
}

New-LauncherIcon -Path (Join-Path $imgs "pluginIcon.png") -Size 28 -Text "LL"
New-LauncherIcon -Path (Join-Path $imgs "pluginIcon@2x.png") -Size 56 -Text "LL"
New-LauncherIcon -Path (Join-Path $imgs "categoryIcon.png") -Size 28 -Text "LL"
New-LauncherIcon -Path (Join-Path $imgs "categoryIcon@2x.png") -Size 56 -Text "LL"
New-LauncherIcon -Path (Join-Path $imgs "actionIcon.png") -Size 20 -Text ">"
New-LauncherIcon -Path (Join-Path $imgs "actionIcon@2x.png") -Size 40 -Text ">"
New-LauncherIcon -Path (Join-Path $imgs "actionDefault.png") -Size 72 -Text "LL" -KeyImage $true
New-LauncherIcon -Path (Join-Path $imgs "actionDefault@2x.png") -Size 144 -Text "LL" -KeyImage $true

Write-Host "Generated Stream Deck image assets in $imgs"
