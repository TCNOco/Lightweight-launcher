param(
    [Parameter(Mandatory = $true)]
    [string]$ExecutablePath
)

$ErrorActionPreference = "Stop"

# Read the executable as data; never start the plugin during this check.
$file = Get-Item -LiteralPath $ExecutablePath
$bytes = [IO.File]::ReadAllBytes($file.FullName)
$comparison = [StringComparison]::OrdinalIgnoreCase
$marker = "AutoHotkey"
$ascii = [Text.Encoding]::ASCII.GetString($bytes)
if ($ascii.IndexOf($marker, $comparison) -ge 0) {
    throw "Launcher binary contains the AutoHotkey text signature (including linked Go metadata)."
}
$unicode = [Text.Encoding]::Unicode.GetString($bytes)
if ($unicode.IndexOf($marker, $comparison) -ge 0) {
    throw "Launcher binary contains a UTF-16 AutoHotkey text signature."
}
if ($bytes.Length -gt 1) {
    $unicode = [Text.Encoding]::Unicode.GetString($bytes, 1, $bytes.Length - 1)
    if ($unicode.IndexOf($marker, $comparison) -ge 0) {
        throw "Launcher binary contains a UTF-16 AutoHotkey text signature at an odd byte offset."
    }
}
foreach ($value in @($file.VersionInfo.CompanyName, $file.VersionInfo.FileDescription)) {
    if ($value -and $value.IndexOf($marker, $comparison) -ge 0) {
        throw "Launcher version metadata contains the AutoHotkey text signature."
    }
}

Write-Host "Verified $($file.FullName): no AutoHotkey text signatures."
