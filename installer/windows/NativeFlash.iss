#ifndef MyAppVersion
  #define MyAppVersion "0.3.0"
#endif
#ifndef MyArch
  #define MyArch "amd64"
#endif
#ifndef MySourceDir
  #define MySourceDir "..\..\dist\NativeFlash-windows-amd64"
#endif
#ifndef MyOutputDir
  #define MyOutputDir "..\..\dist"
#endif

#if MyArch == "arm64"
  #define MyArchAllowed "arm64"
  #define MyArch64Bit "arm64"
#else
  #define MyArchAllowed "x64compatible"
  #define MyArch64Bit "x64compatible"
#endif

[Setup]
AppId={{8E2D4C6A-7A1B-4B9E-9F3C-6A2D8E4F1C5B}
AppName=NativeFlash
AppVersion={#MyAppVersion}
AppPublisher=AkagiYui
AppPublisherURL=https://github.com/AkagiYui/NativeFlash
AppSupportURL=https://github.com/AkagiYui/NativeFlash/issues
DefaultDirName={autopf}\NativeFlash
DefaultGroupName=NativeFlash
DisableProgramGroupPage=yes
LicenseFile={#MySourceDir}\LICENSE
OutputDir={#MyOutputDir}
OutputBaseFilename=NativeFlash-windows-{#MyArch}-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
ArchitecturesAllowed={#MyArchAllowed}
ArchitecturesInstallIn64BitMode={#MyArch64Bit}
UninstallDisplayIcon={app}\NativeFlash.exe

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#MySourceDir}\NativeFlash.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\ThirdPartyLicenses.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\NativeFlash"; Filename: "{app}\NativeFlash.exe"
Name: "{autodesktop}\NativeFlash"; Filename: "{app}\NativeFlash.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\NativeFlash.exe"; Description: "{cm:LaunchProgram,NativeFlash}"; Flags: nowait postinstall skipifsilent runascurrentuser
