param(
    [Parameter(Mandatory=$true)]
    [string]$Version
)

$ErrorActionPreference = "Stop"

if ($Version -notmatch '^v\d+\.\d+\.\d+') {
    Write-Error "Version must follow semver format: vMAJOR.MINOR.PATCH (e.g. v1.0.0)"
    exit 1
}

Write-Host "==> Verifying git status..." -ForegroundColor Cyan
$status = git status --porcelain
if ($status) {
    Write-Error "Working directory is not clean. Commit or stash changes before releasing."
    exit 1
}

Write-Host "==> Running tests..." -ForegroundColor Cyan
go test ./...
if ($LASTEXITCODE -ne 0) {
    Write-Error "Tests failed. Release aborted."
    exit 1
}

Write-Host "==> Creating annotated tag $Version..." -ForegroundColor Cyan
git tag -a $Version -m "Release $Version"

Write-Host "`n Tag $Version created successfully!" -ForegroundColor Green
Write-Host "To trigger the release workflow, run:" -ForegroundColor Yellow
Write-Host "   git push origin $Version" -ForegroundColor White
