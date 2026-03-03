param(
    [string]$ProjectRoot = "",
    [string]$Version = "v2.11.0"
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

$wailsBinDir = if (-not [string]::IsNullOrWhiteSpace($env:GOBIN)) { $env:GOBIN } else { Join-Path $env:GOPATH "bin" }
if ($wailsBinDir.Replace('/', '\\').StartsWith('C:\\', [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "GOBIN points to C drive (blocked): $wailsBinDir"
}
New-Item -ItemType Directory -Force -Path $wailsBinDir | Out-Null
$env:GOBIN = $wailsBinDir

foreach ($k in @(
    "HTTP_PROXY",
    "HTTPS_PROXY",
    "ALL_PROXY",
    "http_proxy",
    "https_proxy",
    "all_proxy",
    "NO_PROXY",
    "no_proxy"
)) {
    Remove-Item "Env:$k" -ErrorAction SilentlyContinue
}

$env:GOPROXY = "https://proxy.golang.org,direct"
$env:GOSUMDB = "sum.golang.org"

Write-Host "Installing Wails CLI to: $wailsBinDir"
go install "github.com/wailsapp/wails/v2/cmd/wails@$Version"
if ($LASTEXITCODE -ne 0) {
    throw "go install failed with exit code $LASTEXITCODE"
}

$wailsExe = Join-Path $wailsBinDir "wails.exe"
if (-not (Test-Path $wailsExe)) {
    throw "Install failed: $wailsExe not found"
}

Write-Host "Installed: $wailsExe"
Write-Host "Version:"
& $wailsExe version
