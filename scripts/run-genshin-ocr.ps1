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
$appDir = Join-Path $projectRoot "subprojects\genshin_ocr"
$pythonCandidates = @()
if (-not [string]::IsNullOrWhiteSpace($env:EASYOCR_PYTHON)) {
    $pythonCandidates += $env:EASYOCR_PYTHON
}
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
    $exePath = Join-Path $appDir "build\genshin_ocr.exe"
    & go build -work -o $exePath .
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE"
    }

    & $exePath @finalArgs
    if ($LASTEXITCODE -ne 0) {
        throw "genshin_ocr exited with code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}
