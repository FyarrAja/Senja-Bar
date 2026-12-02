#requires -Version 5.1
param(
    [string]$Version = '1.3.14',
    [string]$GoExe = 'go',
    [string]$OutDir = 'dist'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    $out = [IO.Path]::GetFullPath((Join-Path $root $OutDir))
    New-Item -ItemType Directory -Path $out -Force | Out-Null

    & $GoExe build -trimpath -ldflags="-s -w -H windowsgui -X main.buildVersion=$Version" -o (Join-Path $root 'Senja-Fluent.exe') ./cmd/samar
    if ($LASTEXITCODE -ne 0) { throw 'Senja-Fluent build failed' }

    $stage = Join-Path $out ('installer-stage-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    try {
        $files = @(
            'Senja-Fluent.exe', 'SenjaDeepFilter.dll', 'SenjaNoise.dll', 'DeepFilterNet3_onnx.tar.gz',
            'ExplorerTAP.dll', 'ExplorerHooks.dll', 'ProgramLog.dll', 'Xaml.dll', 'resources.pri',
            'senja.ico', 'Senja-Update.exe'
        )
        foreach ($f in $files) {
            $src = Join-Path $root $f
            if (Test-Path -LiteralPath $src) {
                Copy-Item -LiteralPath $src -Destination (Join-Path $stage $f) -Force
            }
        }
        $payload = Join-Path $root 'cmd/installer/payload.zip'
        if (Test-Path -LiteralPath $payload) { Remove-Item -LiteralPath $payload -Force }
        Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $payload -Force
    } finally {
        Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
    }

    if (Test-Path -LiteralPath (Join-Path $root 'Assets/icon.png')) {
        Copy-Item -LiteralPath (Join-Path $root 'Assets/icon.png') -Destination (Join-Path $root 'cmd/installer/logo.png') -Force
    }
    if (Test-Path -LiteralPath (Join-Path $root 'cmd/samar/resource.syso')) {
        Copy-Item -LiteralPath (Join-Path $root 'cmd/samar/resource.syso') -Destination (Join-Path $root 'cmd/installer/resource.syso') -Force
    }
    & $GoExe test ./cmd/installer/...
    if ($LASTEXITCODE -ne 0) { throw 'Installer tests failed' }

    $setupOut = Join-Path $out 'Senja-Setup.exe'
    & $GoExe build -tags bundled -trimpath -ldflags="-s -w -H windowsgui -X main.buildVersion=$Version" -o $setupOut ./cmd/installer
    if ($LASTEXITCODE -ne 0) { throw 'Senja-Setup.exe build failed' }
    Copy-Item -LiteralPath $setupOut -Destination (Join-Path $root 'Senja-Setup.exe') -Force
    Write-Output "INSTALLER_OK: $setupOut"
} finally {
    Pop-Location
}
