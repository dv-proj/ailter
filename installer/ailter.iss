; Inno Setup script for the Windows installer.
; Per-user install (no administrator rights), adds the folder to the user PATH,
; optionally switches the status port on (task "statusport", on by default, independent of the tray icon),
; optionally registers the logon task(s) (ailter install -now: the proxy and, because ailter-tray.exe
; is installed next to it, the tray icon), and removes everything on uninstall.
; Build (see .github/workflows/release.yml):
;   ISCC /DAppVersion=1.2.0 /DArch=amd64 /DSourceExe=..\build\windows_amd64\ailter.exe /DSourceTrayExe=..\build\windows_amd64\ailter-tray.exe /DOutDir=..\build\dist installer\ailter.iss
; (the exe files come from "scripts/build.sh build VERSION windows ARCH"). Arch is amd64 or arm64.

#ifndef AppVersion
  #error AppVersion is not defined (use /DAppVersion=X.Y.Z)
#endif
#ifndef Arch
  #define Arch "amd64"
#endif
#ifndef SourceExe
  #define SourceExe "..\ailter.exe"
#endif
#ifndef SourceTrayExe
  #define SourceTrayExe "..\ailter-tray.exe"
#endif
#ifndef OutDir
  #define OutDir "..\build\dist"
#endif

[Setup]
AppId={{B7306BE3-E46C-4A55-83B9-F6855BF1C407}
AppName=AIlter
AppVersion={#AppVersion}
AppPublisher=AIlter
AppPublisherURL=https://github.com/dv-proj/ailter
DefaultDirName={autopf}\ailter
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ChangesEnvironment=yes
OutputDir={#OutDir}
OutputBaseFilename=ailter_{#AppVersion}_windows_{#Arch}_setup
UninstallDisplayIcon={app}\ailter.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
#if Arch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
#endif

[Tasks]
Name: "addtopath"; Description: "Add AIlter to the user PATH"
Name: "startmenu"; Description: "Add the AIlter tray icon to the Start menu"
Name: "statusport"; Description: "Switch the AIlter status port on (127.0.0.1, used by the tray icon, 'ailter reload' and 'ailter stop'); written to a new config, an existing config is not changed"
Name: "autostart"; Description: "Start AIlter at logon, with the notification area icon (Task Scheduler tasks, runs 'ailter install -now')"; Flags: unchecked
Name: "replaceconfig"; Description: "Replace the existing config with the starter config (one entry per AI provider); the old file is kept with a date suffix"; Flags: unchecked; Check: ConfigExists
Name: "tray"; Description: "Show the AIlter icon in the notification area at logon (without starting AIlter; not needed when the task above is ticked)"; Flags: unchecked

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "ailter.exe"; Flags: ignoreversion
Source: "{#SourceTrayExe}"; DestDir: "{app}"; DestName: "ailter-tray.exe"; Flags: ignoreversion

[Icons]
; No arguments: the tray finds the config and the status port by itself (default config path, AILTER_CONFIG)
Name: "{autoprograms}\AIlter"; Filename: "{app}\ailter-tray.exe"; Tasks: startmenu

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addtopath; Check: NeedsAddPath(ExpandConstant('{app}'))

[Run]
Filename: "{app}\ailter.exe"; Parameters: "install -now{code:StatusFlag}{code:ReplaceFlag}"; Tasks: autostart; Flags: runhidden
; Only the tray: "install -now" above already registers the tray task, so this is for "tray" without "autostart"
Filename: "{app}\ailter.exe"; Parameters: "install -tray-only -now{code:StatusFlag}{code:ReplaceFlag}"; Tasks: tray; Check: TrayWithoutAutostart; Flags: runhidden
; Only the config: neither the logon task nor the tray icon is chosen ("init" keeps an existing config unless -replace-config)
Filename: "{app}\ailter.exe"; Parameters: "init -log ""{localappdata}\ailter\ailter.log""{code:StatusFlag}{code:ReplaceFlag}"; Tasks: replaceconfig statusport; Check: ConfigOnly; Flags: runhidden

[UninstallRun]
Filename: "{app}\ailter.exe"; Parameters: "uninstall"; RunOnceId: "RemoveTask"; Flags: runhidden skipifdoesntexist
; Best effort: a tray started by hand is not a task, but would lock ailter-tray.exe
Filename: "{sys}\taskkill.exe"; Parameters: "/IM ailter-tray.exe /F"; RunOnceId: "StopTray"; Flags: runhidden skipifdoesntexist

[Code]
var
  StatusPortPage: TInputQueryWizardPage;

// True for 1..65535 written with digits only; Port gets the number.
function ParsePort(const S: string; var Port: Integer): Boolean;
var
  I: Integer;
begin
  Result := False;
  Port := 0;
  if (Length(S) < 1) or (Length(S) > 5) then exit;
  for I := 1 to Length(S) do
    if (S[I] < '0') or (S[I] > '9') then exit;
  Port := StrToInt(S);
  Result := (Port >= 1) and (Port <= 65535);
end;

// The port for ailter install and init: the page value, or 8786 when it is not valid (silent installs).
function StatusPort(Param: string): string;
var
  Port: Integer;
begin
  if ParsePort(Trim(StatusPortPage.Values[0]), Port) then
    Result := IntToStr(Port)
  else
    Result := '8786';
end;

procedure InitializeWizard;
var
  Port: Integer;
  Initial: string;
begin
  Initial := '8786';
  if ParsePort(Trim(ExpandConstant('{param:STATUSPORT|}')), Port) then
    Initial := IntToStr(Port);
  StatusPortPage := CreateInputQueryPage(wpSelectTasks, 'Status port',
    'Port of the AIlter status monitor',
    'The tray icon, "ailter reload" and "ailter stop" reach AIlter through this local port (127.0.0.1). It is written to a new config file as status_listen; an existing config is not changed.');
  StatusPortPage.Add('Status port (1-65535):', False);
  StatusPortPage.Values[0] := Initial;
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if PageID = StatusPortPage.ID then
    Result := not WizardIsTaskSelected('statusport');
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Port: Integer;
begin
  Result := True;
  if CurPageID = StatusPortPage.ID then
    if not ParsePort(Trim(StatusPortPage.Values[0]), Port) then
    begin
      MsgBox('Enter a port number from 1 to 65535.', mbError, MB_OK);
      Result := False;
    end;
end;

function NeedsAddPath(Param: string): Boolean;
var
  OrigPath: string;
begin
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', OrigPath) then
  begin
    Result := True;
    exit;
  end;
  Result := Pos(';' + Uppercase(Param) + ';', ';' + Uppercase(OrigPath) + ';') = 0;
end;

function ConfigExists: Boolean;
begin
  Result := FileExists(ExpandConstant('{userappdata}\ailter\config.jsonc'));
end;

// " -replace-config" when the task is ticked: AIlter renames the old config (date suffix) and writes the starter one.
function ReplaceFlag(Param: string): string;
begin
  if WizardIsTaskSelected('replaceconfig') then
    Result := ' -replace-config'
  else
    Result := '';
end;

// " -status-port N" when the task is ticked (it does not depend on the tray icon), else nothing: the status port stays off.
function StatusFlag(Param: string): string;
begin
  if WizardIsTaskSelected('statusport') then
    Result := ' -status-port ' + StatusPort('')
  else
    Result := '';
end;

function ConfigOnly: Boolean;
begin
  Result := not (WizardIsTaskSelected('autostart') or WizardIsTaskSelected('tray'));
end;

function TrayWithoutAutostart: Boolean;
begin
  Result := not WizardIsTaskSelected('autostart');
end;

// An upgrade over a running copy: stop the logon tasks first so ailter.exe and ailter-tray.exe are not locked.
// Re-tick "Start AIlter at logon" (or the tray task) to register them again afterwards.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Exe: string;
  Code: Integer;
begin
  Exe := ExpandConstant('{app}\ailter.exe');
  if FileExists(Exe) then
    Exec(Exe, 'uninstall', '', SW_HIDE, ewWaitUntilTerminated, Code);
  // best effort: a tray that is not a task (or an older ailter.exe that does not know the tray task)
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/IM ailter-tray.exe /F', '', SW_HIDE, ewWaitUntilTerminated, Code);
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  OrigPath, Dir, NewPath: string;
  P: Integer;
begin
  if CurUninstallStep <> usPostUninstall then exit;
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', OrigPath) then exit;
  Dir := ExpandConstant('{app}');
  NewPath := ';' + OrigPath + ';';
  P := Pos(';' + Uppercase(Dir) + ';', Uppercase(NewPath));
  if P = 0 then exit;
  Delete(NewPath, P, Length(Dir) + 1);
  // NewPath still has the leading and trailing ';' added above
  NewPath := Copy(NewPath, 2, Length(NewPath) - 2);
  RegWriteExpandStringValue(HKCU, 'Environment', 'Path', NewPath);
end;
