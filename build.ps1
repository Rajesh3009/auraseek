# AuraSeek Engine Build Script for Windows (PowerShell)
$ErrorActionPreference = "Stop"

Write-Host "==================================================" -ForegroundColor Cyan
Write-Host "🔨 Building AuraSeek Engine Single Binary" -ForegroundColor Cyan
Write-Host "==================================================" -ForegroundColor Cyan

# 1. Build Astro MPA Frontend using pnpm
Write-Host "`n📦 [1/2] Compiling Astro MPA with pnpm..." -ForegroundColor Yellow
Push-Location ui
try {
    pnpm run build
} finally {
    Pop-Location
}

# 2. Build Go Server with embedded UI and dynamic version metadata
Write-Host "`n🚀 [2/2] Compiling Go server binary with embedded UI..." -ForegroundColor Yellow
if (-not (Test-Path "bin")) {
    New-Item -ItemType Directory -Path "bin" | Out-Null
}

$GitVersion = git describe --tags --always --dirty 2>$null
if (-not $GitVersion) { $GitVersion = "v1.0.0-dev" }

$GitCommit = git rev-parse --short HEAD 2>$null
if (-not $GitCommit) { $GitCommit = "none" }

$BuildDate = (Get-Date).ToString("yyyy-MM-dd")

$LdFlags = "-s -w -X auraseek/internal/cli.Version=$GitVersion -X auraseek/internal/cli.Commit=$GitCommit -X auraseek/internal/cli.BuildDate=$BuildDate"

go build -ldflags="$LdFlags" -o bin/auraseek.exe ./cmd/server

Write-Host "`n✅ Build Successful!" -ForegroundColor Green
Write-Host "Standalone binary created at: bin/auraseek.exe" -ForegroundColor Green
Write-Host "Run it with: .\bin\auraseek.exe" -ForegroundColor Cyan
