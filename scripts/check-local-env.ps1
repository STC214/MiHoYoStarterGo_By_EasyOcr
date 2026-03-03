param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot ".."),
    [switch]$Strict
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
. (Join-Path $ProjectRoot "scripts\activate-local-env.ps1") -ProjectRoot $ProjectRoot

function Is-NonCExisting([string]$PathValue) {
    if ([string]::IsNullOrWhiteSpace($PathValue)) { return $false }
    if ($PathValue.Replace('/', '\\').StartsWith('C:\\', [System.StringComparison]::OrdinalIgnoreCase)) { return $false }
    return (Test-Path $PathValue)
}

$results = @()

function Add-Check([string]$Name, [bool]$Ok, [string]$Detail) {
    $script:results += [PSCustomObject]@{
        Name = $Name
        Status = if ($Ok) { 'OK' } else { 'MISSING_OR_BLOCKED' }
        Detail = $Detail
    }
}

Add-Check 'Env:GOPATH' (Is-NonCExisting $env:GOPATH) $env:GOPATH
Add-Check 'Env:GOMODCACHE' (Is-NonCExisting $env:GOMODCACHE) $env:GOMODCACHE
Add-Check 'Env:GOCACHE' (Is-NonCExisting $env:GOCACHE) $env:GOCACHE
Add-Check 'Env:GOENV parent' (Is-NonCExisting (Split-Path $env:GOENV -Parent)) (Split-Path $env:GOENV -Parent)
Add-Check 'Env:GOTMPDIR' (Is-NonCExisting $env:GOTMPDIR) $env:GOTMPDIR
Add-Check 'Env:NPM_CONFIG_PREFIX' (Is-NonCExisting $env:NPM_CONFIG_PREFIX) $env:NPM_CONFIG_PREFIX
Add-Check 'Env:NPM_CONFIG_CACHE' (Is-NonCExisting $env:NPM_CONFIG_CACHE) $env:NPM_CONFIG_CACHE
Add-Check 'Env:PIP_CACHE_DIR' (Is-NonCExisting $env:PIP_CACHE_DIR) $env:PIP_CACHE_DIR
Add-Check 'Env:PYTHONUSERBASE' (Is-NonCExisting $env:PYTHONUSERBASE) $env:PYTHONUSERBASE
Add-Check 'Env:TEMP' (Is-NonCExisting $env:TEMP) $env:TEMP

$goCmd = Get-Command go -ErrorAction SilentlyContinue
$pyCmd = Get-Command python -ErrorAction SilentlyContinue
$nodeCmd = Get-Command node -ErrorAction SilentlyContinue

Add-Check 'go command' ($null -ne $goCmd) ($(if ($null -ne $goCmd) { $goCmd.Source } else { 'not found' }))
Add-Check 'python command' ($null -ne $pyCmd) ($(if ($null -ne $pyCmd) { $pyCmd.Source } else { 'not found' }))
Add-Check 'node command' ($null -ne $nodeCmd) ($(if ($null -ne $nodeCmd) { $nodeCmd.Source } else { 'not found' }))

Write-Host ""
$results | Format-Table -AutoSize | Out-Host

$missing = @($results | Where-Object { $_.Status -ne 'OK' })
Write-Host ""
if ($missing.Count -eq 0) {
    Write-Host "Environment is ready and all writable paths are non-C."
    exit 0
}

Write-Warning ("Missing or blocked items: " + ($missing.Name -join ', '))
if ($Strict) {
    exit 1
}
