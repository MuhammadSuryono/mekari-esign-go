; Mekari E-Sign Service Installer (SQLite-only)
; Inno Setup Script
; Download Inno Setup from: https://jrsoftware.org/isinfo.php

#define MyAppName "Mekari E-Sign Service"
#define MyAppVersion "1.0.0"
#define MyAppPublisher "MyBoost"
#define MyAppURL "https://github.com/muhammadsuryono/mekari-esign-go"
#define MyAppExeName "mekari-esign.exe"

[Setup]
; Unique identifier for this application
AppId={{A1B2C3D4-E5F6-7890-ABCD-EF1234567890}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
AppUpdatesURL={#MyAppURL}/releases
DefaultDirName={autopf}\MekariEsign
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
; Output settings
OutputDir=..\..\dist
OutputBaseFilename=MekariEsignSetup-{#MyAppVersion}
; Compression settings
Compression=lzma2/ultra64
SolidCompression=yes
; UI settings
WizardStyle=modern
WizardImageFile=compiler:WizModernImage.bmp
WizardSmallImageFile=compiler:WizModernSmallImage.bmp
; Require admin privileges for service installation
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog
; 64-bit installation
ArchitecturesInstallIn64BitMode=x64
ArchitecturesAllowed=x64
; Enable logging
SetupLogging=yes
; Uninstall settings
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName={#MyAppName}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Types]
Name: "full"; Description: "Full installation (recommended)"
Name: "compact"; Description: "Compact installation (service only)"
Name: "custom"; Description: "Custom installation"; Flags: iscustom

[Components]
Name: "main"; Description: "Mekari E-Sign Service (with embedded SQLite database)"; Types: full compact custom; Flags: fixed

[Files]
; Main application (includes pure-Go SQLite driver; no PostgreSQL/Redis/NSSM needed)
Source: "..\..\bin\windows\mekari-esign.exe"; DestDir: "{app}"; Flags: ignoreversion; Components: main

; Configuration file (only copy if doesn't exist)
Source: "..\..\config.example.yml"; DestDir: "{app}"; DestName: "config.yml"; Flags: onlyifdoesntexist; Components: main

[Dirs]
; Create data and working directories
Name: "{app}\data"; Components: main
Name: "{app}\logs"; Components: main
Name: "{app}\documents"; Components: main
Name: "{app}\documents\ready"; Components: main
Name: "{app}\documents\progress"; Components: main
Name: "{app}\documents\finish"; Components: main
Name: "{app}\.backup"; Components: main

[Icons]
; Start menu shortcuts
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Parameters: "-debug"; WorkingDir: "{app}"
Name: "{group}\Configuration"; Filename: "notepad.exe"; Parameters: """{app}\config.yml"""
Name: "{group}\Logs Folder"; Filename: "{app}\logs"
Name: "{group}\Start Service"; Filename: "{app}\{#MyAppExeName}"; Parameters: "-start"; Flags: runminimized
Name: "{group}\Stop Service"; Filename: "{app}\{#MyAppExeName}"; Parameters: "-stop"; Flags: runminimized
Name: "{group}\Check for Updates"; Filename: "{app}\{#MyAppExeName}"; Parameters: "-update"
Name: "{group}\Uninstall {#MyAppName}"; Filename: "{uninstallexe}"

[Run]
; Post-installation tasks

; Install main Windows service (database is created automatically on first start)
Filename: "{app}\{#MyAppExeName}"; Parameters: "-install"; StatusMsg: "Installing Mekari E-Sign service..."; Flags: runhidden waituntilterminated; Components: main

; Schedule auto-update task
Filename: "schtasks.exe"; Parameters: "/create /tn ""MekariEsignUpdater"" /tr """"""{app}\{#MyAppExeName}"" -update"" /sc daily /st 03:00 /f"; StatusMsg: "Setting up auto-update schedule..."; Flags: runhidden waituntilterminated; Components: main

; Open configuration file for editing
Filename: "notepad.exe"; Parameters: """{app}\config.yml"""; Description: "Edit configuration file"; Flags: postinstall nowait skipifsilent unchecked

; Start service
Filename: "{app}\{#MyAppExeName}"; Parameters: "-start"; Description: "Start service now"; Flags: postinstall nowait skipifsilent

[UninstallRun]
; Stop and uninstall services in reverse order
Filename: "{app}\{#MyAppExeName}"; Parameters: "-stop"; Flags: runhidden waituntilterminated
Filename: "{app}\{#MyAppExeName}"; Parameters: "-uninstall"; Flags: runhidden waituntilterminated
; Remove scheduled task
Filename: "schtasks.exe"; Parameters: "/delete /tn ""MekariEsignUpdater"" /f"; Flags: runhidden waituntilterminated

[Code]
var
  PortPage: TInputQueryWizardPage;

procedure InitializeWizard;
begin
  // Service configuration page
  PortPage := CreateInputQueryPage(wpSelectDir,
    'Service Configuration',
    'Configure service port',
    'Enter the port number for the E-Sign service:');
  PortPage.Add('HTTP Port:', False);
  PortPage.Values[0] := '8080';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ConfigFile: String;
  Lines: TArrayOfString;
  I: Integer;
  AppPort: String;
begin
  if CurStep = ssPostInstall then
  begin
    // Update configuration file with user-provided values
    ConfigFile := ExpandConstant('{app}\config.yml');

    if LoadStringsFromFile(ConfigFile, Lines) then
    begin
      AppPort := PortPage.Values[0];
      for I := 0 to GetArrayLength(Lines) - 1 do
      begin
        if (AppPort <> '') and (Pos('port: 8080', Lines[I]) > 0) then
          Lines[I] := '  port: ' + AppPort;
      end;

      SaveStringsToFile(ConfigFile, Lines, False);
    end;
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Result := '';
  // Stop existing service before upgrading
  Exec(ExpandConstant('{sys}\net.exe'), 'stop MekariEsign', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(2000);
end;

function InitializeSetup(): Boolean;
begin
  Result := True;
  // Check if running as admin
  if not IsAdmin then
  begin
    MsgBox('This installer requires administrator privileges. Please run as Administrator.', mbError, MB_OK);
    Result := False;
  end;
end;
