$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$log = Join-Path $root 'build/ipp-register.log'
$name = 'Canon LBP-810 (OpenLBP 810)'
$legacyName = 'Canon LBP-810 (OpenCAPT)'

try {
    $queue = Get-Printer -Name $name -ErrorAction SilentlyContinue
    if (!$queue) {
        $queue = Get-Printer -Name $legacyName -ErrorAction SilentlyContinue
    }
    if (!$queue) {
        Add-Printer -Name $name -IppURL 'http://127.0.0.1:18631/ipp/print'
        $queue = Get-Printer -Name $name
    }
    if ($queue.DriverName -ne 'Microsoft IPP Class Driver') {
        throw "The printer queue '$($queue.Name)' uses a different driver."
    }
    $queue | Select-Object Name, DriverName, PortName |
        ConvertTo-Json | Set-Content -LiteralPath $log -Encoding utf8
} catch {
    $_ | Out-String | Set-Content -LiteralPath $log -Encoding utf8
    exit 1
}
