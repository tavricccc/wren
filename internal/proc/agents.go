package proc

import (
	"sort"
	"strings"
)

// Agent describes a coding agent recognised by its process.
type Agent struct {
	ID    string // stable id: claude, codex, …
	Label string
	Color uint32 // 0xRRGGBB
	exes  []string
	cmd   []string // substrings of the command line (lower case, '/' separators)
}

// Agents are matched in this order; the first rule that matches wins.
var Agents = []Agent{
	{ID: "claude", Label: "claude", Color: 0xd97757, exes: []string{"claude.exe"}, cmd: []string{"@anthropic-ai/claude-code", "claude-agent-sdk"}},
	{ID: "codex", Label: "codex", Color: 0x7fd1a8, exes: []string{"codex.exe"}, cmd: []string{"@openai/codex"}},
	{ID: "opencode", Label: "opencode", Color: 0xb69cff, exes: []string{"opencode.exe"}, cmd: []string{"opencode-ai", "/opencode/"}},
	{ID: "pi", Label: "pi", Color: 0xf472b6, exes: []string{"pi.exe"}, cmd: []string{"@earendil-works/pi-coding-agent/", "@mariozechner/pi-coding-agent/"}},
	{ID: "agy", Label: "agy", Color: 0x5aa9ff, exes: []string{"agy.exe", "antigravity.exe"}},
	{ID: "orca", Label: "orca", Color: 0xffd166, exes: []string{"orca.exe"}},
	{ID: "t3", Label: "t3", Color: 0x3fb6b0, exes: []string{"t3 code", "t3code.exe", "t3.exe"}, cmd: []string{"t3-code", "t3code"}},
}

// AgentOf returns the agent the process itself is, or nil.
func AgentOf(p *Process) *Agent {
	exe := strings.ToLower(p.Name)
	cmd := strings.ToLower(strings.ReplaceAll(p.Cmd, `\`, "/"))
	for i := range Agents {
		a := &Agents[i]
		for _, e := range a.exes {
			// entries without .exe are prefixes: "t3 code" matches "T3 Code (Beta).exe"
			if exe == e || !strings.HasSuffix(e, ".exe") && strings.HasPrefix(exe, e) {
				return a
			}
		}
		if interpreters[exe] {
			for _, s := range a.cmd {
				if strings.Contains(cmd, s) {
					return a
				}
			}
		}
	}
	return nil
}

// Group is the work an agent started.
type Group struct {
	Agent  *Agent // nil for orphans
	Root   *Process
	Host   *Agent // outer agent the root runs inside (claude · t3), may be nil
	Procs  []*Process
	Self   []*Process // the agent's own processes, root first
	Orphan bool
}

// SelfTotal is the agent as one process: its root, carrying the load and
// ports of all its own processes. Nil for orphans.
func (g *Group) SelfTotal() *Process {
	if g.Root == nil {
		return nil
	}
	t := *g.Root
	t.CPU, t.Mem, t.Ports = 0, 0, nil
	for _, p := range g.Self {
		t.CPU += p.CPU
		t.Mem += p.Mem
		t.Ports = append(t.Ports, p.Ports...)
	}
	return &t
}

// Label like "claude · t3".
func (g *Group) Label() string {
	if g.Orphan {
		return "orphans"
	}
	if g.Host != nil && g.Host != g.Agent {
		return g.Agent.Label + " · " + g.Host.Label
	}
	return g.Agent.Label
}

// noise is never worth listing under an agent.
var noise = map[string]bool{"conhost.exe": true, "openconsole.exe": true, "werfault.exe": true}

// orphanKinds are tools that are worth flagging when their parent is gone;
// ordinary apps whose launcher exited (explorer children…) are not.
var orphanKinds = map[string]bool{
	"node.exe": true, "bun.exe": true, "deno.exe": true, "python.exe": true, "python3.exe": true,
	"pythonw.exe": true, "go.exe": true, "cargo.exe": true, "rustc.exe": true, "java.exe": true,
	"dotnet.exe": true, "ruby.exe": true, "php.exe": true, "esbuild.exe": true, "uv.exe": true,
	"npm.exe": true, "pnpm.exe": true, "yarn.exe": true, "vite.exe": true, "air.exe": true,
	"docker.exe": true, "ngrok.exe": true, "cloudflared.exe": true, "watchexec.exe": true,
}

// GroupAgents groups each agent's descendants under the nearest agent
// process. Agent processes themselves are the group roots, not members;
// helpers sharing the agent's exe (Electron renderers…) are hidden, unless
// that exe is an interpreter: a node agent's node children are its work.
// An agent that started nothing is still a group, with no members.
// Orphaned dev tools of the current user form a final group.
func GroupAgents(all []*Process, user string) []*Group {
	var groups []*Group
	for _, p := range all {
		a := AgentOf(p)
		if a == nil {
			continue
		}
		// only the outermost process of a same-agent run is a root
		if par := p.Parent; par != nil && AgentOf(par) == a {
			continue
		}
		g := &Group{Agent: a, Root: p, Self: []*Process{p}}
		for q := p.Parent; q != nil; q = q.Parent {
			if h := AgentOf(q); h != nil && h != a {
				g.Host = h
			}
		}
		shared := interpreters[strings.ToLower(p.Name)]
		var walk func(*Process)
		walk = func(q *Process) {
			for _, k := range q.Kids {
				ka := AgentOf(k)
				if ka != nil && ka != a {
					continue // another agent: its own group
				}
				if ka == a {
					g.Self = append(g.Self, k)
				} else if !noise[strings.ToLower(k.Name)] && (shared || !strings.EqualFold(k.Name, p.Name)) {
					g.Procs = append(g.Procs, k)
				}
				walk(k)
			}
		}
		walk(p)
		groups = append(groups, g)
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Root.Created < groups[j].Root.Created })

	orph := &Group{Orphan: true}
	for _, p := range all {
		if p.Parent != nil || !orphanKinds[strings.ToLower(p.Name)] {
			continue
		}
		if user != "" && p.User != "" && !strings.EqualFold(p.User, user) {
			continue
		}
		orph.Procs = append(orph.Procs, p)
		orph.Procs = append(orph.Procs, filterNoise(p.Descendants())...)
	}
	if len(orph.Procs) > 0 {
		groups = append(groups, orph)
	}
	return groups
}

func filterNoise(ps []*Process) []*Process {
	out := ps[:0:0]
	for _, p := range ps {
		if !noise[strings.ToLower(p.Name)] {
			out = append(out, p)
		}
	}
	return out
}
