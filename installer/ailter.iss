; Inno Setup script for the Windows installer.
; Per-user install (no administrator rights), adds the folder to the user PATH,
; optionally registers the logon task (ailter install -now), and removes both on uninstall.
; Build (see .github/workflows/release.yml):
;   ISCC /DAppVersion=1.2.0 /DArch=amd64 /DSourceExe=..\ailter.exe /DOutDir=..\dist installer\ailter.iss
; Arch is amd64 or arm64.

#ifndef AppVersion
  #error AppVersion is not defined (use /DAppVersion=X.Y.Z)
#endif
#ifndef Arch
  #define Arch "amd64"
#endif
#ifndef SourceExe
  #define SourceExe "..\ailter.exe"
#endif
#ifndef OutDir
  #define OutDir "..\dist"
#endif

[Setup]
AppId={{B7306BE3-E46C-4A55-83B9-F6855BF1C407}
AppName=ailter
AppVersion={#AppVersion}
AppPublisher=ailter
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
Name: "addtopath"; Description: "Add ailter to the user PATH"
Name: "autostart"; Description: "Start ailter at logon (Task Scheduler task, runs 'ailter install -now')"; Flags: unchecked

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "ailter.exe"; Flags: ignoreversion

[Registry]
Root: HKCU; Subkey: "Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addtopath; Check: NeedsAddPath(ExpandConstant('{app}'))

[Run]
Filename: "{app}\ailter.exe"; Parameters: "install -now"; Tasks: autostart; Flags: runhidden

[UninstallRun]
Filename: "{app}\ailter.exe"; Parameters: "uninstall"; RunOnceId: "RemoveTask"; Flags: runhidden skipifdoesntexist

[Code]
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

// An upgrade over a running copy: stop the logon task first so ailter.exe is not locked.
// Re-tick "Start ailter at logon" to register it again afterwards.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Exe: string;
  Code: Integer;
begin
  Exe := ExpandConstant('{app}\ailter.exe');
  if FileExists(Exe) then
    Exec(Exe, 'uninstall', '', SW_HIDE, ewWaitUntilTerminated, Code);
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
