<p align="center">
  <img src="resources/icon.png" alt="" width="96">
</p>

<h1 align="center">Wren</h1>

<p align="center"><b>See what your PC, and your coding agents, are doing.</b></p>

<p align="center">
  <a href="../../releases/latest">Download</a> ·
  <a href="#what-it-does">Features</a> ·
  <a href="#build-it">Build</a>
  <br>
  <strong>English</strong> · <a href="README.zh-TW.md">繁體中文</a>
</p>

<p align="center">
  <img src="docs/screenshot.png" alt="Wren's monitor: CPU, RAM, GPU, network and disk across the top, processes sorted by CPU below, and the drives on the right" width="760">
</p>

Wren is a system monitor and launcher for Windows 11. Click its tray icon to see what is using your machine, which agent started it, and how much of your AI plan is left. Press <kbd>Win</kbd> to open anything else.

It's native, built with Go and [mygo](https://mygo.run): an 11 MB installer, no web view, and about 0.5% CPU while it sits in the tray.<sup>1</sup>

## Get started

1. [Download the installer](../../releases/latest) and run it.
2. SmartScreen may warn you, because Wren isn't code-signed yet. Click **More info**, then **Run anyway**.
3. Choose whether to install the sensor service. It adds CPU temperature and per-process network traffic, and needs administrator rights once.

Wren then lives in the tray. **You need** 64-bit Windows 11, 22H2 or newer. The interface is in Traditional Chinese.

## What it does

### Monitor

- **The whole machine at a glance:** CPU, RAM, GPU, network, disk and drives.
- **Where a process came from.** Its full command, folder, ports, and the chain of programs that launched it.
- **What your agents left running.** Processes are grouped under the agent that started them, and orphaned dev tools get a group of their own.
- **Who has port 3000.** Every listening port, with the process behind it.
- **End a process or its whole tree.** It always takes a second click.

### AI usage

- **Plan limits** for Claude, ChatGPT, Antigravity and more: what's left, when it resets, and whether it will last.
- **Tokens, requests and cost** for today, 7 days or 30 days, by model, provider or agent.
- **Device group**: link your PCs once, and each shows the usage of all of them, together or one by one. Usage shared from [Syrtis](https://github.com/Nanako0129/Syrtis-Windows) on a PC or Mac can be read too, as totals.

<p align="center">
  <img src="docs/usage.png" alt="Wren's usage view: tokens, requests, cost and cache hit rate for 7 days, the live rate, and a stacked chart split by model" width="760">
</p>

### Launcher

Press <kbd>Win</kbd> or <kbd>Alt</kbd>+<kbd>Space</kbd>, then type:

| Type | To |
| --- | --- |
| `notepad` | open an app by its name, English name or file name |
| `ㄎㄓㄊ` | search in Zhuyin, initials included (this finds 控制台) |
| `report.pdf` | find a file, with [Everything](https://www.voidtools.com/) running |
| `devmgmt` | open a Windows tool or setting |
| `12*(3+4)` | calculate, and copy the result |
| `:3000` | see what's on a port, open it or end it |
| `kill node` | end processes by name |

It remembers what you picked, and puts it first next time. Want your Start menu back? Turn off the <kbd>Win</kbd> key, or the whole launcher, in settings.

## Your data

Wren has no account and no telemetry. It counts tokens from the logs your agents already keep on your PC. To show plan limits, it uses the logins those agents saved and asks their providers. If you put PCs in a device group, they send each other, directly and encrypted, the time, agent, model, tokens and cost of each message, never conversations, file paths or accounts, and each keeps a copy. Web searches open in your browser, only when you choose one.

## How it works

```
Wren.exe   your account    the interface, the launcher and most readings
    ⇅      named pipe
wren-svc   system service  CPU temperature and per-process network traffic
```

mygo draws the interface on the GPU. The service is optional: without it, those two readings are missing and everything else works. It reads the CPU through the [PawnIO](https://pawnio.eu) driver, which the installer adds with winget. Uninstalling Wren removes the service but leaves PawnIO, since other apps may use it.

<sup>1</sup> Wren.exe, measured on a Ryzen 7 7800X3D, as a share of the whole CPU.

## Build it

You need Windows, PowerShell 7, [Go](https://go.dev/dl/) 1.27.4 or newer, and [Rust](https://rustup.rs) with the MSVC build tools.

```powershell
git clone --recurse-submodules https://github.com/tavricccc/wren
cd wren
./build.ps1
```

The installer lands in `dist/windows-amd64`. Add `-Install` to install it too.

## Credits

- [Syrtis](https://github.com/Nanako0129/Syrtis-Windows) and [tokscale](https://github.com/junhoyeo/tokscale) (MIT) read the agents' usage.
- [Pane](https://github.com/LBEILC/Pane) (GPL-3.0) is where the launcher's search memory and spring animation were ported from, and the reading table was copied from.
- [Everything](https://www.voidtools.com/) SDK (MIT), [PawnIO modules](https://github.com/namazso/PawnIO.Modules) (LGPL-2.1) and Unicode Unihan data. Their licenses are in [`third_party`](third_party).

Agent names and logos belong to their owners. Wren isn't affiliated with any of them.

## License

[GPL-3.0](LICENSE)
