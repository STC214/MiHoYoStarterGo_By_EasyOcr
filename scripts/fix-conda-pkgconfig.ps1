param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot ".."),
    [string]$CondaPrefix = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
if ([string]::IsNullOrWhiteSpace($CondaPrefix)) {
    $CondaPrefix = Join-Path $ProjectRoot ".local\conda"
}
$CondaPrefix = (Resolve-Path $CondaPrefix).Path

$libraryPrefix = Join-Path $CondaPrefix "Library"
$pkgConfigDir = Join-Path $libraryPrefix "lib\pkgconfig"

if (-not (Test-Path $pkgConfigDir)) {
    throw "pkgconfig directory not found: $pkgConfigDir"
}

& (Join-Path $ProjectRoot "scripts\generate-opencv4-pc.ps1") -ProjectRoot $ProjectRoot -Prefix $libraryPrefix

$leptPcPath = Join-Path $pkgConfigDir "lept.pc"
$leptContent = @(
    "prefix=$($libraryPrefix -replace '\\','/')"
    'exec_prefix=${prefix}'
    'libdir=${prefix}/lib'
    'includedir=${prefix}/include'
    ""
    "Name: lept"
    "Description: Leptonica compatibility pkg-config file for gosseract"
    "Version: 1.87.0"
    "Libs: -L`${libdir} -lleptonica-1.87.0"
    "Cflags: -I`${includedir} -I`${includedir}/leptonica"
) -join "`n"
Set-Content -Path $leptPcPath -Value $leptContent -Encoding UTF8
Write-Host "[OK] generated $leptPcPath"
