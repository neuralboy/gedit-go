[CmdletBinding()]
param(
    [switch]$SkipTests,
    [switch]$Install,
    [string]$Output = "gedit.exe"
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

    $installDir = Join-Path $env:USERPROFILE ".local\bin"
    $installPath = Join-Path $installDir "gedit.exe"
    if ($Install -or (Test-Path $installPath)) {
        New-Item -ItemType Directory -Force -Path $installDir | Out-Null
        Copy-Item -Force $builtPath $installPath
        Write-Host ("==> Installed to {0}" -f $installPath) -ForegroundColor Green
    }

    $sw.Stop()
    Write-Host ("==> Done in {0:N2}s" -f $sw.Elapsed.TotalSeconds) -ForegroundColor Cyan
}
finally {
    Pop-Location
}
