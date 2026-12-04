; Godownloader Windows installer. Built by build.sh: makensis -DVERSION= -DSRC= -DICON= -DOUT= installer.nsi
; Per-user install (no admin prompt) so the bundled yt-dlp can update itself.
Unicode true
!include "MUI2.nsh"

Name "Godownloader"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\Godownloader"
RequestExecutionLevel user
SetCompressor /SOLID lzma
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\Godownloader"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_FINISHPAGE_RUN "$INSTDIR\godownloader.exe"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\README.txt"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  ; stop a running copy and its yt-dlp children (/T) so their files can be replaced
  nsExec::Exec 'taskkill /F /T /IM godownloader.exe'
  SetOutPath "$INSTDIR"
  File /r "${SRC}\*"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Godownloader.lnk" "$INSTDIR\godownloader.exe" "" "$INSTDIR\icon.ico"
  CreateShortcut "$DESKTOP\Godownloader.lnk" "$INSTDIR\godownloader.exe" "" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "${UNINST}" "DisplayName" "Godownloader"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "Publisher" "Godownloader"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /F /T /IM godownloader.exe'
  Delete "$SMPROGRAMS\Godownloader.lnk"
  Delete "$DESKTOP\Godownloader.lnk"
  RMDir /r "$INSTDIR"
  RMDir /r "$LOCALAPPDATA\Godownloader"
  DeleteRegKey HKCU "${UNINST}"
SectionEnd
