param([ValidatePattern('^[0-9]+\.[0-9]+\.[0-9]+$')][string]$Version = '0.1.8')

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$compiler = Join-Path $env:WINDIR 'Microsoft.NET/Framework64/v4.0.30319/csc.exe'
if (!(Test-Path -LiteralPath $compiler -PathType Leaf)) {
    throw 'The Windows .NET Framework C# compiler was not found.'
}
$build = Join-Path $root 'build'
[IO.Directory]::CreateDirectory($build) | Out-Null
$exe = Join-Path $build 'OpenLBP810-Monitor.exe'
$icon = Join-Path $build 'installer-assets/setup.ico'
$versionFile = Join-Path $build 'MonitorVersion.cs'
@"
using System.Reflection;
[assembly: AssemblyTitle("OpenLBP 810 Printer Monitor")]
[assembly: AssemblyProduct("OpenLBP 810")]
[assembly: AssemblyVersion("$Version.0")]
[assembly: AssemblyFileVersion("$Version.0")]
[assembly: AssemblyInformationalVersion("$Version")]
"@ | Set-Content -LiteralPath $versionFile -Encoding utf8
$options = @('/nologo', '/target:winexe', '/platform:x64', '/optimize+', '/codepage:65001',
    '/r:System.Net.Http.dll', '/r:System.Web.Extensions.dll',
    "/win32manifest:$(Join-Path $root 'gui/Monitor.manifest')", "/out:$exe")
if (Test-Path -LiteralPath $icon -PathType Leaf) { $options += "/win32icon:$icon" }
& $compiler @options (Join-Path $root 'gui/Program.cs') (Join-Path $root 'gui/Monitor.cs') (Join-Path $root 'gui/MonitorLanguage.cs') $versionFile
if ($LASTEXITCODE -ne 0) { throw 'The printer monitor build failed.' }
Get-Item -LiteralPath $exe | Select-Object Name, Length
