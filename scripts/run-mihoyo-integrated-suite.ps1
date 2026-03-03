param(
    [ValidateSet('dev', 'run', 'build')]
    [string]$Mode = 'run',
    [string]$ProjectRoot = "",
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$ExtraArgs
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

$subprojectDir = Join-Path $ProjectRoot "subprojects\mihoyo_integrated_suite"
if (-not (Test-Path $subprojectDir)) {
    throw "subproject not found: $subprojectDir"
}

$wailsCmd = Get-Command wails -ErrorAction SilentlyContinue

Push-Location $subprojectDir
try {
    if ($Mode -eq 'dev') {
        if ($null -eq $wailsCmd) {
            throw "wails command not found in PATH. Install it first (scripts\\install-wails-local.ps1)."
        }
        & $wailsCmd.Source dev @ExtraArgs
    } elseif ($Mode -eq 'build') {
        if ($null -ne $wailsCmd) {
            & $wailsCmd.Source build @ExtraArgs
        } else {
            Write-Host "wails not found, fallback to go build ./..."
            go build ./...
        }
    } else {
        go run . @ExtraArgs
    }

    if ($LASTEXITCODE -ne 0) {
        throw "run failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}
