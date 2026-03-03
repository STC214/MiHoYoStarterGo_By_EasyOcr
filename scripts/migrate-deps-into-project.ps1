param(
    [string]$ProjectRoot = (Join-Path $PSScriptRoot ".."),
    [string]$GoSource = "",
    [string]$W64DevKitSource = "",
    [string]$TesseractSource = "",
    [string]$OpenCVSource = "",
    [string[]]$ScanRoots = @(
        "C:\Program Files",
        "C:\Program Files (x86)",
        "C:\tools",
        "D:\tools",
        "D:\Program Files",
        "E:\ProgramData",
        "F:\Programer"
    ),
    [switch]$SkipGoCache
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
$LocalRoot = Join-Path $ProjectRoot ".local"
$LocalTools = Join-Path $LocalRoot "tools"

New-Item -ItemType Directory -Path $LocalTools -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $LocalRoot "go\work\pkg\mod") -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $LocalRoot "go\cache") -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $LocalRoot "go\env") -Force | Out-Null

function Copy-Dir([string]$Source, [string]$Target, [string]$Name) {
    if ([string]::IsNullOrWhiteSpace($Source)) {
        return $false
    }
    if (-not (Test-Path $Source)) {
        Write-Warning "$Name source not found: $Source"
        return $false
    }

    New-Item -ItemType Directory -Path $Target -Force | Out-Null
    & robocopy $Source $Target /E /R:1 /W:1 /NFL /NDL /NJH /NJS /NP | Out-Null
    $code = $LASTEXITCODE
    if ($code -ge 8) {
        throw "copy $Name failed (robocopy exit code $code)"
    }

    Write-Host "[OK] $Name -> $Target"
    return $true
}

function Resolve-CommandRoot([string]$CommandName, [int]$UpLevel) {
    $cmd = Get-Command $CommandName -ErrorAction SilentlyContinue
    if ($null -eq $cmd) {
        return ""
    }

    $path = $cmd.Source
    if ([string]::IsNullOrWhiteSpace($path)) {
        return ""
    }

    $current = Split-Path -Parent $path
    for ($i = 0; $i -lt $UpLevel; $i++) {
        $current = Split-Path -Parent $current
    }
    return $current
}

function Find-FirstFileInRoots([string[]]$Roots, [string[]]$Patterns) {
    foreach ($root in $Roots) {
        if (-not (Test-Path $root)) {
            continue
        }
        foreach ($pattern in $Patterns) {
            $hit = Get-ChildItem -Path $root -Recurse -Filter $pattern -File -ErrorAction SilentlyContinue | Select-Object -First 1
            if ($null -ne $hit) {
                return $hit.FullName
            }
        }
    }
    return ""
}

if ([string]::IsNullOrWhiteSpace($GoSource)) {
    $GoSource = Resolve-CommandRoot -CommandName "go" -UpLevel 1
}

if ([string]::IsNullOrWhiteSpace($W64DevKitSource)) {
    $gccPath = (Get-Command gcc -ErrorAction SilentlyContinue)
    if ($null -ne $gccPath) {
        $W64DevKitSource = Split-Path -Parent (Split-Path -Parent $gccPath.Source)
    }
}

if ([string]::IsNullOrWhiteSpace($TesseractSource)) {
    $tsPath = Get-Command tesseract -ErrorAction SilentlyContinue
    if ($null -ne $tsPath) {
        $TesseractSource = Split-Path -Parent $tsPath.Source
    } else {
        $foundTesseract = Find-FirstFileInRoots -Roots $ScanRoots -Patterns @("tesseract.exe")
        if (-not [string]::IsNullOrWhiteSpace($foundTesseract)) {
            $TesseractSource = Split-Path -Parent $foundTesseract
        }
    }
}

if ([string]::IsNullOrWhiteSpace($OpenCVSource)) {
    $pc = Get-Command pkg-config -ErrorAction SilentlyContinue
    if ($null -ne $pc) {
        $opencvLibDir = ""
        try {
            $opencvLibDir = (& pkg-config --variable=libdir opencv4 2>$null)
        } catch {
            $opencvLibDir = ""
        }
        if (-not [string]::IsNullOrWhiteSpace($opencvLibDir)) {
            $libDir = $opencvLibDir.Trim()
            if (Test-Path $libDir) {
                $OpenCVSource = Split-Path -Parent (Split-Path -Parent $libDir)
            }
        }
    }
    if ([string]::IsNullOrWhiteSpace($OpenCVSource)) {
        $opencvPC = Find-FirstFileInRoots -Roots $ScanRoots -Patterns @("opencv4.pc")
        if (-not [string]::IsNullOrWhiteSpace($opencvPC)) {
            $OpenCVSource = Split-Path -Parent (Split-Path -Parent (Split-Path -Parent $opencvPC))
        }
    }
}

Copy-Dir -Source $GoSource -Target (Join-Path $LocalTools "go") -Name "Go" | Out-Null
Copy-Dir -Source $W64DevKitSource -Target (Join-Path $LocalTools "w64devkit") -Name "w64devkit" | Out-Null

if (-not [string]::IsNullOrWhiteSpace($TesseractSource)) {
    Copy-Dir -Source $TesseractSource -Target (Join-Path $LocalTools "tesseract") -Name "Tesseract" | Out-Null
} else {
    Write-Warning "Tesseract not detected. Use -TesseractSource to provide local path."
}

if (-not [string]::IsNullOrWhiteSpace($OpenCVSource)) {
    Copy-Dir -Source $OpenCVSource -Target (Join-Path $LocalTools "opencv") -Name "OpenCV" | Out-Null
} else {
    Write-Warning "OpenCV not detected. Use -OpenCVSource to provide local path."
}

$goCache = (& go env GOCACHE).Trim()
if (-not $SkipGoCache -and -not [string]::IsNullOrWhiteSpace($goCache) -and $goCache.StartsWith("C:\", [System.StringComparison]::OrdinalIgnoreCase)) {
    Copy-Dir -Source $goCache -Target (Join-Path $LocalRoot "go\cache") -Name "Go build cache (C:)" | Out-Null
}

$goModCache = (& go env GOMODCACHE).Trim()
if (-not [string]::IsNullOrWhiteSpace($goModCache) -and -not $goModCache.StartsWith((Join-Path $LocalRoot "go"), [System.StringComparison]::OrdinalIgnoreCase) -and (Test-Path $goModCache)) {
    Copy-Dir -Source $goModCache -Target (Join-Path $LocalRoot "go\work\pkg\mod") -Name "Go module cache" | Out-Null
}

$goEnvFile = (& go env GOENV).Trim()
if (-not [string]::IsNullOrWhiteSpace($goEnvFile) -and $goEnvFile.StartsWith("C:\", [System.StringComparison]::OrdinalIgnoreCase) -and (Test-Path $goEnvFile)) {
    Copy-Item -Path $goEnvFile -Destination (Join-Path $LocalRoot "go\env\env") -Force
    Write-Host "[OK] GOENV file -> $(Join-Path $LocalRoot "go\env\env")"
}

Write-Host ""
Write-Host "Migration finished."
Write-Host "Next:"
Write-Host "  1) . .\scripts\activate-local-env.ps1"
Write-Host "  2) cd subprojects\genshin_ocr"
Write-Host "  3) go mod tidy"
Write-Host "  4) go run . -frames 2 -frame-gap 120ms -lang chi_sim+eng"
