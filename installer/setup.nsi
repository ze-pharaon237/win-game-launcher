; Installeur de NgBlays - Game Launcher (NSIS 3), compilé par make setup dans un conteneur :
;
;   makensis -DVERSION=0.2.0.0 -DEXE=<ngblays-game-launcher.exe> -DICON=<ngblays-game-launcher.ico> -DOUTFILE=<setup.exe> setup.nsi
;
; Installation pour l'utilisateur seul, sans droits d'administrateur. Le dossier est demandé,
; par défaut %LOCALAPPDATA%\Programs\ngblays-game-launcher. L'appli range ses réglages, ses jaquettes et
; son journal à côté de son exe : le dossier choisi doit être accessible en écriture (pas
; Program Files), ce que la page du dossier vérifie.
;
;
; Mise à jour lancée par l'appli (Paramètres > À propos, internal/app/update_windows.go) :
;
;   setup.exe /S /UPDATE [/HIDDEN] /D=<dossier de l'appli>
;
; /UPDATE attend que l'appli se ferme (30 s au plus), ne recrée pas les raccourcis supprimés et
; relance l'appli à la fin (--updated) ; /HIDDEN la relance sans ouvrir sa fenêtre (--hidden).
;
; Désinstallation : l'exe, les raccourcis, le cache de la fenêtre (webview\) et les entrées du
; registre sont supprimés ; les réglages, les jaquettes et les journaux seulement si la case est
; cochée (décochée par défaut, et en désinstallation silencieuse).

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel user

!ifndef VERSION | EXE | ICON | OUTFILE
  !error "Il manque -DVERSION, -DEXE, -DICON ou -DOUTFILE (voir le Makefile)"
!endif

!define APP_NAME "NgBlays - Game Launcher"
; Nom des dossiers et fichiers de l'appli.
!define APP_ID "ngblays-game-launcher"
!define APP_EXE "${APP_ID}.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP_ID}"
; Démarrage avec Windows : valeur écrite par l'appli elle-même (internal/win/autostart_windows.go).
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUN_VALUE "${APP_ID}"
; Noms des premières versions (GameLauncher.exe) : repris puis retirés à la mise à jour.
!define OLD_APP_EXE "GameLauncher.exe"
!define OLD_UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\GameLauncher"
!define OLD_RUN_VALUE "GameLauncher"
; Microsoft Edge WebView2 Runtime : clé de version et programme d'installation de Microsoft.
!define WEBVIEW2_KEY "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define WEBVIEW2_URL "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

!include MUI2.nsh
!include LogicLib.nsh
!include x64.nsh
!include FileFunc.nsh

; Options de la ligne de commande (lues par .onInit).
Var Update ; 1 : mise à jour lancée par l'appli (/UPDATE)
Var Hidden ; 1 : relancer l'appli sans ouvrir sa fenêtre (/HIDDEN)

Name "${APP_NAME}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP_ID}"
; Mise à jour : le dossier proposé est celui de l'installation précédente.
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
BrandingText "${APP_NAME} ${VERSION}"

; VERSION a déjà les 4 nombres demandés par Windows (X.Y.Z.W, W = numéro de build).
VIProductVersion "${VERSION}"
VIFileVersion "${VERSION}"

; ---------- Pages ----------

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_NODESC ; vaut pour l'installation et la désinstallation

; Titre par défaut (« Bienvenue dans le programme d'installation de … ») trop long : coupé à la
; 3e ligne, la page n'en affiche que 2.
!define MUI_WELCOMEPAGE_TITLE "Installation de ${APP_NAME}"
!insertmacro MUI_PAGE_WELCOME

!define MUI_DIRECTORYPAGE_TEXT_TOP "${APP_NAME} range ses réglages, ses jaquettes et son journal dans son dossier : \
  choisis un dossier où tu as les droits d'écriture (pas dans Program Files).$\r$\n$\r$\n\
  Pour mettre à jour ${APP_NAME}, garde le dossier de l'installation précédente : les réglages sont conservés."
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE CheckInstallDir
!insertmacro MUI_PAGE_DIRECTORY

!insertmacro MUI_PAGE_COMPONENTS

!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Lancer ${APP_NAME}"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM

!define MUI_COMPONENTSPAGE_TEXT_TOP "Coche « Réglages, jaquettes et journaux » pour effacer aussi tes réglages \
  (dossiers, jeux renommés ou masqués, favoris), le cache des jaquettes et les journaux. \
  Sinon ils restent dans le dossier, et une réinstallation au même endroit les retrouve."
!insertmacro MUI_UNPAGE_COMPONENTS

!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "French"

VIAddVersionKey /LANG=${LANG_FRENCH} "ProductName" "${APP_NAME}"
VIAddVersionKey /LANG=${LANG_FRENCH} "FileDescription" "Installation de ${APP_NAME}"
VIAddVersionKey /LANG=${LANG_FRENCH} "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=${LANG_FRENCH} "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=${LANG_FRENCH} "LegalCopyright" ""

; ---------- Vérifications ----------

; CheckNotRunning attend que l'appli soit fermée : un exe en cours d'exécution ne peut pas être
; ouvert en écriture. Annuler interrompt l'installation (ou reste sur la page du dossier).
; L'exe des premières versions (OLD_APP_EXE) est vérifié aussi : la mise à jour le supprime.
; Mise à jour lancée par l'appli (/UPDATE) : elle est en train de se fermer, on l'attend d'abord.
!macro WAIT_CLOSED exe label
  ${If} ${FileExists} "$INSTDIR\${exe}"
    StrCpy $R9 0
    ${label}:
    ClearErrors
    FileOpen $0 "$INSTDIR\${exe}" a
    ${If} ${Errors}
      ${If} $Update == 1
      ${AndIf} $R9 < 60
        IntOp $R9 $R9 + 1
        Sleep 500
        Goto ${label}
      ${EndIf}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${APP_NAME} est ouvert. Ferme-le, puis clique sur Réessayer.$\r$\n$\r$\n\
        S'il est caché à côté de l'horloge : clic droit sur son icône, puis Quitter." /SD IDCANCEL IDRETRY ${label}
      Abort
    ${EndIf}
    FileClose $0
  ${EndIf}
!macroend
!macro CHECK_NOT_RUNNING un
Function ${un}CheckNotRunning
  !insertmacro WAIT_CLOSED "${APP_EXE}" retry
  !insertmacro WAIT_CLOSED "${OLD_APP_EXE}" retry_old
FunctionEnd
!macroend
!insertmacro CHECK_NOT_RUNNING ""
!insertmacro CHECK_NOT_RUNNING "un."

; CheckInstallDir : en quittant la page du dossier, vérifie qu'on peut y écrire.
Function CheckInstallDir
  ClearErrors
  CreateDirectory "$INSTDIR"
  FileOpen $0 "$INSTDIR\.write-test" w
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Impossible d'écrire dans ce dossier :$\r$\n$INSTDIR$\r$\n$\r$\n\
      ${APP_NAME} y range ses réglages : choisis un dossier où tu as les droits d'écriture \
      (par exemple dans ton dossier utilisateur, pas dans Program Files)."
    RMDir "$INSTDIR" ; seulement s'il est vide
    Abort
  ${EndIf}
  FileClose $0
  Delete "$INSTDIR\.write-test"
  RMDir "$INSTDIR" ; seulement s'il est vide : recréé à l'installation
  Call CheckNotRunning
FunctionEnd

; CheckWebView2 : l'appli s'affiche avec Microsoft Edge WebView2 Runtime, présent dans
; Windows 11 et les Windows 10 à jour. S'il manque, propose de le télécharger.
Function CheckWebView2
  ReadRegStr $0 HKLM "SOFTWARE\${WEBVIEW2_KEY}" "pv" ; vue 32 bits : WOW6432Node
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\${WEBVIEW2_KEY}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    MessageBox MB_YESNO|MB_ICONINFORMATION "${APP_NAME} a besoin de Microsoft Edge WebView2 Runtime, \
      qui ne semble pas installé sur ce PC.$\r$\n$\r$\n\
      Télécharger maintenant son programme d'installation (Microsoft) ?$\r$\n\
      L'installation de ${APP_NAME} continue dans tous les cas." /SD IDNO IDNO +2
    ExecShell "open" "${WEBVIEW2_URL}"
  ${EndIf}
FunctionEnd

Function .onInit
  ${GetParameters} $R0
  ClearErrors
  ${GetOptions} $R0 "/UPDATE" $R1
  ${IfNot} ${Errors}
    StrCpy $Update 1
  ${EndIf}
  ClearErrors
  ${GetOptions} $R0 "/HIDDEN" $R1
  ${IfNot} ${Errors}
    StrCpy $Hidden 1
  ${EndIf}
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "${APP_NAME} demande Windows 10 ou 11 en 64 bits." /SD IDOK
    Abort
  ${EndIf}
  ; Mise à jour d'une première version : son dossier est enregistré sous l'ancienne clé.
  ReadRegStr $0 HKCU "${UNINST_KEY}" "InstallLocation"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "${OLD_UNINST_KEY}" "InstallLocation"
    ${If} $0 != ""
      StrCpy $INSTDIR $0
    ${EndIf}
  ${EndIf}
  Call CheckWebView2
FunctionEnd

; ---------- Installation ----------

; MigrateOldName : mise à jour par-dessus une première version (GameLauncher.exe). Son exe, ses
; raccourcis (recréés par les sections suivantes s'ils sont cochés) et sa clé de désinstallation
; sont retirés ; le démarrage avec Windows, s'il lançait cet exe-là, passe au nouvel exe.
Function MigrateOldName
  ${If} ${FileExists} "$INSTDIR\${OLD_APP_EXE}"
    Delete "$INSTDIR\${OLD_APP_EXE}"
    Delete "$SMPROGRAMS\${APP_NAME}.lnk"
    Delete "$DESKTOP\${APP_NAME}.lnk"
  ${EndIf}
  ReadRegStr $0 HKCU "${RUN_KEY}" "${OLD_RUN_VALUE}"
  ${If} $0 == '"$INSTDIR\${OLD_APP_EXE}" --autostart'
    WriteRegStr HKCU "${RUN_KEY}" "${RUN_VALUE}" '"$INSTDIR\${APP_EXE}" --autostart'
    DeleteRegValue HKCU "${RUN_KEY}" "${OLD_RUN_VALUE}"
  ${EndIf}
  ReadRegStr $0 HKCU "${OLD_UNINST_KEY}" "InstallLocation"
  ${If} $0 == "$INSTDIR"
    DeleteRegKey HKCU "${OLD_UNINST_KEY}"
  ${EndIf}
FunctionEnd

Section "${APP_NAME}" SecApp
  SectionIn RO
  Call CheckNotRunning ; aussi en installation silencieuse (/S), sans page du dossier
  SetOutPath "$INSTDIR"
  File "/oname=${APP_EXE}" "${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  Call MigrateOldName

  ; Paramètres de Windows > Applications installées.
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/M=${APP_EXE} /S=0K /G=0" $0 $1 $2
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" $0
SectionEnd

; Mise à jour lancée par l'appli : un raccourci supprimé par l'utilisateur n'est pas recréé.
Section "Raccourci dans le menu Démarrer" SecStartMenu
  ${If} $Update != 1
  ${OrIf} ${FileExists} "$SMPROGRAMS\${APP_NAME}.lnk"
    CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  ${EndIf}
SectionEnd

Section "Raccourci sur le Bureau" SecDesktop
  ${If} $Update != 1
  ${OrIf} ${FileExists} "$DESKTOP\${APP_NAME}.lnk"
    CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  ${EndIf}
SectionEnd

; Mise à jour lancée par l'appli : elle revient toute seule, dans l'état où elle était.
Function .onInstSuccess
  ${If} $Update == 1
    ${If} $Hidden == 1
      Exec '"$INSTDIR\${APP_EXE}" --updated --hidden'
    ${Else}
      Exec '"$INSTDIR\${APP_EXE}" --updated'
    ${EndIf}
  ${EndIf}
FunctionEnd

; ---------- Désinstallation ----------

Function un.onInit
  Call un.CheckNotRunning
FunctionEnd

Section "un.${APP_NAME}" SecUnApp
  SectionIn RO
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir /r "$INSTDIR\webview" ; cache de la fenêtre (WebView2), sans réglage de l'utilisateur
  RMDir /r "$INSTDIR\updates" ; nouvelle version téléchargée par l'appli, pas encore installée
  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$DESKTOP\${APP_NAME}.lnk"
  ; Démarrage avec Windows activé dans l'appli : retiré s'il lance cet exe-là.
  ReadRegStr $0 HKCU "${RUN_KEY}" "${RUN_VALUE}"
  ${If} $0 == '"$INSTDIR\${APP_EXE}" --autostart'
    DeleteRegValue HKCU "${RUN_KEY}" "${RUN_VALUE}"
  ${EndIf}
  DeleteRegKey HKCU "${UNINST_KEY}"
SectionEnd

; Fichiers écrits par l'appli à côté de son exe (docs/donnees.md). Un dossier de journal
; choisi ailleurs dans les paramètres n'est pas touché.
Section /o "un.Réglages, jaquettes et journaux" SecUnData
  Delete "$INSTDIR\settings.json"
  Delete "$INSTDIR\settings.json.tmp"
  Delete "$INSTDIR\covers.json"
  Delete "$INSTDIR\details.json"
  Delete "$INSTDIR\details.json.tmp"
  Delete "$INSTDIR\games.json"
  Delete "$INSTDIR\games.json.tmp"
  RMDir /r "$INSTDIR\covers"
  Delete "$INSTDIR\logs\${APP_ID}-*.log"
  RMDir "$INSTDIR\logs" ; seulement s'il est vide
  Delete "$INSTDIR\game-launcher-*.log" ; premières versions : journal à côté de l'exe
SectionEnd

Function un.onUninstSuccess
  RMDir "$INSTDIR" ; seulement s'il est vide : les réglages gardés restent
FunctionEnd
