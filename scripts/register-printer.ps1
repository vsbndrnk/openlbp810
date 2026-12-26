$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$log = Join-Path $root 'build/ipp-register.log'
$name = 'Canon LBP-810 (OpenCAPT)'

try {
    if (!(Get-Printer -Name $name -ErrorAction SilentlyContinue)) {
        Add-Printer -Name $name -IppURL 'http://127.0.0.1:18631/ipp/print'
    }
    Get-Printer -Name $name | Select-Object Name, DriverName, PortName |
        ConvertTo-Json | Set-Content -LiteralPath $log -Encoding utf8
} catch {
    $_ | Out-String | Set-Content -LiteralPath $log -Encoding utf8
    exit 1
}
