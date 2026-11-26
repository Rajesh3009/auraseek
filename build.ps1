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

# 2. Build Go Server with embedded UI
Write-Host "`n🚀 [2/2] Compiling Go server binary with embedded UI..." -ForegroundColor Yellow
if (-not (Test-Path "bin")) {
    New-Item -ItemType Directory -Path "bin" | Out-Null
}

go build -ldflags="-s -w" -o bin/auraseek.exe ./cmd/server

Write-Host "`n✅ Build Successful!" -ForegroundColor Green
Write-Host "Standalone binary created at: bin/auraseek.exe" -ForegroundColor Green
Write-Host "Run it with: .\bin\auraseek.exe" -ForegroundColor Cyan
