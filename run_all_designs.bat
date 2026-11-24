@echo off
setlocal
echo =====================================================================
echo        GoSearch Multi-Theme Launcher (3 Design Worktrees)
echo =====================================================================
echo.
echo Starting:
echo   - Port 8081: Obsidian Precision (Linear / Raycast Dark)
echo   - Port 8082: Editorial Neo-Brutalist (Gazette / Gumroad Papercraft)
echo   - Port 8083: Aurora Glassmorphism (Lumina Bento Modern)
echo.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0run_all_designs.ps1"
pause
