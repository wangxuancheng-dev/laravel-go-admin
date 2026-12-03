# Blocks unscoped cache/storage/rate usage in business packages.
# Usage: pwsh ./scripts/check-tenancy-scope.ps1
$ErrorActionPreference = "Stop"
$env:GOTOOLCHAIN = if ($env:GOTOOLCHAIN) { $env:GOTOOLCHAIN } else { "go1.27.0" }
Set-Location (Split-Path $PSScriptRoot -Parent)
go test ./tests/lint -count=1
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
