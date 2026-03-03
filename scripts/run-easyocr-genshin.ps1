param(
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ArgsForApp
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

[Console]::InputEncoding = [System.Text.UTF8Encoding]::new($false)
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$OutputEncoding = [Console]::OutputEncoding
try { chcp 65001 > $null } catch {}

. (Join-Path $PSScriptRoot "activate-local-env.ps1")

$projectRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$appDir = Join-Path $projectRoot "subprojects\easyocr_genshin"

function Test-WritableDirectory([string]$PathValue) {
    if ([string]::IsNullOrWhiteSpace($PathValue)) {
        return $false
    }
    try {
        New-Item -ItemType Directory -Force -Path $PathValue | Out-Null
        $probe = Join-Path $PathValue ".__write_probe"
        Set-Content -Path $probe -Value "ok" -Encoding ascii
        return $true
    } catch {
        return $false
    }
}

$goTmpFallback = Join-Path $appDir ".tmp_go"
if (-not (Test-WritableDirectory $env:GOTMPDIR)) {
    if (-not (Test-WritableDirectory $goTmpFallback)) {
        throw "GOTMPDIR is not writable and fallback path is unavailable: $goTmpFallback"
    }
    $env:GOTMPDIR = $goTmpFallback
}

$goCacheFallback = Join-Path $appDir ".go_cache"
if (-not (Test-WritableDirectory $env:GOCACHE)) {
    if (-not (Test-WritableDirectory $goCacheFallback)) {
        throw "GOCACHE is not writable and fallback path is unavailable: $goCacheFallback"
    }
    $env:GOCACHE = $goCacheFallback
}

$pythonCandidates = @()
if (-not [string]::IsNullOrWhiteSpace($env:EASYOCR_PYTHON)) {
    $pythonCandidates += $env:EASYOCR_PYTHON
}
$pythonCandidates += @(
    (Join-Path $appDir ".venv\Scripts\python.exe")
)
if (-not [string]::IsNullOrWhiteSpace($env:CONDA_PREFIX)) {
    $pythonCandidates += (Join-Path $env:CONDA_PREFIX "python.exe")
}
$pythonCandidates += @(
    (Join-Path $env:GOPATH "python_envs\easyocr_genshin_venv\Scripts\python.exe")
)
$easyPython = ""
foreach ($candidate in $pythonCandidates) {
    if (Test-Path $candidate) {
        $easyPython = $candidate
        break
    }
}

$finalArgs = @()
if ((-not [string]::IsNullOrWhiteSpace($easyPython)) -and (-not ($ArgsForApp -contains "-python"))) {
    $finalArgs += @("-python", $easyPython)
}
$finalArgs += $ArgsForApp

Push-Location $appDir
try {
    $exePath = Join-Path $appDir "build\easyocr_genshin.exe"
    & go build -work -o $exePath .
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE"
    }

    & $exePath @finalArgs
    if ($LASTEXITCODE -ne 0) {
        throw "easyocr_genshin exited with code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}
