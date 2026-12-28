; Installs OpenPST for the current user, without administrator rights.
; makensis -DVERSION=1.2.0 installer.nsi
Unicode true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "WinVer.nsh"
!include "x64.nsh"

!define NAME "OpenPST"
!define EXE "OpenPST.exe"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\${NAME}"
!define CAPABILITIES "Software\${NAME}\Capabilities"
!define PROGID "OpenPST.Email"

Name "${NAME}"
OutFile "..\..\bin\OpenPST_${VERSION}_x64-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${UNINSTALL}" "InstallLocation"
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "FileDescription" "${NAME} installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright 2026 Manav Mehta. MIT licence."

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!insertmacro MUI_PAGE_LICENSE "..\..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; Stops when OpenPST is running, because its files can't be replaced then.
!macro CheckRunning
  retry:
  ClearErrors
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    FileOpen $0 "$INSTDIR\${EXE}" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Close OpenPST first, then try again." /SD IDCANCEL IDRETRY retry
      SetErrorLevel 2
      Abort
    ${EndIf}
    FileClose $0
  ${EndIf}
!macroend

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin11}
    MessageBox MB_OK|MB_ICONSTOP "OpenPST needs Windows 11, 64-bit." /SD IDOK
    SetErrorLevel 3
    Abort
  ${EndIf}
FunctionEnd

Section "OpenPST" SectionApp
  SectionIn RO
  !insertmacro CheckRunning
  SetOutPath "$INSTDIR"
  File "..\..\bin\${EXE}"
  File "..\..\bin\openpst-export.exe"
  File "..\..\LICENSE"
  File "..\..\THIRD_PARTY_NOTICES.txt"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${EXE}"

  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "${NAME}"
  WriteRegStr HKCU "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL}" "EstimatedSize" $0
SectionEnd

Section "Desktop shortcut" SectionDesktop
  CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\${EXE}"
SectionEnd

; Adds OpenPST to "Open with" and to the Default apps page. Windows lets only the user choose the
; default, so files that open in another app now keep doing so.
Section "Offer OpenPST for MSG and EML files" SectionFiles
  WriteRegStr HKCU "Software\Classes\${PROGID}" "" "Email message"
  WriteRegStr HKCU "Software\Classes\${PROGID}\DefaultIcon" "" "$INSTDIR\${EXE},0"
  WriteRegStr HKCU "Software\Classes\${PROGID}\shell\open\command" "" '"$INSTDIR\${EXE}" "%1"'
  WriteRegStr HKCU "Software\Classes\.msg\OpenWithProgids" "${PROGID}" ""
  WriteRegStr HKCU "Software\Classes\.eml\OpenWithProgids" "${PROGID}" ""
  WriteRegStr HKCU "${CAPABILITIES}" "ApplicationName" "${NAME}"
  WriteRegStr HKCU "${CAPABILITIES}" "ApplicationDescription" "Search and read Outlook PST and OST files without Outlook"
  WriteRegStr HKCU "${CAPABILITIES}\FileAssociations" ".msg" "${PROGID}"
  WriteRegStr HKCU "${CAPABILITIES}\FileAssociations" ".eml" "${PROGID}"
  WriteRegStr HKCU "Software\RegisteredApplications" "${NAME}" "${CAPABILITIES}"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SectionApp} "The OpenPST app."
  !insertmacro MUI_DESCRIPTION_TEXT ${SectionDesktop} "A shortcut on the desktop."
  !insertmacro MUI_DESCRIPTION_TEXT ${SectionFiles} "Lists OpenPST under Open with for single email files. Your default app stays the same."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; Comes before the app is deleted, because only the app knows where the user keeps the index.
Section "un.Search index and settings" UnsectionData
  !insertmacro CheckRunning
  ClearErrors
  ExecWait '"$INSTDIR\${EXE}" --delete-index' $0
  ${If} ${Errors}
  ${OrIf} $0 <> 0
    MessageBox MB_OK|MB_ICONEXCLAMATION "The search index could not be deleted. It holds text from your emails, so delete openpst-index.db yourself. Its folder is named after indexDir in this file:$\r$\n$\r$\n$APPDATA\${NAME}\settings.json" /SD IDOK
    SetErrorLevel 4
  ${Else}
    Delete "$APPDATA\${NAME}\settings.json"
    RMDir "$APPDATA\${NAME}"
  ${EndIf}
  RMDir "$INSTDIR\index"
SectionEnd

Section "un.OpenPST" UnsectionApp
  SectionIn RO
  !insertmacro CheckRunning
  ; Only files this installer made are deleted, in case the folder holds anything else.
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\openpst-export.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$DESKTOP\${NAME}.lnk"
  RMDir /r "$LOCALAPPDATA\${NAME}\webview"
  RMDir "$LOCALAPPDATA\${NAME}"
  DeleteRegKey HKCU "${UNINSTALL}"
  DeleteRegKey HKCU "Software\Classes\${PROGID}"
  DeleteRegValue HKCU "Software\Classes\.msg\OpenWithProgids" "${PROGID}"
  DeleteRegValue HKCU "Software\Classes\.eml\OpenWithProgids" "${PROGID}"
  DeleteRegValue HKCU "Software\RegisteredApplications" "${NAME}"
  DeleteRegKey HKCU "Software\${NAME}"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
SectionEnd

!insertmacro MUI_UNFUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${UnsectionApp} "Removes the app. Your PST, OST, MSG and EML files are never touched."
  !insertmacro MUI_DESCRIPTION_TEXT ${UnsectionData} "The index holds text from your emails. Clear this to keep it for the next time you install OpenPST."
!insertmacro MUI_UNFUNCTION_DESCRIPTION_END
