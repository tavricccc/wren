<p align="center">
  <img src="resources/icon.png" alt="" width="96">
</p>

<h1 align="center">Wren</h1>

<p align="center"><b>看清楚電腦和 coding agent 正在做什麼。</b></p>

<p align="center">
  <a href="../../releases/latest">下載</a> ·
  <a href="#功能">功能</a> ·
  <a href="#自行建置">建置</a>
  <br>
  <a href="README.md">English</a> · <strong>繁體中文</strong>
</p>

<p align="center">
  <img src="docs/screenshot.png" alt="Wren 的監控畫面：上方是 CPU、RAM、GPU、網路和磁碟，下方是依 CPU 排序的程序，右側是磁碟機" width="760">
</p>

Wren 是 Windows 11 的系統監控與啟動器。點一下系統匣圖示，就能看到誰在吃資源、是哪個 agent 啟動的，以及 AI 方案的額度還剩多少。要開其他東西，按 <kbd>Win</kbd> 就好。

Wren 是用 Go 和 [mygo](https://mygo.run) 寫的原生程式：安裝檔只有 11 MB，不用 web view，常駐時 CPU 約 0.5%。<sup>1</sup>

## 開始使用

1. [下載安裝檔](../../releases/latest)並執行。
2. Wren 還沒有程式碼簽章，SmartScreen 可能會跳出警告。點**其他資訊**，再點**仍要執行**。
3. 選擇要不要安裝感測服務。它能顯示 CPU 溫度和各程序的網路流量，安裝時需要一次系統管理員權限。

裝好後，Wren 會常駐在系統匣。**系統需求**：64 位元 Windows 11 22H2 以上。介面為繁體中文。

## 功能

### 監控

- **整台電腦一眼看完**：CPU、RAM、GPU、網路、磁碟和各磁碟機。
- **程序從哪裡來**：完整指令、所在資料夾、port，以及一路啟動它的程式。
- **agent 留下了什麼**：程序會歸到啟動它的 agent 底下，失去上層的開發工具另外列成一組。
- **誰占用了 port 3000**：列出所有監聽中的 port 和背後的程序。
- **結束程序或整棵程序樹**：一定要再點一次確認。

### AI 用量

- **方案額度**：支援 Claude、ChatGPT、Antigravity 等，顯示還剩多少、何時重置、撐不撐得到那時候。
- **Token、請求數和費用**：可看今天、7 天或 30 天，依模型、供應商或 agent 分類。
- **裝置群組**：電腦配對一次，每台就都看得到所有電腦的用量，可以合併看，也可以單獨看。也能讀取 PC 或 Mac 上 [Syrtis](https://github.com/Nanako0129/Syrtis-Windows) 分享的用量總計。

<p align="center">
  <img src="docs/usage.png" alt="Wren 的用量分析：7 天的 token、請求數、費用和快取命中率、即時速率，以及依模型分色的堆疊圖" width="760">
</p>

### 啟動器

按 <kbd>Win</kbd> 或 <kbd>Alt</kbd>+<kbd>Space</kbd>，然後輸入：

| 輸入 | 作用 |
| --- | --- |
| `notepad` | 用名稱、英文名或執行檔名開啟程式 |
| `ㄎㄓㄊ` | 用注音搜尋，只打聲母也可以（這會找到控制台） |
| `report.pdf` | 搜尋檔案（需要執行 [Everything](https://www.voidtools.com/)） |
| `devmgmt` | 開啟 Windows 工具或設定 |
| `12*(3+4)` | 計算並複製結果 |
| `:3000` | 查看、開啟或結束占用 port 的程序 |
| `kill node` | 依名稱結束程序 |

它會記住你選過的結果，下次排在最前面。想用回開始功能表？在設定裡關掉 <kbd>Win</kbd> 鍵，或關掉整個啟動器。

## 你的資料

Wren 不需要帳號，也不蒐集使用資料。Token 用量來自 agent 原本就存在你電腦裡的紀錄；查詢方案額度時，會用這些 agent 已儲存的登入資訊詢問各家供應商。如果你把電腦加入裝置群組，它們會直接互傳每筆用量的時間、agent、模型、token 和費用，傳輸經過加密，每台各留一份；不含對話內容、檔案路徑或帳號。只有你選擇網路搜尋時，才會在瀏覽器開啟。

## 運作方式

```
Wren.exe   你的帳號    介面、啟動器和大部分數據
    ⇅      具名管道
wren-svc   系統服務    CPU 溫度和各程序的網路流量
```

介面由 mygo 用 GPU 繪製。感測服務可以不裝，只會少了這兩項數據，其他功能照常。服務透過 [PawnIO](https://pawnio.eu) 驅動程式讀取 CPU，安裝時會用 winget 一併裝好。解除安裝 Wren 會移除服務，但會保留 PawnIO，因為其他程式可能也在用。

<sup>1</sup> Wren.exe 在 Ryzen 7 7800X3D 上的實測值，以整顆 CPU 計算。

## 自行建置

需要 Windows、PowerShell 7、[Go](https://go.dev/dl/) 1.27.4 以上，以及 [Rust](https://rustup.rs) 和 MSVC 建置工具。

```powershell
git clone --recurse-submodules https://github.com/tavricccc/wren
cd wren
./build.ps1
```

安裝檔會產生在 `dist/windows-amd64`。加上 `-Install` 可以直接安裝。

## 致謝

- [Syrtis](https://github.com/Nanako0129/Syrtis-Windows) 和 [tokscale](https://github.com/junhoyeo/tokscale)（MIT）：讀取 agent 用量。
- [Pane](https://github.com/LBEILC/Pane)（GPL-3.0）：啟動器的搜尋記憶和彈簧動畫移植自此專案，讀音表也取自其中。
- [Everything](https://www.voidtools.com/) SDK（MIT）、[PawnIO 模組](https://github.com/namazso/PawnIO.Modules)（LGPL-2.1）和 Unicode Unihan 資料。授權條款都在 [`third_party`](third_party)。

各 agent 的名稱和標誌屬於其擁有者，Wren 與它們沒有關聯。

## 授權

[GPL-3.0](LICENSE)
