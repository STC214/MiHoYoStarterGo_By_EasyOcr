param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot ".."),
    [string]$EnvDir = "",
    [string]$VenvDir = "",
    [string]$PythonVersion = "3.11",
    [string]$BasePython = "",
    [switch]$AllowSystemConda,
    [switch]$CpuTorch
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
. (Join-Path $ProjectRoot "scripts\activate-local-env.ps1") -ProjectRoot $ProjectRoot

if ([string]::IsNullOrWhiteSpace($EnvDir)) {
    if (-not [string]::IsNullOrWhiteSpace($env:CONDA_PREFIX)) {
        $condaBase = Split-Path $env:CONDA_PREFIX -Parent
        $EnvDir = Join-Path $condaBase "envs\easyocr_genshin"
    } else {
        $EnvDir = Join-Path $env:GOPATH "python_envs\easyocr_genshin"
    }
}
if ([string]::IsNullOrWhiteSpace($VenvDir)) {
    $VenvDir = Join-Path $env:GOPATH "python_envs\easyocr_genshin_venv"
}

$pipCache = if (-not [string]::IsNullOrWhiteSpace($env:PIP_CACHE_DIR)) { $env:PIP_CACHE_DIR } else { Join-Path $EnvDir "_pip_cache" }
$tmpDir = if (-not [string]::IsNullOrWhiteSpace($env:TMP)) { Join-Path $env:TMP "easyocr_genshin_pip" } else { Join-Path $EnvDir "_tmp" }
New-Item -ItemType Directory -Force -Path $pipCache, $tmpDir | Out-Null
$env:PIP_CACHE_DIR = $pipCache
$env:TEMP = $tmpDir
$env:TMP = $tmpDir
$env:TMPDIR = $tmpDir
$env:PIP_DISABLE_PIP_VERSION_CHECK = "1"

foreach ($k in @("PIP_NO_INDEX", "PIP_FIND_LINKS", "PIP_PROXY", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy")) {
    Remove-Item "Env:$k" -ErrorAction SilentlyContinue
}
if ([string]::IsNullOrWhiteSpace($env:PIP_INDEX_URL)) {
    $env:PIP_INDEX_URL = "https://pypi.org/simple"
}

$condaExe = ""
$condaCandidates = @()
if (-not [string]::IsNullOrWhiteSpace($env:CONDA_PREFIX)) {
    $condaCandidates += (Join-Path $env:CONDA_PREFIX "Scripts\conda.exe")
    $condaCandidates += (Join-Path $env:CONDA_PREFIX "condabin\conda.bat")
    $condaBase = Split-Path $env:CONDA_PREFIX -Parent
    if (-not [string]::IsNullOrWhiteSpace($condaBase)) {
        $condaCandidates += (Join-Path $condaBase "condabin\conda.bat")
    }
}
foreach ($candidate in $condaCandidates) {
    if (Test-Path $candidate) {
        $condaExe = $candidate
        break
    }
}
if ([string]::IsNullOrWhiteSpace($condaExe)) {
    if ($AllowSystemConda) {
        $condaCmd = Get-Command conda -ErrorAction SilentlyContinue
        if ($null -ne $condaCmd) {
            $condaExe = $condaCmd.Source
        }
    }
}

function Resolve-BasePython([string]$ProjectRoot, [string]$BasePython) {
    if (-not [string]::IsNullOrWhiteSpace($BasePython)) {
        return $BasePython
    }
    $candidates = @("python")
    if (-not [string]::IsNullOrWhiteSpace($env:CONDA_PREFIX)) {
        $candidates = @((Join-Path $env:CONDA_PREFIX "python.exe")) + $candidates
    }
    foreach ($c in $candidates) {
        if ($c -eq "python") {
            $cmd = Get-Command python -ErrorAction SilentlyContinue
            if ($null -ne $cmd) {
                return $cmd.Source
            }
            continue
        }
        if (Test-Path $c) {
            return $c
        }
    }
    throw "python executable not found for venv fallback"
}

function Invoke-PythonQuiet([string]$PythonExe, [string[]]$PyArgs) {
    $oldPreference = $ErrorActionPreference
    try {
        $ErrorActionPreference = "Continue"
        & $PythonExe @PyArgs *> $null
        return ($LASTEXITCODE -eq 0)
    } catch {
        return $false
    } finally {
        $ErrorActionPreference = $oldPreference
    }
}

function Ensure-Pip([string]$PythonExe, [string]$ProjectRoot) {
    if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @("-m", "pip", "--version")) {
        return
    }

    if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @("-m", "ensurepip", "--upgrade", "--default-pip")) {
        if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @("-m", "pip", "--version")) {
            return
        }
    }

    $getPip = Join-Path $tmpDir "get-pip.py"
    if (-not (Test-Path $getPip)) {
        Invoke-WebRequest -UseBasicParsing -Uri "https://bootstrap.pypa.io/get-pip.py" -OutFile $getPip
    }
    if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @($getPip)) {
        if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @("-m", "pip", "--version")) {
            return
        }
    }

    throw "pip bootstrap failed for $PythonExe"
}

function Invoke-PythonChecked([string]$PythonExe, [string[]]$PyArgs, [string]$FailMessage) {
    & $PythonExe @PyArgs
    if ($LASTEXITCODE -ne 0) {
        throw $FailMessage
    }
}

function Remove-BrokenVenvIfNeeded([string]$VenvDir, [string]$PythonExe) {
    if (-not (Test-Path $PythonExe)) {
        return
    }
    if (Invoke-PythonQuiet -PythonExe $PythonExe -PyArgs @("-m", "pip", "--version")) {
        return
    }

    try {
        Remove-Item -Recurse -Force $VenvDir
    } catch {
        Write-Warning ("Failed to remove broken venv at $VenvDir : " + $_.Exception.Message)
    }
}

$envPython = ""
$envType = ""

if (-not [string]::IsNullOrWhiteSpace($condaExe)) {
    try {
        $candidate = Join-Path $EnvDir "python.exe"
        if (-not (Test-Path $candidate)) {
            $env:CONDA_NO_PLUGINS = "true"
            $env:CONDA_SOLVER = "classic"
            & $condaExe --no-plugins create -y --solver=classic -p $EnvDir "python=$PythonVersion" pip
        }
        if (Test-Path $candidate) {
            $envPython = $candidate
            $envType = "conda-prefix"
        }
    } catch {
        Write-Warning ("Conda environment create failed, fallback to venv. reason: " + $_.Exception.Message)
    }
}

if ([string]::IsNullOrWhiteSpace($envPython)) {
    $basePython = Resolve-BasePython -ProjectRoot $ProjectRoot -BasePython $BasePython
    $venvPython = Join-Path $VenvDir "Scripts\python.exe"
    Remove-BrokenVenvIfNeeded -VenvDir $VenvDir -PythonExe $venvPython
    if (-not (Test-Path $venvPython)) {
        & $basePython -m venv $VenvDir
    }
    if (-not (Test-Path $venvPython)) {
        throw "python not found after venv create: $venvPython"
    }
    $envPython = $venvPython
    $envType = "venv"
}

Ensure-Pip -PythonExe $envPython -ProjectRoot $ProjectRoot

Invoke-PythonChecked -PythonExe $envPython -PyArgs @("-m", "pip", "install", "--upgrade", "setuptools", "wheel") -FailMessage "bootstrap package install failed"

if ($CpuTorch) {
    Invoke-PythonChecked -PythonExe $envPython -PyArgs @("-m", "pip", "install", "torch", "torchvision", "--index-url", "https://download.pytorch.org/whl/cpu") -FailMessage "cpu torch install failed"
}

$reqFile = Join-Path $ProjectRoot "subprojects\easyocr_genshin\requirements.txt"
Invoke-PythonChecked -PythonExe $envPython -PyArgs @("-m", "pip", "install", "-r", $reqFile) -FailMessage "requirements install failed"

Write-Host "EasyOCR environment ready:"
Write-Host "  Type   = $envType"
Write-Host "  Python = $envPython"
if ($envType -eq "conda-prefix") {
    Write-Host "  EnvDir = $EnvDir"
} else {
    Write-Host "  EnvDir = $VenvDir"
}
