<#
.SYNOPSIS
  Runs 3 concurrent GoSearch instances with distinct UI design themes on separate ports.

.DESCRIPTION
  - Port 8081: Obsidian Precision (Linear / Raycast Dark Aesthetic)
  - Port 8082: Editorial Neo-Brutalist (Gazette / Gumroad Papercraft)
  - Port 8083: Aurora Glassmorphism (Lumina Bento Modern)

  Press Ctrl+C in this terminal to shut down all instances cleanly.
#>

$root = $PSScriptRoot
if (-not $root) { $root = Get-Location }

# Worktree server configurations
$servers = @(
    @{
        Name    = "Obsidian Precision"
        Theme   = "Linear / Raycast Dark Aesthetic"
        Port    = 8081
        Bin     = Join-Path $root "worktrees/obsidian-precision/bin/search-engine.exe"
        DataDir = Join-Path $root "data_obsidian"
        Color   = "Cyan"
    },
    @{
        Name    = "Editorial Neo-Brutalist"
        Theme   = "Gazette / Gumroad Papercraft"
        Port    = 8082
        Bin     = Join-Path $root "worktrees/editorial-brutalist/bin/search-engine.exe"
        DataDir = Join-Path $root "data_brutalist"
        Color   = "Yellow"
    },
    @{
        Name    = "Aurora Glassmorphism"
        Theme   = "Lumina Bento Modern"
        Port    = 8083
        Bin     = Join-Path $root "worktrees/aurora-glass/bin/search-engine.exe"
        DataDir = Join-Path $root "data_aurora"
        Color   = "Magenta"
    }
)

Write-Host ""
Write-Host "=====================================================================" -ForegroundColor Green
Write-Host "       GoSearch Multi-Theme Launcher (3 Design Worktrees)            " -ForegroundColor Green
Write-Host "=====================================================================" -ForegroundColor Green
Write-Host ""

# Validate binaries exist
foreach ($s in $servers) {
    if (-not (Test-Path $s.Bin)) {
        Write-Error "Binary not found: $($s.Bin). Please build the worktree first."
        exit 1
    }
}

# Pre-seed data directories from main ./data if they don't exist yet
$mainData = Join-Path $root "data"
if (Test-Path $mainData) {
    foreach ($s in $servers) {
        if (-not (Test-Path $s.DataDir)) {
            Write-Host "Seeding $($s.Name) data from ./data -> $($s.DataDir)..." -ForegroundColor DarkGray
            try {
                New-Item -ItemType Directory -Path $s.DataDir -Force | Out-Null
                Copy-Item -Path "$mainData\*" -Destination $s.DataDir -Recurse -Force -Exclude "*.pid" -ErrorAction SilentlyContinue
            } catch {}
        }
    }
}

$processes = @()

try {
    foreach ($s in $servers) {
        Write-Host "Starting [$($s.Name)]" -ForegroundColor $s.Color -NoNewline
        Write-Host " on port " -NoNewline
        Write-Host "$($s.Port)" -ForegroundColor White -NoNewline
        Write-Host " -> " -NoNewline
        Write-Host "http://localhost:$($s.Port)" -ForegroundColor Green

        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = $s.Bin
        $psi.Arguments = "-port $($s.Port) -data-dir `"$($s.DataDir)`""
        $psi.WorkingDirectory = $root
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true

        $proc = [System.Diagnostics.Process]::Start($psi)
        if ($proc) {
            $processes += @{ Process = $proc; Server = $s }
        }
    }

    Write-Host ""
    Write-Host "---------------------------------------------------------------------" -ForegroundColor DarkGray
    Write-Host "All 3 UI designs are live!" -ForegroundColor Green
    Write-Host ""
    foreach ($s in $servers) {
        Write-Host "  * $($s.Name) ($($s.Theme)):" -ForegroundColor $s.Color
        Write-Host "    Search UI:      http://localhost:$($s.Port)" -ForegroundColor White
        Write-Host "    Crawler Admin:  http://localhost:$($s.Port)/admin" -ForegroundColor DarkGray
        Write-Host "    Site Graph:     http://localhost:$($s.Port)/graph" -ForegroundColor DarkGray
        Write-Host "    Domains:        http://localhost:$($s.Port)/domains" -ForegroundColor DarkGray
        Write-Host ""
    }
    Write-Host "Press Ctrl+C to stop all servers." -ForegroundColor Yellow
    Write-Host "---------------------------------------------------------------------" -ForegroundColor DarkGray

    # Keep script alive and monitor processes
    while ($true) {
        Start-Sleep -Seconds 1
        foreach ($p in $processes) {
            if ($p.Process.HasExited) {
                Write-Host "Server $($p.Server.Name) exited unexpectedly with code $($p.Process.ExitCode)" -ForegroundColor Red
            }
        }
    }
}
finally {
    Write-Host "`nStopping all GoSearch server instances..." -ForegroundColor Yellow
    foreach ($p in $processes) {
        if ($p.Process -and -not $p.Process.HasExited) {
            Write-Host "Stopping $($p.Server.Name) (PID $($p.Process.Id))..." -ForegroundColor DarkGray
            try {
                $p.Process.Kill()
                $p.Process.WaitForExit(2000)
            } catch {}
        }
    }
    Write-Host "All instances stopped cleanly." -ForegroundColor Green
}
