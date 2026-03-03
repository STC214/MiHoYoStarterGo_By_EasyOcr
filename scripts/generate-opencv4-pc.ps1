param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot ".."),
    [string]$Prefix = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
if ([string]::IsNullOrWhiteSpace($Prefix)) {
    $Prefix = Join-Path $ProjectRoot ".local\conda\Library"
}
$Prefix = (Resolve-Path $Prefix).Path

$libDir = Join-Path $Prefix "lib"
$includeDir = Join-Path $Prefix "include"
$pkgConfigDir = Join-Path $libDir "pkgconfig"
$pcPath = Join-Path $pkgConfigDir "opencv4.pc"

if (-not (Test-Path $libDir)) {
    throw "opencv lib directory not found: $libDir"
}
if (-not (Test-Path $includeDir)) {
    throw "opencv include directory not found: $includeDir"
}

$opencvLibs = Get-ChildItem -Path $libDir -Filter "opencv*.lib" -File -ErrorAction Stop |
    Sort-Object Name |
    ForEach-Object { "-l" + [System.IO.Path]::GetFileNameWithoutExtension($_.Name) }

if ($opencvLibs.Count -eq 0) {
    throw "no opencv*.lib found under $libDir"
}

New-Item -ItemType Directory -Path $pkgConfigDir -Force | Out-Null

$prefixUnix = ($Prefix -replace "\\", "/")
$libsLine = "-L`${libdir} " + ($opencvLibs -join " ")

$pcContent = @(
    "prefix=$prefixUnix"
    'exec_prefix=${prefix}'
    'libdir=${prefix}/lib'
    'includedir=${prefix}/include'
    ""
    "Name: OpenCV"
    "Description: Open Source Computer Vision Library"
    "Version: 4.13.0"
    "Libs: $libsLine"
    'Cflags: -I${includedir}'
) -join "`n"

Set-Content -Path $pcPath -Value $pcContent -Encoding UTF8
Write-Host "[OK] generated $pcPath"
