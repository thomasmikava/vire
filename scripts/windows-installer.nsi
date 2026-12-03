Unicode true
!include "LogicLib.nsh"
!include "x64.nsh"

!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Vire"
; NSIS runs as a 32-bit process. Use native PowerShell to read the installed process's executable path.
!define POWERSHELL "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
Name "Vire ${VERSION}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Vire"
RequestExecutionLevel user
ShowInstDetails show
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Function .onInit
  !if "${TARGET}" == "arm64"
    ${IfNot} ${IsNativeARM64}
      MessageBox MB_ICONSTOP "This installer is for Windows on ARM. Use the x64 installer on this PC." /SD IDOK
      SetErrorLevel 1
      Abort
    ${EndIf}
  !else
    ${IfNot} ${RunningX64}
      MessageBox MB_ICONSTOP "Vire requires 64-bit Windows. Choose the installer for your PC." /SD IDOK
      SetErrorLevel 1
      Abort
    ${EndIf}
  !endif
FunctionEnd

Section "Vire"
  SetRegView 64
  ${If} ${FileExists} "$INSTDIR\vire.exe"
    InitPluginsDir
    SetOutPath "$PLUGINSDIR"
    File "windows-path.ps1"
    nsExec::ExecToLog '"${POWERSHELL}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\windows-path.ps1" -Action Stop -Directory "$INSTDIR"'
    Pop $0
    ${If} $0 S!= "0"
      MessageBox MB_ICONSTOP "Vire could not close its review server. See the installation log." /SD IDOK
      SetErrorLevel 1
      Abort
    ${EndIf}
  ${EndIf}
  SetOutPath "$INSTDIR"
  ClearErrors
  File "${PAYLOAD}/vire.exe"
  ${If} ${Errors}
    MessageBox MB_ICONSTOP "Vire could not replace the installed executable. Close Vire and try again." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  File "${PAYLOAD}/THIRD-PARTY-NOTICES.txt"
  File "windows-path.ps1"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Vire"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  nsExec::ExecToLog '"${POWERSHELL}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\windows-path.ps1" -Action Add -Directory "$INSTDIR"'
  Pop $0
  ${If} $0 S!= "0"
    MessageBox MB_ICONSTOP "Vire could not add itself to PATH. See the installation log." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  DetailPrint "Open a new terminal and run vire --version."
SectionEnd

Section "Uninstall"
  SetRegView 64
  ${If} ${FileExists} "$INSTDIR\vire.exe"
    nsExec::ExecToLog '"${POWERSHELL}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\windows-path.ps1" -Action Stop -Directory "$INSTDIR"'
    Pop $0
    ${If} $0 S!= "0"
      MessageBox MB_ICONSTOP "Vire could not close its review server. See the uninstall log." /SD IDOK
      SetErrorLevel 1
      Abort
    ${EndIf}
  ${EndIf}
  Delete "$INSTDIR\vire.exe"
  ${If} ${FileExists} "$INSTDIR\vire.exe"
    MessageBox MB_ICONSTOP "Vire could not remove the installed executable. Close Vire and try again." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  nsExec::ExecToLog '"${POWERSHELL}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\windows-path.ps1" -Action Remove -Directory "$INSTDIR"'
  Pop $0
  ${If} $0 S!= "0"
    MessageBox MB_ICONSTOP "Vire could not remove its PATH entry. See the uninstall log." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  Delete "$INSTDIR\THIRD-PARTY-NOTICES.txt"
  Delete "$INSTDIR\windows-path.ps1"
  Delete "$INSTDIR\Uninstall.exe"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  RMDir "$INSTDIR"
SectionEnd
