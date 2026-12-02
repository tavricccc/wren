# Builds wingo and its installer into dist: the sensor service first,
# as a resource of the app (resources\windows\bin), then the app with mygo.
# Then installs it over the installed version and starts it, unless
# -NoInstall. Other arguments go to mygo build.
param(
    [switch]$NoInstall,
    [Parameter(ValueFromRemainingArguments)]$Rest
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
go build -trimpath -ldflags '-s -w' -o resources\windows\bin\wingo-svc.exe .\cmd\wingo-svc
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go tool mygo build @Rest
if ($LASTEXITCODE) { exit $LASTEXITCODE }
if ($NoInstall) { exit 0 }

$setup = Get-ChildItem dist\windows-amd64\wingo-setup-*.exe | Sort-Object LastWriteTime | Select-Object -Last 1
if (-not $setup) { throw 'no installer in dist\windows-amd64' }
# the installer cannot replace a running wingo
Get-Process wingo -ErrorAction SilentlyContinue | Stop-Process -Force
Get-Process wingo -ErrorAction SilentlyContinue | Wait-Process -Timeout 10
Write-Host "installing $($setup.Name)"
$p = Start-Process $setup.FullName -ArgumentList '/S' -Wait -PassThru
if ($p.ExitCode) { throw "installer exited with $($p.ExitCode)" }
$exe = Join-Path $env:LOCALAPPDATA 'Programs\wingo\wingo.exe'
if (-not (Test-Path $exe)) { throw "not installed at $exe" }
Start-Process $exe
