# Builds wingo and its installer into dist: the sensor service first,
# as a resource of the app (resources\windows\bin), then the app with mygo.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
go build -trimpath -ldflags '-s -w' -o resources\windows\bin\wingo-svc.exe .\cmd\wingo-svc
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go tool mygo build @args
exit $LASTEXITCODE
