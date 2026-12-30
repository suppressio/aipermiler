; build/windows/installer.nsi — the AIpermiler Windows installer (#374): one installer
; with components (owner decision 8 on #152, choice B on #374), per user, no admin.
;
;   Core (required)   aipermiler-core.exe and its windowless build in
;                     %LOCALAPPDATA%\Programs\aipermiler-core; registered with
;                     `service install` (the user's Run key, decision on #371) and started.
;   App               the Electron app in %LOCALAPPDATA%\Programs\AIpermiler, shortcuts.
;   Command line      the core's folder in the user's PATH: `aipermiler-core` in a terminal.
;
; electron-builder runs this script instead of its own (nsis.script) and prepends its
; header (OutFile, icons, compression, the plugin and include folders) and defines
; (PRODUCT_NAME, VERSION, APP_64, APP_GUID, UNINSTALL_APP_KEY, PROJECT_DIR…). With a
; custom script it does not build a separate uninstaller: this one writes its own
; (WriteUninstaller), next to the core, which is always installed. The uninstaller has
; components too: unticking the core removes only the app and keeps the core, its
; service and the data. Data and settings are never removed. Silent use: the installer
; takes /S with --no-app and --no-path, the uninstaller /S with --keep-core.
;
; Every running core is stopped with `service stop` (exit 0 and 4 are fine, 5 means it
; is still running) before its binary is replaced or removed: the new core's folder and
; the 0.6.x core bundled inside the app folder.
;
; CI builds this installer on the Dependabot PRs that bump electron-builder (ci.yml),
; so a change in what electron-builder passes to a custom script shows up there.

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "Sections.nsh"
!include "FileFunc.nsh"
!include "WinMessages.nsh"
!include "StrContains.nsh"
!include "nsProcess.nsh"
!include "nsDialogs.nsh"

!define /ifndef INSTALL_REGISTRY_KEY "Software\${APP_GUID}"
!define /ifndef UNINSTALL_REGISTRY_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${UNINSTALL_APP_KEY}"
!define APP_EXE "${PRODUCT_FILENAME}.exe"
!define UNINSTALL_EXE "Uninstall ${PRODUCT_FILENAME}.exe"
!define CORE_DIR_NAME "aipermiler-core"
!define CORE_EXE "aipermiler-core.exe"
; The core 0.6.x bundled inside the app folder (before #373 and #374).
!define OLD_CORE "resources\core\aipermiler.exe"
!define ENV_KEY "Environment"

Name "${PRODUCT_NAME}"
BrandingText "${PRODUCT_NAME} ${VERSION}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\${PRODUCT_FILENAME}"
ShowInstDetails show
ShowUninstDetails show

Var CoreDir
Var OldAppDir
; What to install (the previous choice, the components page, the command-line options) and
; what this run did install, set by the sections themselves. Never section flags: this
; makensis build (electron-builder's NSIS 3.0.4 for Linux) does not get them right at run
; time (#374), so the page is our own and every section checks its Want* (#491).
Var WantApp
Var WantPath
Var AppBox
Var PathBox
Var DidApp
Var DidPath

; ---------------------------------------------------------------------------
; Pages
; ---------------------------------------------------------------------------

!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION RunApp

!insertmacro MUI_PAGE_WELCOME
Page custom ComponentsPage ComponentsPageLeave
!insertmacro MUI_PAGE_INSTFILES
!define MUI_PAGE_CUSTOMFUNCTION_SHOW FinishShow
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES

; English and Italian (nsis.installerLanguages): electron-builder defines this macro.
!insertmacro addLangs

LangString AipPageTitle ${LANG_ENGLISH} "Components"
LangString AipPageTitle ${LANG_ITALIAN} "Componenti"
LangString AipPageSubtitle ${LANG_ENGLISH} "Choose what to install. An unticked component that is already installed is removed."
LangString AipPageSubtitle ${LANG_ITALIAN} "Scegli cosa installare. Un componente già installato a cui togli la spunta viene rimosso."
LangString AipSecCore ${LANG_ENGLISH} "AIpermiler core (service)"
LangString AipSecCore ${LANG_ITALIAN} "Core di AIpermiler (servizio)"
LangString AipSecApp ${LANG_ENGLISH} "AIpermiler app"
LangString AipSecApp ${LANG_ITALIAN} "App AIpermiler"
LangString AipSecPath ${LANG_ENGLISH} "Command line (aipermiler-core in PATH)"
LangString AipSecPath ${LANG_ITALIAN} "Riga di comando (aipermiler-core nel PATH)"
LangString AipDescCore ${LANG_ENGLISH} "Reads your accounts in the background and keeps the history. Starts when you log in, for your user only."
LangString AipDescCore ${LANG_ITALIAN} "Legge i tuoi account in background e conserva lo storico. Parte quando accedi, solo per il tuo utente."
LangString AipDescApp ${LANG_ENGLISH} "The widget, the tray icon and the settings."
LangString AipDescApp ${LANG_ITALIAN} "Il widget, l'icona nell'area di notifica e le impostazioni."
LangString AipDescPath ${LANG_ENGLISH} "Adds the core's folder to your PATH, so aipermiler-core works in a terminal."
LangString AipDescPath ${LANG_ITALIAN} "Aggiunge la cartella del core al tuo PATH, così aipermiler-core funziona in un terminale."
LangString AipUnSecCore ${LANG_ENGLISH} "AIpermiler core and service (and the app; data stays)"
LangString AipUnSecCore ${LANG_ITALIAN} "Core e servizio di AIpermiler (e l'app; i dati restano)"
LangString AipPathTooLong ${LANG_ENGLISH} "Your PATH could not be read or is too long to change safely: add the core's folder to it by hand if you want aipermiler-core in a terminal."
LangString AipPathTooLong ${LANG_ITALIAN} "Non è stato possibile leggere il tuo PATH, oppure è troppo lungo per modificarlo in sicurezza: aggiungi a mano la cartella del core se vuoi aipermiler-core in un terminale."
LangString AipCoreNotRemoved ${LANG_ENGLISH} "The AIpermiler core could not be removed (it may still be running). Its uninstall entry stays: try again later."
LangString AipCoreNotRemoved ${LANG_ITALIAN} "Non è stato possibile rimuovere il core di AIpermiler (forse è ancora in esecuzione). La sua voce di disinstallazione resta: riprova più tardi."
LangString AipCoreStillRunning ${LANG_ENGLISH} "The AIpermiler service did not stop in time. Retry, or cancel the installation."
LangString AipCoreStillRunning ${LANG_ITALIAN} "Il servizio di AIpermiler non si è fermato in tempo. Riprova, oppure annulla l'installazione."
LangString AipAppRunning ${LANG_ENGLISH} "AIpermiler is open. Quit it (also from its tray icon), then Retry."
LangString AipAppRunning ${LANG_ITALIAN} "AIpermiler è aperto. Chiudilo (anche dalla sua icona nell'area di notifica), poi Riprova."
LangString AipServiceNotRegistered ${LANG_ENGLISH} "The AIpermiler service could not be registered for start at login. Run aipermiler-core service install, or use the app's Settings > Service."
LangString AipServiceNotRegistered ${LANG_ITALIAN} "Non è stato possibile registrare il servizio di AIpermiler per l'avvio all'accesso. Esegui aipermiler-core service install, oppure usa Impostazioni > Servizio nell'app."

; ---------------------------------------------------------------------------
; Shared functions (the installer's and the uninstaller's copies)
; ---------------------------------------------------------------------------

; StopCore <path to a core binary>: the planned stop of the core that binary belongs to
; (`service stop`, #286). Exit 0 stopped, 4 not running: fine. 5 still running: ask.
!macro StopCoreFunction un
Function ${un}StopCore
  Exch $R0
  Push $R1
  ${If} ${FileExists} "$R0"
    retry:
    DetailPrint "service stop: $R0"
    nsExec::ExecToLog '"$R0" service stop --json'
    Pop $R1
    ${If} $R1 == 5
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AipCoreStillRunning)" /SD IDCANCEL IDRETRY retry
      Abort
    ${EndIf}
  ${EndIf}
  Pop $R1
  Pop $R0
FunctionEnd
!macroend
!insertmacro StopCoreFunction ""
!insertmacro StopCoreFunction "un."

; WaitAppClosed: the app's files are locked while it runs.
!macro WaitAppClosedFunction un
Function ${un}WaitAppClosed
  Push $R0
  ; Any session's AIpermiler.exe counts (nsProcess sees them all): on a shared PC
  ; another user's open app also asks to wait.
  check:
  ${nsProcess::FindProcess} "${APP_EXE}" $R0
  ${If} $R0 == 0
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AipAppRunning)" /SD IDCANCEL IDRETRY check
    ${nsProcess::Unload}
    Abort
  ${EndIf}
  ${nsProcess::Unload}
  Pop $R0
FunctionEnd
!macroend
!insertmacro WaitAppClosedFunction ""
!insertmacro WaitAppClosedFunction "un."

; RemoveDir <folder>: RMDir /r, tried again for a moment: a folder just emptied can stay
; held for an instant (search indexer, antivirus), seen as an empty folder left behind.
!macro RemoveDirFunction un
Function ${un}RemoveDir
  Exch $R0
  Push $R1
  SetOutPath "$TEMP"
  StrCpy $R1 0
  ${Do}
    RMDir /r "$R0"
    ${IfNot} ${FileExists} "$R0\*.*"
      ${Break}
    ${EndIf}
    IntOp $R1 $R1 + 1
    ${If} $R1 >= 10
      ${Break}
    ${EndIf}
    Sleep 500
  ${Loop}
  Pop $R1
  Pop $R0
FunctionEnd
!macroend
!insertmacro RemoveDirFunction ""
!insertmacro RemoveDirFunction "un."

; RemoveFromPath <folder>: drops every PATH entry equal to the folder (case-insensitive,
; as Windows paths; with or without a trailing backslash) from the user's PATH
; (HKCU\Environment), keeping the others in order. Uses $0 as scratch.
!macro RemoveFromPathFunction un
Function ${un}RemoveFromPath
  Exch $R0
  Push $R1
  Push $R2
  Push $R3
  Push $R4
  Push $R5
  ReadRegStr $R1 HKCU "${ENV_KEY}" "Path"
  StrCpy $R2 ""
  StrCpy $R3 ""
  StrLen $R4 $R1
  StrCpy $R5 0
  next:
    ${If} $R5 < $R4
      StrCpy $0 $R1 1 $R5
      IntOp $R5 $R5 + 1
      ${If} $0 != ";"
        StrCpy $R3 "$R3$0"
        Goto next
      ${EndIf}
    ${EndIf}
    ; End of an entry: keep it unless it is the folder (or empty).
    ${If} $R3 != ""
    ${AndIf} $R3 != $R0
    ${AndIf} $R3 != "$R0\"
      ${If} $R2 == ""
        StrCpy $R2 $R3
      ${Else}
        StrCpy $R2 "$R2;$R3"
      ${EndIf}
    ${EndIf}
    StrCpy $R3 ""
    ${If} $R5 < $R4
      Goto next
    ${EndIf}
  ${If} $R2 != $R1
    WriteRegExpandStr HKCU "${ENV_KEY}" "Path" "$R2"
    SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment" /TIMEOUT=5000
  ${EndIf}
  Pop $R5
  Pop $R4
  Pop $R3
  Pop $R2
  Pop $R1
  Pop $R0
FunctionEnd
!macroend
!insertmacro RemoveFromPathFunction ""
!insertmacro RemoveFromPathFunction "un."

; ---------------------------------------------------------------------------
; Installer
; ---------------------------------------------------------------------------


; The core first: it stops every running core (the 0.6.x one runs from the old app
; folder, which the app section replaces).
Section "$(AipSecCore)" SEC_CORE
  SectionIn RO
  ; The 0.6.x core first: its file is aipermiler.exe, the app's name, so while it runs
  ; the open-app check below would take it for the app (seen on the VM).
  ${If} $OldAppDir != ""
    Push "$OldAppDir\${OLD_CORE}"
    Call StopCore
  ${EndIf}
  ; Then the app, before the current core is touched: a cancelled wait leaves it
  ; running as it was.
  Call WaitAppClosed
  ; Again, in case the closed 0.6.x app had started its core in the meantime.
  ${If} $OldAppDir != ""
    Push "$OldAppDir\${OLD_CORE}"
    Call StopCore
  ${EndIf}
  Push "$CoreDir\${CORE_EXE}"
  Call StopCore
  SetOutPath "$CoreDir"
  File "${PROJECT_DIR}\core-bin\aipermiler-core.exe"
  File "${PROJECT_DIR}\core-bin\aipermiler-core-service.exe"
  WriteUninstaller "$CoreDir\${UNINSTALL_EXE}"
SectionEnd

Section "!$(AipSecApp)" SEC_APP
  ${If} $WantApp != 1
    Return
  ${EndIf}
  StrCpy $DidApp 1
  ; 0.6.x was installed by electron-builder's own installer: its uninstaller removes
  ; it (and its uninstall entry) and keeps the app data, as on an update.
  ${If} $OldAppDir != ""
  ${AndIf} ${FileExists} "$OldAppDir\${UNINSTALL_EXE}"
    ReadRegStr $0 HKCU "${INSTALL_REGISTRY_KEY}" Components
    ${If} $0 == ""
      DetailPrint "Removing the previous version in $OldAppDir"
      ExecWait '"$OldAppDir\${UNINSTALL_EXE}" /S --updated --keep-shortcuts _?=$OldAppDir'
      Delete "$OldAppDir\${UNINSTALL_EXE}"
    ${EndIf}
  ${EndIf}
  ; A clean folder: no file of the previous version stays behind. Only a folder that
  ; holds the app is emptied (never whatever folder /D named).
  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"
    Push "$INSTDIR"
    Call RemoveDir
  ${EndIf}
  SetOutPath "$INSTDIR"
  SetCompress off
  File "/oname=$PLUGINSDIR\app-64.7z" "${APP_64}"
  SetCompress auto
  Nsis7z::Extract "$PLUGINSDIR\app-64.7z"
  Delete "$PLUGINSDIR\app-64.7z"
  CreateShortCut "$SMPROGRAMS\${PRODUCT_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  WinShell::SetLnkAUMI "$SMPROGRAMS\${PRODUCT_NAME}.lnk" "${APP_ID}"
  CreateShortCut "$DESKTOP\${PRODUCT_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  WinShell::SetLnkAUMI "$DESKTOP\${PRODUCT_NAME}.lnk" "${APP_ID}"
SectionEnd

Section "$(AipSecPath)" SEC_PATH
  ${If} $WantPath != 1
    Return
  ${EndIf}
  StrCpy $DidPath 1
  ; ReadRegStr fails both on a missing value and on one longer than NSIS's string
  ; limit (NSIS_MAX_STRLEN, 8192): only a missing one may be written from scratch, and
  ; nothing is written that would not fit, so the user's PATH is never cut or lost.
  ClearErrors
  ReadRegStr $0 HKCU "${ENV_KEY}" "Path"
  ${If} ${Errors}
    StrCpy $2 0
    ${Do}
      EnumRegValue $3 HKCU "${ENV_KEY}" $2
      ${If} $3 == ""
        ${Break}
      ${EndIf}
      ${If} $3 == "Path"
        DetailPrint "PATH not changed: it could not be read"
        MessageBox MB_OK|MB_ICONINFORMATION "$(AipPathTooLong)" /SD IDOK
        StrCpy $DidPath 0
        Return
      ${EndIf}
      IntOp $2 $2 + 1
    ${Loop}
  ${EndIf}
  ${StrContains} $1 ";$CoreDir;" ";$0;"
  ${If} $1 == ""
    ; Lengths added, not measured on the joined string: NSIS cuts every string at
    ; NSIS_MAX_STRLEN - 1, so the joined one could never reach the limit.
    StrLen $2 $0
    StrLen $3 $CoreDir
    IntOp $2 $2 + $3
    IntOp $2 $2 + 1
    ${If} $2 >= ${NSIS_MAX_STRLEN}
      DetailPrint "PATH not changed: it would be too long"
      MessageBox MB_OK|MB_ICONINFORMATION "$(AipPathTooLong)" /SD IDOK
      StrCpy $DidPath 0
      Return
    ${EndIf}
    ${If} $0 == ""
      WriteRegExpandStr HKCU "${ENV_KEY}" "Path" "$CoreDir"
    ${Else}
      WriteRegExpandStr HKCU "${ENV_KEY}" "Path" "$0;$CoreDir"
    ${EndIf}
    SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment" /TIMEOUT=5000
  ${EndIf}
SectionEnd

; Unticked components go away, then the uninstall entry, then the service starts.
Section "-post"
  StrCpy $1 "core"
  ${If} $DidApp == 1
    StrCpy $1 "$1,app"
    WriteRegStr HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation "$INSTDIR"
  ${ElseIf} ${FileExists} "$INSTDIR\${APP_EXE}"
    Delete "$SMPROGRAMS\${PRODUCT_NAME}.lnk"
    Delete "$DESKTOP\${PRODUCT_NAME}.lnk"
    Push "$INSTDIR"
    Call RemoveDir
    DeleteRegValue HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
  ${Else}
    DeleteRegValue HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
  ${EndIf}
  ${If} $DidPath == 1
    StrCpy $1 "$1,path"
  ${Else}
    Push "$CoreDir"
    Call RemoveFromPath
  ${EndIf}
  WriteRegStr HKCU "${INSTALL_REGISTRY_KEY}" Components "$1"
  WriteRegStr HKCU "${INSTALL_REGISTRY_KEY}" CoreLocation "$CoreDir"

  !ifdef UNINSTALL_REGISTRY_KEY_2
    DeleteRegKey HKCU "${UNINSTALL_REGISTRY_KEY_2}"
  !endif
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" DisplayName "${PRODUCT_NAME}"
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" DisplayVersion "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" Publisher "${COMPANY_NAME}"
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" InstallLocation "$CoreDir"
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" UninstallString '"$CoreDir\${UNINSTALL_EXE}"'
  WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" QuietUninstallString '"$CoreDir\${UNINSTALL_EXE}" /S'
  ${If} $DidApp == 1
    WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" DisplayIcon "$INSTDIR\${APP_EXE},0"
  ${Else}
    WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" DisplayIcon "$CoreDir\${CORE_EXE},0"
  ${EndIf}
  WriteRegDWORD HKCU "${UNINSTALL_REGISTRY_KEY}" NoModify 1
  WriteRegDWORD HKCU "${UNINSTALL_REGISTRY_KEY}" NoRepair 1

  ; Register and start the service for this user (the Run key, #371). A failure does
  ; not fail the installation: the app's Settings > Service can do it later.
  ; From the core's folder: the core started now must not inherit the app's as its
  ; working directory (that folder could then not be removed while the core runs).
  SetOutPath "$CoreDir"
  nsExec::ExecToLog '"$CoreDir\${CORE_EXE}" service install --json'
  Pop $0
  ${If} $0 != 0
    DetailPrint "service install: exit $0"
    MessageBox MB_OK|MB_ICONINFORMATION "$(AipServiceNotRegistered)" /SD IDOK
  ${EndIf}
SectionEnd

; The components, ticked as WantApp and WantPath say; the core is always installed.
Function ComponentsPage
  !insertmacro MUI_HEADER_TEXT "$(AipPageTitle)" "$(AipPageSubtitle)"
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}
  ${NSD_CreateCheckbox} 0 0 100% 12u "$(AipSecCore)"
  Pop $0
  ${NSD_Check} $0
  EnableWindow $0 0
  ${NSD_CreateLabel} 12u 13u 95% 20u "$(AipDescCore)"
  Pop $0
  ${NSD_CreateCheckbox} 0 42u 100% 12u "$(AipSecApp)"
  Pop $AppBox
  ${If} $WantApp == 1
    ${NSD_Check} $AppBox
  ${EndIf}
  ${NSD_CreateLabel} 12u 55u 95% 20u "$(AipDescApp)"
  Pop $0
  ${NSD_CreateCheckbox} 0 84u 100% 12u "$(AipSecPath)"
  Pop $PathBox
  ${If} $WantPath == 1
    ${NSD_Check} $PathBox
  ${EndIf}
  ${NSD_CreateLabel} 12u 97u 95% 20u "$(AipDescPath)"
  Pop $0
  nsDialogs::Show
FunctionEnd

Function ComponentsPageLeave
  ${NSD_GetState} $AppBox $WantApp
  ${NSD_GetState} $PathBox $WantPath
FunctionEnd

Function .onInit
  SetShellVarContext current
  StrCpy $CoreDir "$LOCALAPPDATA\Programs\${CORE_DIR_NAME}"
  ; The app's previous folder: 0.6.x (electron-builder's installer) or ours.
  ReadRegStr $OldAppDir HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
  ; The components of the previous install (#491): one of core, core,app, core,path,
  ; core,app,path (written by -post and by the uninstaller), empty on a first install.
  StrCpy $WantApp 1
  StrCpy $WantPath 1
  ReadRegStr $0 HKCU "${INSTALL_REGISTRY_KEY}" Components
  ${If} $0 == "core"
  ${OrIf} $0 == "core,path"
    StrCpy $WantApp 0
  ${EndIf}
  ${If} $0 == "core"
  ${OrIf} $0 == "core,app"
    StrCpy $WantPath 0
  ${EndIf}
  ; Command line, for silent installs (/S): --no-app, --no-path.
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "--no-app" $1
  ${IfNot} ${Errors}
    StrCpy $WantApp 0
  ${EndIf}
  ClearErrors
  ${GetOptions} $0 "--no-path" $1
  ${IfNot} ${Errors}
    StrCpy $WantPath 0
  ${EndIf}
FunctionEnd

; "Run AIpermiler" on the last page only when the app was installed.
Function FinishShow
  ${If} $DidApp != 1
    SendMessage $mui.FinishPage.Run ${BM_SETCHECK} ${BST_UNCHECKED} 0
    ShowWindow $mui.FinishPage.Run ${SW_HIDE}
  ${EndIf}
FunctionEnd

Function RunApp
  ${If} $DidApp == 1
    Exec '"$INSTDIR\${APP_EXE}"'
  ${EndIf}
FunctionEnd

; ---------------------------------------------------------------------------
; Uninstaller (in the core's folder: $INSTDIR is that folder here)
; ---------------------------------------------------------------------------

Var UnAppDir
Var KeepCore
Var DidCore


!macro RemoveAppMacro
  ${If} $UnAppDir != ""
    Call un.WaitAppClosed
    Delete "$SMPROGRAMS\${PRODUCT_NAME}.lnk"
    Delete "$DESKTOP\${PRODUCT_NAME}.lnk"
    Push "$UnAppDir"
    Call un.RemoveDir
    DeleteRegValue HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
    StrCpy $UnAppDir ""
  ${EndIf}
!macroend

Section "un.$(AipSecApp)" UNSEC_APP
  !insertmacro RemoveAppMacro
SectionEnd

; Unticked: only the app goes, the core keeps running with its data.
Section "un.$(AipUnSecCore)" UNSEC_CORE
  ${If} $KeepCore == 1
    Return
  ${EndIf}
  ; The app does not work without the core: it goes too, even if unticked (left
  ; behind it would have no core and no uninstall entry).
  !insertmacro RemoveAppMacro
  ; The planned stop and the Run key gone (exit 6: nothing registered, fine).
  nsExec::ExecToLog '"$CoreDir\${CORE_EXE}" service uninstall --json'
  Pop $0
  ${If} $0 != 0
  ${AndIf} $0 != 6
    DetailPrint "service uninstall: exit $0"
    Push "$CoreDir\${CORE_EXE}"
    Call un.StopCore
  ${EndIf}
  Push "$CoreDir"
  Call un.RemoveFromPath
  Push "$CoreDir"
  Call un.RemoveDir
  ; Gone: the uninstall entry can go too. Still there (a core that would not stop):
  ; the entry stays, so the user can try again.
  ${If} ${FileExists} "$CoreDir\${CORE_EXE}"
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(AipCoreNotRemoved)" /SD IDOK
  ${Else}
    StrCpy $DidCore 1
  ${EndIf}
SectionEnd

Function un.onInit
  SetShellVarContext current
  StrCpy $CoreDir "$INSTDIR"
  ReadRegStr $UnAppDir HKCU "${INSTALL_REGISTRY_KEY}" InstallLocation
  ; No app installed: its component has nothing to do.
  ${If} $UnAppDir == ""
  ${OrIfNot} ${FileExists} "$UnAppDir\${APP_EXE}"
    StrCpy $UnAppDir ""
  ${EndIf}
  ; Command line, for silent uninstalls (/S): --keep-core removes the app only.
  StrCpy $KeepCore 0
  ${un.GetParameters} $0
  ClearErrors
  ${un.GetOptions} $0 "--keep-core" $1
  ${IfNot} ${Errors}
    StrCpy $KeepCore 1
  ${EndIf}
FunctionEnd

Section "-un.post"
  ${If} $DidCore == 1
    DeleteRegKey HKCU "${UNINSTALL_REGISTRY_KEY}"
    DeleteRegKey HKCU "${INSTALL_REGISTRY_KEY}"
  ${Else}
    ; The core stays: so does its uninstall entry, now without the app.
    ; Without the app, and the PATH entry as it was.
    ; Components is one of core, core,app, core,path, core,app,path (written by -post).
    ReadRegStr $0 HKCU "${INSTALL_REGISTRY_KEY}" Components
    ${If} $0 == "core,app,path"
    ${OrIf} $0 == "core,path"
      WriteRegStr HKCU "${INSTALL_REGISTRY_KEY}" Components "core,path"
    ${Else}
      WriteRegStr HKCU "${INSTALL_REGISTRY_KEY}" Components "core"
    ${EndIf}
    WriteRegStr HKCU "${UNINSTALL_REGISTRY_KEY}" DisplayIcon "$CoreDir\${CORE_EXE},0"
  ${EndIf}
SectionEnd
