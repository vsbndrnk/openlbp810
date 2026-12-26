param(
    [ValidatePattern('^[0-9]+\.[0-9]+\.[0-9]+$')][string]$Version = '0.1.2',
    [string]$InnoCompiler,
    [string]$Python
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

function Find-PackageTool {
    param([string]$Command, [string[]]$Candidates)
    foreach ($candidate in $Candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            return (Resolve-Path -LiteralPath $candidate).Path
        }
    }
    $resolved = Get-Command $Command -CommandType Application -ErrorAction SilentlyContinue
    if (!$resolved) { throw "Required packaging tool not found: $Command" }
    return $resolved.Source
}

$InnoCompiler = Find-PackageTool 'ISCC.exe' @(
    $InnoCompiler,
    (Join-Path $root 'build/toolchain/inno/ISCC.exe'),
    (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6/ISCC.exe')
)
$Python = Find-PackageTool 'python.exe' @(
    $Python,
    (Join-Path $env:USERPROFILE '.cache/codex-runtimes/codex-primary-runtime/dependencies/python/python.exe')
)

Push-Location $root
try {
    & (Join-Path $PSScriptRoot 'build.ps1') -Version $Version
    $assets = Join-Path $root 'build/installer-assets'
    $notices = Join-Path $assets 'licenses'
    [IO.Directory]::CreateDirectory($notices) | Out-Null
    & $Python (Join-Path $root 'installer/branding.py') $assets
    if ($LASTEXITCODE -ne 0) { throw 'Wizard artwork generation failed. Install Pillow for the selected Python.' }
    & (Join-Path $PSScriptRoot 'build-gui.ps1') -Version $Version

    $goRoot = go env GOROOT
    if ($LASTEXITCODE -ne 0) { throw 'Unable to find the Go runtime license' }
    $goipp = go list -mod=readonly -m -f '{{.Dir}}' github.com/OpenPrinting/goipp
    if ($LASTEXITCODE -ne 0) { throw 'Unable to find the goipp license' }
    $windows = go list -mod=readonly -m -f '{{.Dir}}' golang.org/x/sys
    if ($LASTEXITCODE -ne 0) { throw 'Unable to find the x/sys license' }
    Copy-Item -Force -LiteralPath (Join-Path $goRoot 'LICENSE') -Destination (Join-Path $notices 'Go-LICENSE.txt')
    Copy-Item -Force -LiteralPath (Join-Path $goipp 'LICENSE') -Destination (Join-Path $notices 'goipp-LICENSE.txt')
    Copy-Item -Force -LiteralPath (Join-Path $windows 'LICENSE') -Destination (Join-Path $notices 'x-sys-LICENSE.txt')
    Copy-Item -Force -LiteralPath 'vendor/libcapt/LICENSE' -Destination (Join-Path $notices 'libcapt-LICENSE.txt')
    Copy-Item -Force -Path 'installer/licenses/*.txt' -Destination $notices
    & $InnoCompiler "/DAppVersion=$Version" (Join-Path $root 'installer/OpenLBP810.iss')
    if ($LASTEXITCODE -ne 0) { throw 'Inno Setup compilation failed' }

    $setup = Join-Path $root "build/installer/OpenLBP810-Setup-$Version-x64.exe"
    $hash = (Get-FileHash -LiteralPath $setup).Hash.ToLowerInvariant()
    "$hash  $([IO.Path]::GetFileName($setup))" | Set-Content -LiteralPath "$setup.sha256" -Encoding ascii
    Get-Item -LiteralPath $setup | Select-Object FullName, Length
} finally {
    Pop-Location
}
