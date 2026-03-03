param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot "..")
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Test-CDrive([string]$PathValue) {
    if ([string]::IsNullOrWhiteSpace($PathValue)) { return $false }
    $p = $PathValue.Replace('/', '\\')
    return ($p.Length -ge 2 -and $p[1] -eq ':' -and [string]::Equals($p.Substring(0,1), 'C', [System.StringComparison]::OrdinalIgnoreCase))
}

function Ensure-NonCDirectory([string]$PathValue, [string]$Name) {
    if ([string]::IsNullOrWhiteSpace($PathValue)) {
        throw "$Name is empty"
    }
    if (Test-CDrive $PathValue) {
        throw "$Name points to C drive (blocked): $PathValue"
    }
    New-Item -ItemType Directory -Path $PathValue -Force | Out-Null
}

function First-NonEmptyEnv([string[]]$Names) {
    foreach ($n in $Names) {
        $v = [Environment]::GetEnvironmentVariable($n, "Process")
        if ([string]::IsNullOrWhiteSpace($v)) {
            $v = [Environment]::GetEnvironmentVariable($n, "User")
        }
        if ([string]::IsNullOrWhiteSpace($v)) {
            $v = [Environment]::GetEnvironmentVariable($n, "Machine")
        }
        if (-not [string]::IsNullOrWhiteSpace($v)) {
            return $v
        }
    }
    return ""
}

$ProjectRoot = (Resolve-Path $ProjectRoot).Path

$env:GOTELEMETRY = "off"

$goPath = [string]$env:GOPATH
if ([string]::IsNullOrWhiteSpace($goPath)) {
    try {
        $goPath = (& go env GOPATH 2>$null).Trim()
    } catch {
        $goPath = ""
    }
}
if ([string]::IsNullOrWhiteSpace($goPath)) {
    throw "GOPATH not found. Please set system GOPATH to a non-C path first."
}
if (Test-CDrive $goPath) {
    throw "GOPATH points to C drive (blocked): $goPath"
}

$goModCache = if (-not [string]::IsNullOrWhiteSpace($env:GOMODCACHE)) { $env:GOMODCACHE } else { Join-Path $goPath "pkg\mod" }
$goCache = if (-not [string]::IsNullOrWhiteSpace($env:GOCACHE)) { $env:GOCACHE } else { Join-Path $goPath "cache" }
$goTmp = if (-not [string]::IsNullOrWhiteSpace($env:GOTMPDIR)) { $env:GOTMPDIR } else { Join-Path $goPath "tmp" }
$goEnv = if (-not [string]::IsNullOrWhiteSpace($env:GOENV)) { $env:GOENV } else { Join-Path $goPath "config\env" }
$goTelemetryDir = if (-not [string]::IsNullOrWhiteSpace($env:GOTELEMETRYDIR)) { $env:GOTELEMETRYDIR } else { Join-Path $goPath "telemetry" }

Ensure-NonCDirectory $goPath "GOPATH"
Ensure-NonCDirectory $goModCache "GOMODCACHE"
Ensure-NonCDirectory $goCache "GOCACHE"
Ensure-NonCDirectory $goTmp "GOTMPDIR"
Ensure-NonCDirectory (Split-Path $goEnv -Parent) "GOENV parent"
Ensure-NonCDirectory $goTelemetryDir "GOTELEMETRYDIR"

$env:GOPATH = $goPath
$env:GOMODCACHE = $goModCache
$env:GOCACHE = $goCache
$env:GOTMPDIR = $goTmp
$env:GOENV = $goEnv
$env:GOTELEMETRYDIR = $goTelemetryDir
if ([string]::IsNullOrWhiteSpace($env:GOPROXY)) {
    $env:GOPROXY = "https://proxy.golang.org,direct"
}

$pythonRoot = First-NonEmptyEnv @("CONDA_PREFIX", "PYTHONHOME")
if ([string]::IsNullOrWhiteSpace($pythonRoot)) {
    $pythonRoot = Join-Path $goPath "python"
}
Ensure-NonCDirectory $pythonRoot "Python root"

$pipCache = if (-not [string]::IsNullOrWhiteSpace($env:PIP_CACHE_DIR)) { $env:PIP_CACHE_DIR } else { Join-Path $pythonRoot "pip_cache" }
$pythonUserBase = if (-not [string]::IsNullOrWhiteSpace($env:PYTHONUSERBASE)) { $env:PYTHONUSERBASE } else { Join-Path $pythonRoot "python_userbase" }
$pythonTmp = Join-Path $pythonRoot "tmp"

Ensure-NonCDirectory $pipCache "PIP_CACHE_DIR"
Ensure-NonCDirectory $pythonUserBase "PYTHONUSERBASE"
Ensure-NonCDirectory $pythonTmp "Python tmp"

$env:PIP_CACHE_DIR = $pipCache
$env:PYTHONUSERBASE = $pythonUserBase

$npmPrefix = First-NonEmptyEnv @("NPM_CONFIG_PREFIX", "npm_config_prefix")
if ([string]::IsNullOrWhiteSpace($npmPrefix)) {
    $npmPrefix = Join-Path $goPath "node_global"
}
Ensure-NonCDirectory $npmPrefix "NPM_CONFIG_PREFIX"

$npmCache = First-NonEmptyEnv @("NPM_CONFIG_CACHE", "npm_config_cache")
if ([string]::IsNullOrWhiteSpace($npmCache)) {
    $npmCache = Join-Path (Split-Path $npmPrefix -Parent) "npm_cache"
}
$npmTmp = First-NonEmptyEnv @("npm_config_tmp", "NPM_CONFIG_TMP")
if ([string]::IsNullOrWhiteSpace($npmTmp)) {
    $npmTmp = Join-Path (Split-Path $npmPrefix -Parent) "tmp"
}

Ensure-NonCDirectory $npmCache "NPM_CONFIG_CACHE"
Ensure-NonCDirectory $npmTmp "npm tmp"

$env:NPM_CONFIG_PREFIX = $npmPrefix
$env:npm_config_prefix = $npmPrefix
$env:NPM_CONFIG_CACHE = $npmCache
$env:npm_config_cache = $npmCache
$env:npm_config_tmp = $npmTmp

$tempTarget = if (-not (Test-CDrive $env:TEMP) -and -not [string]::IsNullOrWhiteSpace($env:TEMP)) { $env:TEMP } else { $pythonTmp }
Ensure-NonCDirectory $tempTarget "TEMP"
$env:TEMP = $tempTarget
$env:TMP = $tempTarget
$env:TMPDIR = $tempTarget

Write-Host "System env is active (non-C write mode):"
Write-Host "  ProjectRoot      = $ProjectRoot"
Write-Host "  GOPATH           = $env:GOPATH"
Write-Host "  GOMODCACHE       = $env:GOMODCACHE"
Write-Host "  GOCACHE          = $env:GOCACHE"
Write-Host "  GOENV            = $env:GOENV"
Write-Host "  GOTMPDIR         = $env:GOTMPDIR"
Write-Host "  GOTELEMETRY      = $env:GOTELEMETRY"
Write-Host "  GOTELEMETRYDIR   = $env:GOTELEMETRYDIR"
Write-Host "  PIP_CACHE_DIR    = $env:PIP_CACHE_DIR"
Write-Host "  PYTHONUSERBASE   = $env:PYTHONUSERBASE"
Write-Host "  NPM_CONFIG_PREFIX= $env:NPM_CONFIG_PREFIX"
Write-Host "  NPM_CONFIG_CACHE = $env:NPM_CONFIG_CACHE"
Write-Host "  TEMP/TMP         = $env:TEMP"
