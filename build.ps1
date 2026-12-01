#requires -Version 5.1
param([switch]$Run, [switch]$BuildDeepFilter, [string]$GoExe = 'go', [string]$CargoExe = 'cargo')
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    if ($BuildDeepFilter) { & (Join-Path $PSScriptRoot 'scripts/build-deepfilter.ps1') -CargoExe $CargoExe }
    if (-not (Test-Path -LiteralPath native/bin/SenjaNoise.dll)) { throw 'Build the neural audio module first; see docs/BUILD.md' }
    Copy-Item -LiteralPath native/bin/SenjaNoise.dll -Destination SenjaNoise.dll -Force
    Copy-Item -LiteralPath native/rnnoise/RNNoise-LICENSE.txt -Destination RNNoise-LICENSE.txt -Force
    $aiDll = Join-Path $PSScriptRoot 'native/bin/SenjaDeepFilter.dll'
    $aiModel = Join-Path $PSScriptRoot 'native/bin/DeepFilterNet3_onnx.tar.gz'
    if ((Test-Path -LiteralPath $aiDll) -xor (Test-Path -LiteralPath $aiModel)) { throw 'DeepFilterNet3 DLL/model pair is incomplete' }
    if (Test-Path -LiteralPath $aiDll) {
        Copy-Item -LiteralPath $aiDll -Destination SenjaDeepFilter.dll -Force
        Copy-Item -LiteralPath $aiModel -Destination DeepFilterNet3_onnx.tar.gz -Force
        Copy-Item -LiteralPath native/bin/DeepFilterNet-LICENSE-MIT.txt -Destination DeepFilterNet-LICENSE-MIT.txt -Force
        Copy-Item -LiteralPath native/bin/DeepFilterNet-LICENSE-APACHE.txt -Destination DeepFilterNet-LICENSE-APACHE.txt -Force
    }
    $localVersion = (& git describe --tags --abbrev=0 2>$null) -replace '^v', ''
    if ($localVersion -notmatch '^\d+\.\d+\.\d+$') { $localVersion = '0.0.0' }
    & $GoExe build -trimpath -ldflags="-s -w -H=windowsgui -X main.developmentBuild=true -X main.buildVersion=$localVersion" -o Senja.exe ./cmd/samar
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed' }
    & $CargoExe build --release --manifest-path rust/senja-updater/Cargo.toml --locked
    if ($LASTEXITCODE -ne 0) { throw 'Rust updater build failed' }
    Copy-Item -LiteralPath rust/senja-updater/target/release/senja-updater.exe -Destination Senja-Update.exe -Force
    if (-not (Test-Path -LiteralPath Assets/menu.css)) {
        Copy-Item -LiteralPath cmd/samar/ui/menu.css -Destination Assets/menu.css
    }
    if ($Run) { Start-Process -FilePath (Join-Path $PSScriptRoot 'Senja.exe') -WorkingDirectory $PSScriptRoot }
} finally { Pop-Location }
