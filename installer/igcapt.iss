#ifndef MyAppVersion
  #define MyAppVersion "0.0.0"
#endif

#define MyAppName "igcapt"
#define MyAppExeName "igcapt.exe"
#define MyAppPublisher "discrimy"
#define MyAppURL "https://github.com/discrimy/igcapt"

[Setup]
AppId={{FCB19289-53F5-4D74-B2D2-9811F13F0DE3}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}/issues
AppUpdatesURL={#MyAppURL}/releases
AppCopyright=Copyright (C) 2025 {#MyAppPublisher}
DefaultDirName={autopf}\{#MyAppName}
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
LicenseFile=..\LICENSE
OutputDir=..\dist
OutputBaseFilename=igcapt-setup-{#MyAppVersion}
UninstallDisplayIcon={app}\{#MyAppExeName}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
SetupLogging=yes
VersionInfoVersion={#MyAppVersion}
VersionInfoDescription={#MyAppName} installer
VersionInfoProductName={#MyAppName}
VersionInfoProductVersion={#MyAppVersion}
VersionInfoCompany={#MyAppPublisher}
VersionInfoCopyright=Copyright (C) 2025 {#MyAppPublisher}
CloseApplications=no
UsedUserAreasWarning=no

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked
Name: "autostart"; Description: "Start {#MyAppName} with Windows"; Flags: checkedonce

[Files]
Source: "..\dist\{#MyAppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{group}\Uninstall {#MyAppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#MyAppName}}"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/IM {#MyAppExeName} /F"; Flags: runhidden; RunOnceId: "KillIgt"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM igcaps.exe /F"; Flags: runhidden; RunOnceId: "KillIgc"
Filename: "{sys}\schtasks.exe"; Parameters: "/Delete /TN igcapt /F"; Flags: runhidden; RunOnceId: "DelTask"
Filename: "{sys}\reg.exe"; Parameters: "delete HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v igcapt /f"; Flags: runhidden; RunOnceId: "DelRun"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\igcapt"

[Code]
function KillImage(const ImageName: String): Boolean;
var
  ResultCode: Integer;
begin
  Result := Exec(ExpandConstant('{sys}\taskkill.exe'),
    '/IM ' + ImageName + ' /F', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  KillImage('{#MyAppExeName}');
  KillImage('igcaps.exe');
  Result := '';
end;

function ExistingAutostart: Boolean;
var
  ResultCode: Integer;
begin
  Result := RegValueExists(HKCU,
    'Software\Microsoft\Windows\CurrentVersion\Run', 'igcapt');
  if not Result then
    Result := Exec(ExpandConstant('{sys}\schtasks.exe'), '/Query /TN igcapt',
      '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0);
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
  AppExe: String;
  TaskParams: String;
  WantAutostart: Boolean;
begin
  if CurStep = ssPostInstall then
  begin
    AppExe := ExpandConstant('{app}\{#MyAppExeName}');
    WantAutostart := WizardIsTaskSelected('autostart');
    // A silent upgrade without /TASKS must not turn off an existing autostart.
    if not WantAutostart and WizardSilent and ExistingAutostart then
    begin
      WantAutostart := True;
      Log('igcapt: preserving existing autostart');
    end;

    if WantAutostart then
    begin
      Log('igcapt: autostart selected');
      // Recreate the task so an upgrade always points at this installation.
      Exec(ExpandConstant('{sys}\schtasks.exe'), '/Delete /TN igcapt /F',
        '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
      Log('igcapt: task delete code ' + IntToStr(ResultCode));
      TaskParams := '/Create /TN igcapt /SC ONLOGON /RL HIGHEST /TR "\"' + AppExe + '\"" /F';
      Log('igcapt: ' + TaskParams);
      if Exec(ExpandConstant('{sys}\schtasks.exe'), TaskParams,
        '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
        Log('igcapt: task create code ' + IntToStr(ResultCode))
      else
        Log('igcapt: task create exec failed, code ' + IntToStr(ResultCode));
      if ResultCode = 0 then
      begin
        Exec(ExpandConstant('{sys}\reg.exe'),
          'delete HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v igcapt /f',
          '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
        DelTree(ExpandConstant('{localappdata}\igcapt'), True, True, True);
      end
      else
        Log('igcapt: keeping the legacy per-user install.');
    end
    else
    begin
      Log('igcapt: autostart not selected');
      Exec(ExpandConstant('{sys}\schtasks.exe'), '/Delete /TN igcapt /F',
        '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
      Exec(ExpandConstant('{sys}\reg.exe'),
        'delete HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v igcapt /f',
        '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
      DelTree(ExpandConstant('{localappdata}\igcapt'), True, True, True);
    end;
  end;
end;
