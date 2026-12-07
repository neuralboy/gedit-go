[CmdletBinding()]
param(
    [switch]$SkipTests,
    [string]$Output = "gedit.exe",
    [string]$InstallDir = (Join-Path $env:USERPROFILE ".local\bin")
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$sw = [System.Diagnostics.Stopwatch]::StartNew()

Push-Location $PSScriptRoot
try {
    Write-Host "==> Running go vet ./..." -ForegroundColor Cyan
    & go vet ./...
    if ($LASTEXITCODE -ne 0) {
        throw "go vet failed with exit code $LASTEXITCODE"
    }

    if (-not $SkipTests) {
        Write-Host "==> Running go test ./..." -ForegroundColor Cyan
        & go test ./...
        if ($LASTEXITCODE -ne 0) {
            throw "go test failed with exit code $LASTEXITCODE"
        }
    }

    Write-Host "==> Building $Output (stripped release binary)..." -ForegroundColor Cyan
    & go build -trimpath -ldflags="-s -w" -o $Output .
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE"
    }

    $builtPath = (Resolve-Path $Output).Path
    $sizeMB = [Math]::Round((Get-Item $builtPath).Length / 1MB, 2)
    Write-Host ("==> Built {0} ({1} MB)" -f $builtPath, $sizeMB) -ForegroundColor Green

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $installPath = Join-Path $InstallDir "gedit.exe"
    Copy-Item -Force $builtPath $installPath
    Write-Host ("==> Installed to {0}" -f $installPath) -ForegroundColor Green

    $sw.Stop()
    Write-Host ("==> Done in {0:N2}s" -f $sw.Elapsed.TotalSeconds) -ForegroundColor Cyan
}
finally {
    Pop-Location
}
