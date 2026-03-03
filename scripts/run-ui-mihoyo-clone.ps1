param(
    [ValidateSet('dev', 'build', 'preview')]
    [string]$Mode = 'dev',
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ExtraArgs,
    [string]$ProjectRoot = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($ProjectRoot)) {
    $scriptRoot = $PSScriptRoot
    if ([string]::IsNullOrWhiteSpace($scriptRoot)) {
        $scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
    }
    $ProjectRoot = Join-Path $scriptRoot ".."
}
$ProjectRoot = (Resolve-Path $ProjectRoot).Path

. (Join-Path $PSScriptRoot "activate-local-env.ps1") -ProjectRoot $ProjectRoot

$subprojectDir = Join-Path $ProjectRoot "subprojects\ui_mihoyo_clone"
if (-not (Test-Path $subprojectDir)) {
    throw "subproject not found: $subprojectDir"
}
if ($null -eq (Get-Command node -ErrorAction SilentlyContinue)) {
    throw "system node not found in PATH"
}

$npmCache = $env:NPM_CONFIG_CACHE
$npmPrefix = $env:NPM_CONFIG_PREFIX
$npmTmp = if (-not [string]::IsNullOrWhiteSpace($env:npm_config_tmp)) { $env:npm_config_tmp } else { $env:TEMP }
New-Item -ItemType Directory -Force -Path $npmCache, $npmPrefix, $npmTmp | Out-Null

$env:npm_config_cache = $npmCache
$env:npm_config_prefix = $npmPrefix
$env:npm_config_tmp = $npmTmp
$env:TEMP = $npmTmp
$env:TMP = $npmTmp
$env:npm_config_prefer_offline = "false"
$env:npm_config_offline = "false"
$env:npm_config_prefer_online = "true"

foreach ($k in @(
    "NPM_CONFIG_OFFLINE",
    "npm_config_offline",
    "NPM_CONFIG_PREFER_OFFLINE",
    "npm_config_prefer_offline",
    "NPM_CONFIG_CACHE_MODE",
    "npm_config_cache_mode",
    "NPM_CONFIG_PROXY",
    "npm_config_proxy",
    "NPM_CONFIG_HTTPS_PROXY",
    "npm_config_https_proxy",
    "HTTP_PROXY",
    "HTTPS_PROXY",
    "ALL_PROXY",
    "http_proxy",
    "https_proxy",
    "all_proxy"
)) {
    Remove-Item "Env:$k" -ErrorAction SilentlyContinue
}

Push-Location $subprojectDir
try {
    if ($Mode -eq 'dev') {
        & npm run dev -- --host 127.0.0.1 --port 5174 @ExtraArgs
    } elseif ($Mode -eq 'build') {
        & npm run build -- @ExtraArgs
    } else {
        & npm run preview -- --host 127.0.0.1 --port 4174 @ExtraArgs
    }

    if ($LASTEXITCODE -ne 0) {
        throw "npm run $Mode failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}
