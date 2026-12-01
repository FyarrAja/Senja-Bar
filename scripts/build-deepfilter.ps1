#requires -Version 5.1
param(
    [string]$CargoExe = 'cargo',
    [string]$GitExe = 'git',
    [string]$SourceDir = ''
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
if ($SourceDir -eq '') { $SourceDir = Join-Path $root 'native/deepfilter-src' }
$source = [IO.Path]::GetFullPath($SourceDir)
$expectedCommit = '978576aa8400552a4ce9730838c635aa30db5e61'
$expectedModelHash = 'C94D91F70911001C946E0FABB4AA9ADC37045F45A03B56008CB0C8244CB63616'

if (-not (Test-Path -LiteralPath $source)) {
    & $GitExe clone --depth 1 --branch v0.5.6 https://github.com/Rikorose/DeepFilterNet.git $source
    if ($LASTEXITCODE -ne 0) { throw 'DeepFilterNet clone failed' }
}
$actualCommit = (& $GitExe -C $source rev-parse HEAD).Trim()
if ($LASTEXITCODE -ne 0 -or $actualCommit -ne $expectedCommit) {
    throw "DeepFilterNet source commit mismatch: $actualCommit"
}

$bridge = Join-Path $source 'senja-bridge'
New-Item -ItemType Directory -Path (Join-Path $bridge 'src') -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $root 'rust/senja-deepfilter-bridge/Cargo.toml') -Destination (Join-Path $bridge 'Cargo.toml') -Force
Copy-Item -LiteralPath (Join-Path $root 'rust/senja-deepfilter-bridge/src/lib.rs') -Destination (Join-Path $bridge 'src/lib.rs') -Force
$manifestPath = Join-Path $source 'Cargo.toml'
$manifest = [IO.File]::ReadAllText($manifestPath)
if (-not $manifest.Contains('"senja-bridge"')) {
    if (-not $manifest.Contains('  "demo",')) { throw 'Unexpected DeepFilterNet workspace manifest' }
    $manifest = $manifest.Replace('  "demo",', "  `"demo`",`r`n  `"senja-bridge`",")
    [IO.File]::WriteAllText($manifestPath, $manifest, (New-Object Text.UTF8Encoding($false)))
}

$lockPath = Join-Path $source 'Cargo.lock'
if (-not ([IO.File]::ReadAllText($lockPath) -match 'name = "time"\r?\nversion = "0\.3\.41"')) {
    & $CargoExe update -p time --precise 0.3.41 --manifest-path $manifestPath
    if ($LASTEXITCODE -ne 0) { throw 'DeepFilterNet dependency update failed' }
}
& $CargoExe build --release -p senja_df_bridge --manifest-path $manifestPath
if ($LASTEXITCODE -ne 0) { throw 'DeepFilterNet bridge build failed' }

$model = Join-Path $source 'models/DeepFilterNet3_onnx.tar.gz'
if ((Get-FileHash -LiteralPath $model -Algorithm SHA256).Hash -ne $expectedModelHash) {
    throw 'DeepFilterNet3 model hash mismatch'
}
$out = Join-Path $root 'native/bin'
New-Item -ItemType Directory -Path $out -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $source 'target/release/senja_df_bridge.dll') -Destination (Join-Path $out 'SenjaDeepFilter.dll') -Force
Copy-Item -LiteralPath $model -Destination (Join-Path $out 'DeepFilterNet3_onnx.tar.gz') -Force
Copy-Item -LiteralPath (Join-Path $source 'LICENSE-MIT') -Destination (Join-Path $out 'DeepFilterNet-LICENSE-MIT.txt') -Force
Copy-Item -LiteralPath (Join-Path $source 'LICENSE-APACHE') -Destination (Join-Path $out 'DeepFilterNet-LICENSE-APACHE.txt') -Force
Write-Output (Join-Path $out 'SenjaDeepFilter.dll')
