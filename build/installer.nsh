; Wren's steps in the mygo installer (mygo.json windows.installerInclude).
;
; Wren installs for the user; its sensor service, wren-svc, runs as
; LocalSystem from Program Files and needs the PawnIO driver, so it is an
; elevated step of its own: offered on a first install, updated on later
; ones, removed by the uninstaller. PawnIO stays, as other apps share it.

!include "LogicLib.nsh"

!define SVC_KEY "SYSTEM\CurrentControlSet\Services\wren-svc"

!macro KillRunningAppsBody
  Push $0
  Push $1
  StrCpy $0 "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $0 +2
  StrCpy $0 "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $0 0 kill_done
  nsExec::ExecToStack '"$0" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "if (Get-Process -Name Wren,wingo -ErrorAction SilentlyContinue) { exit 2 } else { exit 0 }"'
  Pop $1
  Pop $0
  StrCmp $1 "2" 0 kill_done
  IfSilent kill_exec
  MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "Wren 正在執行中，需要關閉後才能繼續。確定要關閉嗎？" IDOK kill_exec
  Abort
  kill_exec:
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM Wren.exe /IM wingo.exe /T'
  Sleep 500
  StrCpy $0 "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $0 +2
  StrCpy $0 "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  nsExec::ExecToStack '"$0" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "if (Get-Process -Name Wren,wingo -ErrorAction SilentlyContinue) { exit 2 } else { exit 0 }"'
  Pop $1
  Pop $0
  StrCmp $1 "2" 0 kill_done
  ExecShellWait "runas" "$SYSDIR\taskkill.exe" "/F /IM Wren.exe /IM wingo.exe /T" SW_HIDE
  Sleep 500
  kill_done:
  Pop $1
  Pop $0
!macroend

Function KillRunningApps
  !insertmacro KillRunningAppsBody
FunctionEnd

Function un.KillRunningApps
  !insertmacro KillRunningAppsBody
FunctionEnd

!macro customInit
  Call KillRunningApps
!macroend

!macro customUnConfirmLeave
  Call un.KillRunningApps
!macroend

!macro customInstall
  ; Clean up legacy wingo startup/shortcut entries when upgrading to Wren.
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "com.wingo.app"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "com.wingo.app"
  Delete "$SMPROGRAMS\wingo.lnk"
  Delete "$DESKTOP\wingo.lnk"

  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 == ""
    MessageBox MB_YESNO|MB_ICONQUESTION "安裝感測服務？$\r$\n$\r$\nWren 會用它讀取 CPU 溫度與各程序的網路流量。需要系統管理員權限，並會一併安裝 PawnIO 驅動程式。" /SD IDNO IDNO wren_svc_done
  ${EndIf}
  DetailPrint "安裝感測服務…"
  ExecShellWait "runas" "$INSTDIR\bin\wren-svc.exe" "setup" SW_HIDE
  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 == ""
    MessageBox MB_OK|MB_ICONEXCLAMATION "感測服務沒有安裝，CPU 溫度與各程序網路流量會無法顯示。之後可以重新執行安裝程式再試一次。" /SD IDOK
  ${EndIf}
  wren_svc_done:
!macroend

!macro customUnInstall
  ReadRegStr $0 HKLM "${SVC_KEY}" "ImagePath"
  ${If} $0 != ""
    DetailPrint "移除感測服務…"
    ExecShellWait "runas" "$INSTDIR\bin\wren-svc.exe" "uninstall" SW_HIDE
  ${EndIf}
!macroend
