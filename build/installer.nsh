; wingo's steps in the mygo installer (mygo.json windows.installerInclude).
;
; wingo installs for the user; its sensor service, wingo-svc, runs as
; LocalSystem from Program Files and needs the PawnIO driver, so it is an
; elevated step of its own: offered on a first install, updated on later
; ones, removed by the uninstaller. PawnIO stays, as other apps share it.

!include "LogicLib.nsh"

!define SVC_KEY "SYSTEM\CurrentControlSet\Services\wingo-svc"

!macro customInstall
  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 == ""
    MessageBox MB_YESNO|MB_ICONQUESTION "安裝感測服務？$\r$\n$\r$\nwingo 會用它讀取 CPU 溫度與各程序的網路流量。需要系統管理員權限，並會一併安裝 PawnIO 驅動程式。" /SD IDNO IDNO wingo_svc_done
  ${EndIf}
  DetailPrint "安裝感測服務…"
  ExecShellWait "runas" "$INSTDIR\bin\wingo-svc.exe" "setup" SW_HIDE
  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 == ""
    MessageBox MB_OK|MB_ICONEXCLAMATION "感測服務沒有安裝，CPU 溫度與各程序網路流量會無法顯示。之後可以重新執行安裝程式再試一次。" /SD IDOK
  ${EndIf}
  wingo_svc_done:
!macroend

!macro customUnInstall
  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 != ""
    DetailPrint "移除感測服務…"
    ExecShellWait "runas" "$INSTDIR\bin\wingo-svc.exe" "uninstall" SW_HIDE
  ${EndIf}
!macroend
