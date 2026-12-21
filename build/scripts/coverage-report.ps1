# Backend coverage summary and floor check for Windows.
# Reads COVERAGE_OUT, ROOT_DIR and COVERAGE_MIN from the environment (set by build/test/Taskfile.yml).
param()

$ErrorActionPreference = "Stop"

$CoverageOut = [Environment]::GetEnvironmentVariable('COVERAGE_OUT')
if (-not $CoverageOut) { $CoverageOut = "coverage.out" }

$RootDir = [Environment]::GetEnvironmentVariable('ROOT_DIR')
if (-not $RootDir) { $RootDir = (Get-Location).Path }

$Min = [Environment]::GetEnvironmentVariable('COVERAGE_MIN')
if (-not $Min) { $Min = "60" }

Set-Location $RootDir

if (-not (Test-Path $CoverageOut)) {
    Write-Host "ERROR: coverage profile '$CoverageOut' missing in '$RootDir'" -ForegroundColor Red
    Get-ChildItem -Name | Out-String | Write-Host
    exit 1
}

$line = (& go tool cover "-func=$CoverageOut" | Select-Object -Last 1)
if (-not $line) {
    Write-Host "ERROR: go tool cover produced no summary for '$CoverageOut'" -ForegroundColor Red
    exit 1
}
Write-Host ""
Write-Host "Coverage Summary:"
Write-Host $line
$total = [double](($line -split '\s+')[-1].TrimEnd('%'))
Write-Host "total statements: $total% (floor $Min%)"
if ($total -lt [double]$Min) {
    Write-Host "ERROR: backend coverage $total% is below the $Min% floor" -ForegroundColor Red
    exit 1
}
exit 0
