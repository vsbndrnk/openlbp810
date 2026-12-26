param([ValidatePattern('^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$')][string]$Version = '0.1.8-dev')

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$env:PATH = "$env:PATH;$([Environment]::GetEnvironmentVariable('Path', 'User'));$([Environment]::GetEnvironmentVariable('Path', 'Machine'))"
foreach ($folder in 'build/toolchain/go/bin', 'build/toolchain/mingw64/bin') {
    $bin = Join-Path $root $folder
    if (Test-Path -LiteralPath $bin) { $env:PATH = "$bin;$env:PATH" }
}
$env:CGO_ENABLED = '1'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CC = 'gcc'
$env:CXX = 'g++'

function Invoke-BuildCommand {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with code $LASTEXITCODE" }
}

Push-Location $root
try {
    Invoke-BuildCommand cmake @('-S', 'native', '-B', 'build/native', '-G', 'Ninja', '-DCMAKE_BUILD_TYPE=Release', '-DCMAKE_CXX_COMPILER=g++')
    Invoke-BuildCommand cmake @('--build', 'build/native')
    Invoke-BuildCommand ctest @('--test-dir', 'build/native', '--output-on-failure')
    # Include the static archives in Go's link cache key.
    $bridgeHash = (Get-FileHash 'build/native/libopencapt_native.a').Hash
    $libcaptHash = (Get-FileHash 'build/native/libcapt.a').Hash
    $linkFlags = "-X main.appVersion=$Version -X main.nativeRevision=$($bridgeHash.Substring(0, 16))-$($libcaptHash.Substring(0, 16))"
    Invoke-BuildCommand go @('test', '-mod=readonly', '-ldflags', $linkFlags, './cmd/...')
    Invoke-BuildCommand go @('build', '-mod=readonly', '-trimpath', '-ldflags', $linkFlags, '-o', 'build/opencapt.exe', './cmd/opencapt')
} finally {
    Pop-Location
}
