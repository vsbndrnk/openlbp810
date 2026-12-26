#ifndef AppVersion
  #define AppVersion "0.1.8"
#endif

[Setup]
AppId={{913E6CEC-3D2F-4F4F-9C3F-EE5D27A62129}
AppName=OpenLBP 810
AppVersion={#AppVersion}
AppVerName=OpenLBP 810 {#AppVersion}
AppPublisher=OpenLBP 810
DefaultDirName={autopf}\OpenCAPT
DefaultGroupName=OpenLBP 810
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.22000
PrivilegesRequired=admin
UninstallDisplayIcon={app}\OpenLBP810.ico
SetupIconFile=..\build\installer-assets\setup.ico
WizardStyle=modern
WizardImageFile=..\build\installer-assets\wizard.bmp
WizardSmallImageFile=..\build\installer-assets\wizard-small.bmp
WizardImageStretch=yes
Compression=lzma2/max
SolidCompression=yes
CloseApplications=no
RestartApplications=no
OutputDir=..\build\installer
OutputBaseFilename=OpenLBP810-Setup-{#AppVersion}-x64

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[CustomMessages]
english.WelcomeTitle=Set up OpenLBP 810
english.WelcomeText=Print to the Canon LBP-810 from Chrome, Word, and other Windows apps.%n%nOpenLBP 810 runs in the background. You can connect the printer before or after setup.
english.ReadyTitle=Ready to install OpenLBP 810
english.ReadyText=Setup will start the OpenLBP 810 service and add the Canon LBP-810 to Windows using the built-in Microsoft IPP Class Driver.
english.FinishText=The OpenLBP 810 icon is in the Windows notification area. To print, choose your Canon LBP-810 queue in your app.
english.OpenPrinters=Open Printers & scanners
english.Busy=OpenLBP 810 has jobs in the Windows print queue. Let them finish before continuing.
english.PortInUse=Another program is using OpenLBP 810's local port 18631.
english.SetupFailed=OpenLBP 810 files were installed, but Windows printer setup did not finish.
english.UninstallFailed=OpenLBP 810 could not be stopped or removed. Uninstall has been canceled.
english.WrongFolder=Install OpenLBP 810 to its default Program Files folder.
english.Conflict=An existing service or printer with the OpenLBP 810 name has a different configuration.
russian.WelcomeTitle=Установка OpenLBP 810
russian.WelcomeText=Печатайте на Canon LBP-810 из Chrome, Word и других приложений Windows.%n%nOpenLBP 810 работает в фоне. Принтер можно подключить до или после установки.
russian.ReadyTitle=Готово к установке OpenLBP 810
russian.ReadyText=Мастер запустит службу OpenLBP 810 и добавит Canon LBP-810 в Windows через встроенный драйвер Microsoft IPP Class Driver.
russian.FinishText=Значок OpenLBP 810 находится в области уведомлений Windows. Для печати выберите очередь Canon LBP-810 в приложении.
russian.OpenPrinters=Открыть «Принтеры и сканеры»
russian.Busy=В очереди OpenLBP 810 есть задания. Дождитесь окончания печати и продолжите.
russian.PortInUse=Локальный порт OpenLBP 810 18631 занят другой программой.
russian.SetupFailed=Файлы OpenLBP 810 установлены, но Windows не завершила настройку принтера.
russian.UninstallFailed=Не удалось остановить или удалить OpenLBP 810. Удаление отменено.
russian.WrongFolder=Установите OpenLBP 810 в папку по умолчанию в Program Files.
russian.Conflict=Служба или принтер с именем OpenLBP 810 уже существует с другой конфигурацией.

[Files]
Source: "..\build\opencapt.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\build\OpenLBP810-Monitor.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\build\installer-assets\setup.ico"; DestDir: "{app}"; DestName: "OpenLBP810.ico"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}\licenses"; DestName: "OpenLBP810-LICENSE.txt"; Flags: ignoreversion
Source: "THIRD-PARTY-NOTICES.md"; DestDir: "{app}\licenses"; Flags: ignoreversion
Source: "..\build\installer-assets\licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion

[Icons]
Name: "{commonstartup}\OpenLBP 810"; Filename: "{app}\OpenLBP810-Monitor.exe"; Parameters: "--tray"
Name: "{group}\OpenLBP 810"; Filename: "{app}\OpenLBP810-Monitor.exe"
Name: "{group}\Canon LBP-810"; Filename: "{win}\explorer.exe"; Parameters: "ms-settings:printers"; IconFilename: "{app}\OpenLBP810.ico"
Name: "{group}\{cm:UninstallProgram,OpenLBP 810}"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\OpenLBP810-Monitor.exe"; Parameters: "--tray"; Flags: nowait runasoriginaluser; Check: SetupSucceeded
Filename: "ms-settings:printers"; Description: "{cm:OpenPrinters}"; Flags: shellexec postinstall skipifsilent unchecked; Check: SetupSucceeded

[UninstallDelete]
Type: files; Name: "{app}\service.log"
Type: files; Name: "{app}\queue-owned"

[Code]
var
  IntegrationFailed: Boolean;

function PSString(Value: String): String;
begin
  StringChangeEx(Value, #39, #39 + #39, True);
  Result := #39 + Value + #39;
end;

function RunPS(Commands: String; var Detail: String): Integer;
var
  Code: Integer;
  ErrorPath, CommandLine: String;
  Lines: TArrayOfString;
  I: Integer;
begin
  ErrorPath := ExpandConstant('{tmp}\OpenCAPT-integration.log');
  DeleteFile(ErrorPath);
  CommandLine := '$ErrorActionPreference=''Stop''; try { ' + Commands +
    ' } catch { $_.Exception.Message | Set-Content -Encoding UTF8 -LiteralPath ' +
    PSString(ErrorPath) + '; exit 1 }; exit 0';
  Detail := '';
  if not Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -NonInteractive -Command "' + CommandLine + '"', '',
    SW_HIDE, ewWaitUntilTerminated, Code) then
  begin
    Detail := SysErrorMessage(Code);
    Result := -1;
    Exit;
  end;
  Result := Code;
  if (Code <> 0) and LoadStringsFromFile(ErrorPath, Lines) then
    for I := 0 to GetArrayLength(Lines) - 1 do
      Detail := Detail + Lines[I] + #13#10;
  Log('OpenCAPT integration exit ' + IntToStr(Code) + ' ' + Detail);
end;

function CheckQueue: String;
begin
  Result := '$name=''Canon LBP-810 (OpenLBP 810)''; ' +
    '$q=Get-Printer -Name $name -ErrorAction SilentlyContinue; ' +
    '$legacy=Get-Printer -Name ''Canon LBP-810 (OpenCAPT)'' -ErrorAction SilentlyContinue; ' +
    'if ($q -and $legacy) { exit 23 }; ' +
    '$queue=if ($q) { $q } else { $legacy }; ' +
    'if ($queue) { ' +
    'if ($queue.DriverName -ne ''Microsoft IPP Class Driver'') { exit 23 }; ' +
    'if (Get-PrintJob -PrinterName $queue.Name) { exit 21 } }; ';
end;

function CheckService: String;
begin
  Result := '$service=Get-CimInstance Win32_Service -Filter (''Name='' + [char]39 + ''OpenCAPT'' + [char]39); ' +
    '$binary=[char]34 + ' + PSString(ExpandConstant('{app}\opencapt.exe')) +
    ' + [char]34 + '' service''; if ($service -and $service.PathName -ne $binary) { exit 23 }; ';
end;

function StopMonitor: String;
begin
  Result := 'Get-Process -Name OpenLBP810-Monitor -ErrorAction SilentlyContinue | ' +
    'Where-Object Path -eq ' + PSString(ExpandConstant('{app}\OpenLBP810-Monitor.exe')) +
    ' | ForEach-Object { Stop-Process -InputObject $_; Wait-Process -InputObject $_ -Timeout 8 }; ';
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Code: Integer;
  Detail: String;
begin
  if CompareText(ExpandConstant('{app}'), ExpandConstant('{autopf}\OpenCAPT')) <> 0 then
  begin
    Result := CustomMessage('WrongFolder');
    Exit;
  end;
  Code := RunPS(CheckQueue + CheckService + StopMonitor +
    '$s=Get-Service -Name OpenCAPT -ErrorAction SilentlyContinue; ' +
    'if ($s -and $s.Status -ne ''Stopped'') { Stop-Service -Name OpenCAPT }; ' +
    '$connection=Get-NetTCPConnection -LocalPort 18631 -State Listen -ErrorAction SilentlyContinue; ' +
    'foreach ($binding in $connection) { ' +
    '$p=Get-CimInstance Win32_Process -Filter (''ProcessId='' + $binding.OwningProcess); ' +
    '$old=Join-Path $env:LOCALAPPDATA ''OpenCAPT''; ' +
    '$known=@((Join-Path $old ''opencapt.exe''),(Join-Path $old ''opencapt-batch.exe'')); ' +
    'if ($binding.LocalAddress -ne ''127.0.0.1'' -or $p.ExecutablePath -notin $known ' +
    '-or $p.CommandLine -notmatch ''\sserve\s*$'') { exit 22 }; ' +
    'Stop-Process -Id $p.ProcessId; Wait-Process -Id $p.ProcessId -Timeout 8 -ErrorAction SilentlyContinue }', Detail);
  case Code of
    0: Result := '';
    21: Result := CustomMessage('Busy');
    22: Result := CustomMessage('PortInUse');
    23: Result := CustomMessage('Conflict');
  else
    Result := CustomMessage('SetupFailed') + #13#10 + Detail;
  end;
end;

function SetupSucceeded: Boolean;
begin
  Result := not IntegrationFailed;
end;

procedure InitializeWizard;
begin
  WizardForm.WelcomeLabel1.Caption := CustomMessage('WelcomeTitle');
  WizardForm.WelcomeLabel2.Caption := CustomMessage('WelcomeText');
  WizardForm.ReadyLabel.Caption := CustomMessage('ReadyText');
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpReady then
    WizardForm.PageNameLabel.Caption := CustomMessage('ReadyTitle');
  if CurPageID = wpFinished then
  begin
    if IntegrationFailed then
      WizardForm.FinishedLabel.Caption := CustomMessage('SetupFailed')
    else
      WizardForm.FinishedLabel.Caption := CustomMessage('FinishText');
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Detail: String;
begin
  if CurStep <> ssPostInstall then
    Exit;
  if RunPS(CheckQueue + CheckService +
    'if (!(Get-Service -Name OpenCAPT -ErrorAction SilentlyContinue)) { ' +
    'New-Service -Name OpenCAPT -DisplayName ''OpenLBP 810 Print Service'' ' +
    '-Description ''Local IPP printing for Canon LBP-810'' -BinaryPathName $binary -StartupType Automatic | Out-Null ' +
    '} else { Set-Service -Name OpenCAPT -DisplayName ''OpenLBP 810 Print Service'' -StartupType Automatic }; ' +
    'Start-Service -Name OpenCAPT; ' +
    '$service=Get-CimInstance Win32_Service -Filter (''Name='' + [char]39 + ''OpenCAPT'' + [char]39); ' +
    'for ($n=0; $n -lt 30; $n++) { ' +
    '$listen=Get-NetTCPConnection -LocalAddress 127.0.0.1 -LocalPort 18631 -State Listen -ErrorAction SilentlyContinue; ' +
    'if ($listen.OwningProcess -eq $service.ProcessId -and $service.ProcessId -ne 0) { break }; Start-Sleep -Milliseconds 250 }; ' +
    'if ($listen.OwningProcess -ne $service.ProcessId -or $service.ProcessId -eq 0) { throw ''OpenCAPT IPP service did not start'' }; ' +
    'if (!$queue) { ' +
    'Add-Printer -Name $name -IppURL ''http://127.0.0.1:18631/ipp/print''; ' +
    'Set-Content -LiteralPath ' + PSString(ExpandConstant('{app}\queue-owned')) + ' -Value $name }', Detail) <> 0 then
  begin
    IntegrationFailed := True;
    SuppressibleMsgBox(CustomMessage('SetupFailed') + #13#10 + Detail, mbError, MB_OK, IDOK);
  end;
end;

function GetCustomSetupExitCode: Integer;
begin
  if IntegrationFailed then Result := 13 else Result := 0;
end;

function InitializeUninstall: Boolean;
var
  Code: Integer;
  Detail: String;
begin
  Code := RunPS(CheckQueue + CheckService + StopMonitor +
    '$s=Get-Service -Name OpenCAPT -ErrorAction SilentlyContinue; ' +
    'if ($s -and $s.Status -ne ''Stopped'') { Stop-Service -Name OpenCAPT }; ' +
    'if ($queue -and (Test-Path -LiteralPath ' + PSString(ExpandConstant('{app}\queue-owned')) +
    ')) { Remove-Printer -Name $queue.Name }; ' +
    'if ($s) { sc.exe delete OpenCAPT | Out-Null; if ($LASTEXITCODE -ne 0) { throw ''OpenCAPT service deletion failed'' } }', Detail);
  Result := Code = 0;
  if Code = 21 then
    SuppressibleMsgBox(CustomMessage('Busy'), mbError, MB_OK, IDOK)
  else if Code = 23 then
    SuppressibleMsgBox(CustomMessage('Conflict'), mbError, MB_OK, IDOK)
  else if not Result then
    SuppressibleMsgBox(CustomMessage('UninstallFailed') + #13#10 + Detail, mbError, MB_OK, IDOK);
end;
