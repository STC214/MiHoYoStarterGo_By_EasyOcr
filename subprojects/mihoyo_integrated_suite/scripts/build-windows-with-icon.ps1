param(
    [switch]$NoClean
)

$ErrorActionPreference = "Stop"

$projectRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$iconPath = Join-Path $projectRoot "build\windows\icon.ico"
$sysoPath = Join-Path $projectRoot "wailsicon_windows.syso"
$binExe = Join-Path $projectRoot "build\bin\MiHoYoStarterGo.exe"
$finalExe = Join-Path $projectRoot "build\MiHoYoStarterGo.exe"
$ocrProjectDir = Join-Path $projectRoot "genshin_ocr"
$ocrBundleDir = Join-Path $projectRoot "build\genshin_ocr"
$portableDir = Join-Path $projectRoot "build\portable"
$easyocrVenvSrc = Join-Path (Split-Path $projectRoot -Parent) "easyocr_genshin\.venv"

function Invoke-RobocopyStrict {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Target,
        [Parameter(Mandatory = $true)][string[]]$Args
    )

    New-Item -ItemType Directory -Path $Target -Force | Out-Null
    & robocopy $Source $Target @Args
    $code = $LASTEXITCODE
    if ($code -ge 8) {
        throw "robocopy failed (exit code=$code) source=$Source target=$Target"
    }
}

function Ensure-GoTool {
    param(
        [Parameter(Mandatory = $true)][string]$ExeName,
        [Parameter(Mandatory = $true)][string]$InstallPkg
    )

    $cmd = Get-Command $ExeName -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }

    $goPath = (go env GOPATH).Trim()
    if (-not [string]::IsNullOrWhiteSpace($goPath)) {
        $candidate = Join-Path $goPath "bin\$ExeName"
        if (Test-Path $candidate) {
            return $candidate
        }
    }

    Write-Host "[build] '$ExeName' not found. Installing $InstallPkg ..."
    go install $InstallPkg

    $cmd = Get-Command $ExeName -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }

    $goPath = (go env GOPATH).Trim()
    $candidate = Join-Path $goPath "bin\$ExeName"
    if (Test-Path $candidate) {
        return $candidate
    }

    throw "Failed to resolve tool: $ExeName"
}

if (-not (Test-Path $iconPath)) {
    throw "Icon file not found: $iconPath"
}

$rsrcPath = Ensure-GoTool -ExeName "rsrc.exe" -InstallPkg "github.com/akavel/rsrc@latest"
$wailsPath = Ensure-GoTool -ExeName "wails.exe" -InstallPkg "github.com/wailsapp/wails/v2/cmd/wails@latest"

Write-Host "[build] Embedding icon -> syso"
& $rsrcPath -ico $iconPath -o $sysoPath

$args = @("build", "-tags", "production")
if (-not $NoClean) {
    $args += "-clean"
}

Write-Host "[build] Running Wails build: $($args -join ' ')"
Push-Location $projectRoot
try {
    & $wailsPath @args
}
finally {
    Pop-Location
}

if (-not (Test-Path $binExe)) {
    throw "Expected build output not found: $binExe"
}

$copiedTarget = $finalExe
try {
    Copy-Item -Path $binExe -Destination $finalExe -Force
}
catch {
    $fallbackExe = Join-Path $projectRoot ("build\\MiHoYoStarterGo_" + (Get-Date -Format "yyyyMMdd_HHmmss") + ".exe")
    Copy-Item -Path $binExe -Destination $fallbackExe -Force
    $copiedTarget = $fallbackExe
    Write-Warning "Target exe is in use, copied to fallback path instead: $fallbackExe"
}

if (-not (Test-Path $ocrProjectDir)) {
    throw "OCR project directory not found: $ocrProjectDir"
}

Write-Host "[build] Building bundled genshin_ocr.exe"
Push-Location $ocrProjectDir
try {
    go build -o genshin_ocr.exe .
}
finally {
    Pop-Location
}

$ocrExe = Join-Path $ocrProjectDir "genshin_ocr.exe"
if (-not (Test-Path $ocrExe)) {
    throw "Expected OCR executable not found: $ocrExe"
}

Write-Host "[build] Preparing OCR runtime bundle"
New-Item -ItemType Directory -Path $ocrBundleDir -Force | Out-Null
Copy-Item -Path $ocrExe -Destination (Join-Path $ocrBundleDir "genshin_ocr.exe") -Force
foreach ($name in @("easyocr_runner.py", "easyocr_worker.py", "credentials.example.json", "credentials.json")) {
    $src = Join-Path $ocrProjectDir $name
    if (Test-Path $src) {
        Copy-Item -Path $src -Destination (Join-Path $ocrBundleDir $name) -Force
    }
}

$modelsDir = Join-Path $ocrProjectDir ".models"
if (Test-Path $modelsDir) {
    Invoke-RobocopyStrict -Source $modelsDir -Target (Join-Path $ocrBundleDir ".models") -Args @("/MIR", "/NFL", "/NDL", "/NJH", "/NJS", "/NP", "/R:1", "/W:1")
}

if (-not (Test-Path $easyocrVenvSrc)) {
    throw "EasyOCR Python runtime not found: $easyocrVenvSrc"
}
Invoke-RobocopyStrict -Source $easyocrVenvSrc -Target (Join-Path $ocrBundleDir ".venv") -Args @("/MIR", "/NFL", "/NDL", "/NJH", "/NJS", "/NP", "/R:1", "/W:1")

Write-Host "[build] Preparing portable folder"
New-Item -ItemType Directory -Path $portableDir -Force | Out-Null
Copy-Item -Path $copiedTarget -Destination (Join-Path $portableDir "MiHoYoStarterGo.exe") -Force
if (Test-Path (Join-Path $projectRoot "build\config.json")) {
    Copy-Item -Path (Join-Path $projectRoot "build\config.json") -Destination (Join-Path $portableDir "config.json") -Force
}
Invoke-RobocopyStrict -Source $ocrBundleDir -Target (Join-Path $portableDir "genshin_ocr") -Args @("/MIR", "/NFL", "/NDL", "/NJH", "/NJS", "/NP", "/R:1", "/W:1")

Write-Host "[build] Done."
Write-Host "  syso : $sysoPath"
Write-Host "  exe  : $binExe"
Write-Host "  copy : $copiedTarget"
Write-Host "  ocr  : $ocrBundleDir"
Write-Host "  portable : $portableDir"
