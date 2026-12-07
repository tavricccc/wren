# Builds wingo and its installer into dist: the Syrtis usage core DLL and the
# sensor service first (as resources of the app under resources\windows), then
# the app and NSIS installer with mygo. Pass -Install to also install over the
# installed version and start it. Other arguments go to mygo build.
param(
    [switch]$Install,
    [Parameter(ValueFromRemainingArguments)]$Rest
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# 1. Syrtis usage core DLL (third_party\syrtis\crates\tb_core_ffi)
$syrtisDir = Join-Path $PSScriptRoot 'third_party\syrtis'
if (-not (Test-Path (Join-Path $syrtisDir 'Cargo.toml'))) {
    throw "missing submodule third_party\syrtis (run: git submodule update --init --recursive)"
}
$prevTarget = $env:CARGO_TARGET_DIR
if (Test-Path 'R:\') {
    $cargoTarget = 'R:\cargo-target-wingo'
} elseif ($prevTarget) {
    $cargoTarget = $prevTarget
} else {
    $cargoTarget = Join-Path $syrtisDir 'target'
}
$env:CARGO_TARGET_DIR = $cargoTarget
try {
    Push-Location $syrtisDir
    cargo build --release --locked -p tb_core_ffi
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
} finally {
    Pop-Location
    if ($null -eq $prevTarget) { Remove-Item Env:CARGO_TARGET_DIR -ErrorAction SilentlyContinue }
    else { $env:CARGO_TARGET_DIR = $prevTarget }
}
$ffiDll = Join-Path $cargoTarget 'release\tb_core_ffi.dll'
if (-not (Test-Path $ffiDll)) { throw "tb_core_ffi.dll not produced at $ffiDll" }
New-Item -ItemType Directory -Force -Path 'resources\windows\bin' | Out-Null
Copy-Item -Force $ffiDll 'resources\windows\tb_core_ffi.dll'

# Stage third-party notices for packaging (without bundling the syrtis source tree)
$noticesDst = 'resources\windows\third_party'
if (Test-Path $noticesDst) { Remove-Item -Recurse -Force $noticesDst }
New-Item -ItemType Directory -Force -Path (Join-Path $noticesDst 'everything'), (Join-Path $noticesDst 'pawnio') | Out-Null
Copy-Item -Force 'third_party\everything\LICENSE.txt' (Join-Path $noticesDst 'everything\LICENSE.txt')
Copy-Item -Force 'third_party\pawnio\*' (Join-Path $noticesDst 'pawnio\')
Copy-Item -Force 'third_party\Unicode-LICENSE.txt' $noticesDst
Copy-Item -Force 'third_party\syrtis-LICENSE.txt' $noticesDst
Copy-Item -Force 'third_party\tokscale-core-LICENSE.txt' $noticesDst

# 2. Sensor service
go build -trimpath -ldflags '-s -w' -o resources\windows\bin\wingo-svc.exe .\cmd\wingo-svc
if ($LASTEXITCODE) { exit $LASTEXITCODE }

# 3. Main app & installer
go tool mygo build @Rest
if ($LASTEXITCODE) { exit $LASTEXITCODE }

$setup = Get-ChildItem dist\windows-amd64\wingo-setup-*.exe | Sort-Object LastWriteTime | Select-Object -Last 1
if (-not $setup) { throw 'no installer in dist\windows-amd64' }
Write-Host "built installer: $($setup.FullName)"
if (-not $Install) { exit 0 }

# the installer cannot replace a running wingo
Get-Process wingo -ErrorAction SilentlyContinue | Stop-Process -Force
Get-Process wingo -ErrorAction SilentlyContinue | Wait-Process -Timeout 10
Write-Host "installing $($setup.Name)"
$p = Start-Process $setup.FullName -ArgumentList '/S' -Wait -PassThru
if ($p.ExitCode) { throw "installer exited with $($p.ExitCode)" }
$exe = Join-Path $env:LOCALAPPDATA 'Programs\wingo\wingo.exe'
if (-not (Test-Path $exe)) { throw "not installed at $exe" }
Start-Process $exe
