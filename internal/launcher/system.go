package launcher

// systemItem is a built-in entry: Control Panel applets, consoles, settings
// pages and power commands, findable by their Chinese name, their English
// name and the command itself.
type systemItem struct {
	name    string   // shown
	aliases []string // also matched
	run     string   // command line, or a power: action
	icon    string   // file whose icon to show
}

var systemItems = []systemItem{
	{"控制台", []string{"Control Panel", "control"}, "control", "control.exe"},
	{"網路連線", []string{"Network Connections", "ncpa.cpl", "ncpa"}, "ncpa.cpl", "ncpa.cpl"},
	{"程式和功能", []string{"Programs and Features", "appwiz.cpl", "appwiz", "uninstall"}, "appwiz.cpl", "appwiz.cpl"},
	{"系統內容", []string{"System Properties", "sysdm.cpl", "sysdm"}, "sysdm.cpl", "sysdm.cpl"},
	{"環境變數", []string{"Environment Variables", "env", "path"}, "rundll32.exe sysdm.cpl,EditEnvironmentVariables", "sysdm.cpl"},
	{"電源選項", []string{"Power Options", "powercfg.cpl"}, "powercfg.cpl", "powercfg.cpl"},
	{"聲音", []string{"Sound", "mmsys.cpl"}, "mmsys.cpl", "mmsys.cpl"},
	{"滑鼠", []string{"Mouse", "main.cpl"}, "main.cpl", "main.cpl"},
	{"網際網路選項", []string{"Internet Options", "inetcpl.cpl"}, "inetcpl.cpl", "inetcpl.cpl"},
	{"Windows 防火牆", []string{"Firewall", "firewall.cpl", "wf.msc"}, "firewall.cpl", "firewall.cpl"},
	{"地區", []string{"Region", "intl.cpl"}, "intl.cpl", "intl.cpl"},
	{"裝置管理員", []string{"Device Manager", "devmgmt.msc", "devmgmt"}, "devmgmt.msc", "devmgmt.msc"},
	{"磁碟管理", []string{"Disk Management", "diskmgmt.msc", "diskmgmt"}, "diskmgmt.msc", "diskmgmt.msc"},
	{"服務", []string{"Services", "services.msc"}, "services.msc", "services.msc"},
	{"電腦管理", []string{"Computer Management", "compmgmt.msc", "compmgmt"}, "compmgmt.msc", "compmgmt.msc"},
	{"事件檢視器", []string{"Event Viewer", "eventvwr.msc", "eventvwr"}, "eventvwr.msc", "eventvwr.msc"},
	{"工作排程器", []string{"Task Scheduler", "taskschd.msc", "taskschd"}, "taskschd.msc", "taskschd.msc"},
	{"本機群組原則編輯器", []string{"Group Policy", "gpedit.msc", "gpedit"}, "gpedit.msc", "gpedit.msc"},
	{"本機使用者和群組", []string{"Local Users and Groups", "lusrmgr.msc"}, "lusrmgr.msc", "lusrmgr.msc"},
	{"工作管理員", []string{"Task Manager", "taskmgr"}, "taskmgr.exe", "taskmgr.exe"},
	{"資源監視器", []string{"Resource Monitor", "resmon"}, "resmon.exe", "resmon.exe"},
	{"登錄編輯程式", []string{"Registry Editor", "regedit"}, "regedit.exe", "regedit.exe"},
	{"系統資訊", []string{"System Information", "msinfo32"}, "msinfo32.exe", "msinfo32.exe"},
	{"系統設定", []string{"System Configuration", "msconfig"}, "msconfig.exe", "msconfig.exe"},
	{"命令提示字元", []string{"Command Prompt", "cmd"}, "cmd.exe", "cmd.exe"},
	{"設定", []string{"Settings", "ms-settings"}, "ms-settings:", "explorer.exe"},
	{"Windows Update", []string{"更新", "windowsupdate"}, "ms-settings:windowsupdate", "explorer.exe"},
	{"顯示器設定", []string{"Display", "螢幕"}, "ms-settings:display", "explorer.exe"},
	{"藍牙與裝置", []string{"Bluetooth", "藍芽"}, "ms-settings:bluetooth", "explorer.exe"},
	{"已安裝的應用程式", []string{"Installed apps", "apps"}, "ms-settings:appsfeatures", "explorer.exe"},
	{"預設應用程式", []string{"Default apps"}, "ms-settings:defaultapps", "explorer.exe"},
	{"個人化", []string{"Personalization"}, "ms-settings:personalization", "explorer.exe"},
	{"Wi-Fi", []string{"wifi", "無線網路"}, "ms-settings:network-wifi", "explorer.exe"},
	{"儲存空間", []string{"Storage"}, "ms-settings:storagesense", "explorer.exe"},
	{"資源回收筒", []string{"Recycle Bin"}, "shell:RecycleBinFolder", "explorer.exe"},
	{"鎖定", []string{"Lock", "lock"}, "power:lock", "shell32.dll"},
	{"睡眠", []string{"Sleep", "sleep"}, "power:sleep", "shell32.dll"},
	{"關機", []string{"Shut down", "shutdown"}, "power:shutdown", "shell32.dll"},
	{"重新啟動", []string{"Restart", "reboot", "restart"}, "power:restart", "shell32.dll"},
	{"登出", []string{"Sign out", "logoff", "signout"}, "power:logoff", "shell32.dll"},
}
