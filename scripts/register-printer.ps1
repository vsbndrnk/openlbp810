$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$log = Join-Path $root 'build/ipp-register.log'
$name = 'Canon LBP-810 (OpenLBP 810)'
$legacyName = 'Canon LBP-810 (OpenCAPT)'

try {
    if (!(Get-Printer -Name $name -ErrorAction SilentlyContinue)) {
        $legacy = Get-Printer -Name $legacyName -ErrorAction SilentlyContinue
        if ($legacy) {
            if ($legacy.DriverName -ne 'Microsoft IPP Class Driver' -or (Get-PrintJob -PrinterName $legacyName)) {
                throw 'The old printer queue cannot be renamed while it has jobs or belongs to a different driver.'
            }
            Rename-Printer -Name $legacyName -NewName $name
        } else {
            Add-Printer -Name $name -IppURL 'http://127.0.0.1:18631/ipp/print'
        }
    }
    Get-Printer -Name $name | Select-Object Name, DriverName, PortName |
        ConvertTo-Json | Set-Content -LiteralPath $log -Encoding utf8
} catch {
    $_ | Out-String | Set-Content -LiteralPath $log -Encoding utf8
    exit 1
}
