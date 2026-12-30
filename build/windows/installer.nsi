; The Windows installer. scripts/build makes it with:
;   makensis -DVERSION=1.0.0 -DFILES=<folder> -DWEBVIEW2=<bootstrapper> -DOUTPUT=<file> installer.nsi
;
; It installs for everyone, in Program Files. The AI that works on this computer uses the
; account of the user, and must not be able to replace the app or jentera-admin.exe, which
; asks for administrator rights.
Unicode true
!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include x64.nsh

!define APP "Jentera"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"

Name "${APP}"
OutFile "${OUTPUT}"
InstallDir "$PROGRAMFILES64\${APP}"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
ManifestDPIAware true
BrandingText "${APP} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "Pemasang ${APP}"
VIAddVersionKey "CompanyName" "${APP}"
VIAddVersionKey "LegalCopyright" ""

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Pasang Jentera"
!define MUI_WELCOMEPAGE_TEXT "Jentera dipasang untuk semua akun di komputer ini. Workspace, login, dan izin yang sudah kamu atur tidak berubah.$\r$\n$\r$\nKalau Jentera sedang terbuka, keluar dulu lewat ikonnya di tray.$\r$\n$\r$\nKlik Pasang untuk mulai."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Buka Jentera"
!define MUI_FINISHPAGE_RUN_FUNCTION open
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Indonesian"

; The installer runs as administrator, and the app must not: Explorer starts it as the user.
Function open
	Exec '"$WINDIR\explorer.exe" "$INSTDIR\Jentera.exe"'
FunctionEnd

; Windows does not let anyone write to a program that is running.
!macro waitUntilClosed
	${If} ${FileExists} "$INSTDIR\Jentera.exe"
		${Do}
			ClearErrors
			FileOpen $0 "$INSTDIR\Jentera.exe" a
			${IfNot} ${Errors}
				FileClose $0
				${Break}
			${EndIf}
			${If} ${Silent}
				SetErrorLevel 2
				Abort
			${EndIf}
			MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Jentera sedang berjalan. Klik kanan ikonnya di tray, pilih Keluar dari aplikasi, lalu klik tombol coba lagi di sini." IDRETRY +2
			Abort
		${Loop}
	${EndIf}
!macroend

Function .onInit
	${IfNot} ${RunningX64}
		MessageBox MB_OK|MB_ICONSTOP "Jentera butuh Windows 64-bit." /SD IDOK
		Abort
	${EndIf}
	SetRegView 64
	SetShellVarContext all
FunctionEnd

Function un.onInit
	SetRegView 64
	SetShellVarContext all
FunctionEnd

Section
	!insertmacro waitUntilClosed

	; The part of Windows that shows the app. Windows 11 has it, and most of Windows 10.
	SetRegView 32
	ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
	SetRegView 64
	${If} $0 == ""
	${OrIf} $0 == "0.0.0.0"
		DetailPrint "Mengunduh WebView2 dari Microsoft"
		InitPluginsDir
		File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW2}"
		ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install' $1
		${If} $1 <> 0
			MessageBox MB_OK|MB_ICONEXCLAMATION "WebView2 dari Microsoft gagal dipasang (kode $1). Jentera membutuhkannya. Cek internetmu, lalu jalankan pemasang ini lagi." /SD IDOK
		${EndIf}
	${EndIf}

	SetOutPath "$INSTDIR"
	File "${FILES}\Jentera.exe"
	File "${FILES}\jentera-admin.exe"
	WriteUninstaller "$INSTDIR\Hapus Jentera.exe"
	CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\Jentera.exe"
	CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\Jentera.exe"

	WriteRegStr HKLM "${UNINSTALL}" "DisplayName" "${APP}"
	WriteRegStr HKLM "${UNINSTALL}" "DisplayVersion" "${VERSION}"
	WriteRegStr HKLM "${UNINSTALL}" "DisplayIcon" "$INSTDIR\Jentera.exe"
	WriteRegStr HKLM "${UNINSTALL}" "Publisher" "${APP}"
	WriteRegStr HKLM "${UNINSTALL}" "InstallLocation" "$INSTDIR"
	WriteRegStr HKLM "${UNINSTALL}" "UninstallString" '"$INSTDIR\Hapus Jentera.exe"'
	WriteRegStr HKLM "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\Hapus Jentera.exe" /S'
	WriteRegDWORD HKLM "${UNINSTALL}" "NoModify" 1
	WriteRegDWORD HKLM "${UNINSTALL}" "NoRepair" 1
	${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
	WriteRegDWORD HKLM "${UNINSTALL}" "EstimatedSize" $0
SectionEnd

; The data of the user stays, so installing again goes on where they were.
Section "Uninstall"
	!insertmacro waitUntilClosed
	Delete "$INSTDIR\Jentera.exe"
	Delete "$INSTDIR\jentera-admin.exe"
	Delete "$INSTDIR\Hapus Jentera.exe"
	RMDir "$INSTDIR"
	Delete "$SMPROGRAMS\${APP}.lnk"
	Delete "$DESKTOP\${APP}.lnk"
	DeleteRegKey HKLM "${UNINSTALL}"
	; What the app sets when it starts with the computer.
	DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APP}"
SectionEnd
