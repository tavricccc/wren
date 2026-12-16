package proc

import (
	"reflect"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	got := SplitArgs(`"C:\Program Files\nodejs\node.exe" a\\b "x \"y\"" -p 3000`)
	want := []string{`C:\Program Files\nodejs\node.exe`, `a\\b`, `x "y"`, `-p`, `3000`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestShort(t *testing.T) {
	cases := []struct{ exe, cmd, want string }{
		{"node.exe", `"C:\Program Files\nodejs\node.exe" C:\w\node_modules\next\dist\bin\next dev --turbo`, "node · next dev"},
		{"node.exe", `node C:\w\node_modules\vitest\vitest.mjs --watch`, "node · vitest"},
		{"python.exe", `python -m http.server 8000`, "python · http.server"},
		{"pwsh.exe", `pwsh.exe -NoProfile -Command "npm run dev"`, "pwsh · npm run dev"},
		{"cmd.exe", `C:\WINDOWS\system32\cmd.exe /d /s /c "vite build"`, "cmd · vite build"},
		{"chrome.exe", `chrome.exe --type=renderer`, "chrome"},
		{"node.exe", `node C:/u/.claude/plugins/cache/codex-subagents/codex-subagents/0.3.1/dist/index.js`, "node · codex-subagents"},
		{"bash.exe", `"C:\Program Files\Git\bin\bash.exe" -c "source /c/x.sh 2>/dev/null || true && export TEMP='C:\T' && { eval 'go test ./... && echo ok' } "`, "bash · go test ./..."},
		// trap{exit 1}; $ErrorActionPreference='Stop'; npm run build
		{"pwsh.exe", `pwsh.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand dAByAGEAcAB7AGUAeABpAHQAIAAxAH0AOwAgACQARQByAHIAbwByAEEAYwB0AGkAbwBuAFAAcgBlAGYAZQByAGUAbgBjAGUAPQAnAFMAdABvAHAAJwA7ACAAbgBwAG0AIAByAHUAbgAgAGIAdQBpAGwAZAA=`, "pwsh · npm run build"},
		{"pwsh.exe", `pwsh -enc !!notbase64`, "pwsh"},
		{"pwsh.exe", `"C:\Program Files\PowerShell\7\pwsh.exe" -NoProfile -File C:/tmp/cmds.ps1`, "pwsh · cmds"},
		{"pwsh.exe", `pwsh -ExecutionPolicy Bypass`, "pwsh"},
		{"powershell.exe", `powershell.exe -NoProfile -Command "$t = Add-Type -Name Power -PassThru; [void]$t::Go()"`, "powershell · Add-Type"},
		{"cmd.exe", `"C:\WINDOWS\system32\cmd.exe" /C "C:\Program Files\AMD\CNext\CNext\AMDRSServ.exe"`, "cmd · AMDRSServ"},
		{"cmd.exe", `C:\WINDOWS\system32\cmd.exe /d /s /c ""C:\Users\t\Harbor\harbor-browser-host.exe" chrome-extension://abc/ --parent-window=0" < \\.\pipe\in`, "cmd · harbor-browser-host"},
		{"node.exe", `node -e "require('x').run()"`, "node"},
	}
	for _, c := range cases {
		p := &Process{Name: c.exe, Cmd: c.cmd}
		if got := p.Short(); got != c.want {
			t.Errorf("%s: got %q want %q", c.cmd, got, c.want)
		}
	}
}

func mk(pid, ppid uint32, created int64, name, cmd string) *Process {
	p := &Process{PPID: ppid, Name: name, Cmd: cmd}
	p.PID, p.Created = pid, created
	return p
}

func TestGroupPi(t *testing.T) {
	const cli = `node "C:\u\node_modules\@earendil-works\pi-coding-agent\dist\bundle\cli.js"`
	list := []*Process{
		// bun install: a pi.exe shim runs node
		mk(1, 0, 1, "pi.exe", "pi.exe"),
		mk(2, 1, 2, "node.exe", cli),
		mk(3, 2, 3, "node.exe", "node vite"),
		// npm install: node is the outermost process
		mk(4, 0, 4, "node.exe", cli),
		mk(5, 4, 5, "node.exe", "node next dev"),
		// installing pi is not running it
		mk(6, 0, 6, "bun.exe", "bun install -g @earendil-works/pi-coding-agent"),
	}
	link(list)
	gs := GroupAgents(list, "")
	if len(gs) != 3 || !gs[2].Orphan {
		t.Fatalf("groups %v", gs)
	}
	for i, pid := range []uint32{3, 5} {
		if g := gs[i]; g.Label() != "pi" || len(g.Procs) != 1 || g.Procs[0].PID != pid {
			t.Errorf("group %d: %s %v", i, g.Label(), g.Procs)
		}
	}
}

func TestGroupIdle(t *testing.T) {
	list := []*Process{
		mk(1, 0, 1, "T3 Code.exe", ""),
		mk(2, 1, 2, "codex.exe", ""),
		mk(3, 0, 3, "pi.exe", "pi.exe"),
		mk(4, 3, 4, "node.exe", `node C:\u\node_modules\@earendil-works\pi-coding-agent\dist\bundle\cli.js`),
	}
	link(list)
	list[2].Mem, list[3].Mem = 1, 98
	gs := GroupAgents(list, "")
	if len(gs) != 3 || gs[0].Label() != "t3" || gs[1].Label() != "codex · t3" || gs[2].Label() != "pi" {
		t.Fatalf("groups %v", gs)
	}
	g := gs[2]
	if len(g.Procs) != 0 || len(g.Self) != 2 {
		t.Fatalf("pi: procs %v self %v", g.Procs, g.Self)
	}
	if s := g.SelfTotal(); s.PID != 3 || s.Mem != 99 || list[2].Mem != 1 {
		t.Fatalf("pi total: pid %d mem %d, root mem %d", s.PID, s.Mem, list[2].Mem)
	}
}

func TestGroupAgents(t *testing.T) {
	list := []*Process{
		mk(1, 0, 1, "T3 Code (Beta).exe", ""),
		mk(2, 1, 2, "T3 Code (Beta).exe", "--type=renderer"), // helper: hidden
		mk(3, 1, 3, "claude.exe", ""),
		mk(4, 3, 4, "pwsh.exe", "pwsh -c npm run dev"),
		mk(5, 4, 5, "conhost.exe", ""), // noise
		mk(6, 4, 6, "node.exe", "node next dev"),
		mk(7, 1, 7, "codex.exe", ""),
		mk(8, 7, 8, "python.exe", "python -m http.server"),
		mk(9, 999, 9, "node.exe", "node esbuild --watch"), // orphan
		mk(10, 999, 10, "notepad.exe", ""),                // orphan, but not a dev tool
		mk(11, 3, 2, "node.exe", "stale"),                 // created before parent → PID reuse
	}
	link(list)
	if list[10].Parent != nil {
		t.Fatal("reused PID linked to parent")
	}
	gs := GroupAgents(list, "")
	var labels []string
	for _, g := range gs {
		labels = append(labels, g.Label())
	}
	want := []string{"t3", "claude · t3", "codex · t3", "orphans"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("groups %v", labels)
	}
	if n := len(gs[1].Procs); n != 2 { // pwsh, node
		t.Fatalf("claude procs %d", n)
	}
	if n := len(gs[3].Procs); n != 2 { // node(9) and stale node(11)
		t.Fatalf("orphans %d", n)
	}
	if c := list[5].Chain(); len(c) != 4 || c[0].PID != 1 {
		t.Fatalf("chain %v", c)
	}
}
