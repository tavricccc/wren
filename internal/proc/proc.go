// Package proc samples running processes: identity, launch chain, command
// line, resource use and listening ports, and groups them by the coding
// agent that started them.
package proc

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Key identifies a process across PID reuse.
type Key struct {
	PID     uint32
	Created int64 // unix nanos
}

// Process is one process at one sample.
type Process struct {
	Key
	PPID    uint32
	Parent  *Process // nil when the parent is gone (or the PID was reused)
	Kids    []*Process
	Name    string // exe name, e.g. node.exe
	Path    string
	Cmd     string
	Cwd     string
	User    string
	Started time.Time
	Ports   []uint16

	CPU       float64 // percent of the whole machine
	Mem       uint64  // private bytes
	ReadRate  float64 // bytes/s (all I/O, not only disk)
	WriteRate float64
	NetRate   float64 // bytes/s, -1 when unknown (needs the service)
	GPU       float64 // percent, -1 when unknown

	Limited bool // could not open with query rights (elevated / protected)
}

// Short is a display name: exe without .exe, plus a hint from the command
// line for interpreters ("node · next dev").
func (p *Process) Short() string {
	n := strings.TrimSuffix(strings.TrimSuffix(p.Name, ".exe"), ".EXE")
	if i := strings.Index(n, " ("); i > 0 { // "T3 Code (Beta)" → "T3 Code"
		n = n[:i]
	}
	if h := scriptHint(p.Name, p.Cmd); h != "" {
		return n + " · " + h
	}
	return n
}

// Chain returns the launch chain, root first, ending with p.
func (p *Process) Chain() []*Process {
	var out []*Process
	for q := p; q != nil; q = q.Parent {
		out = append(out, q)
		if len(out) > 64 {
			break
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// Descendants returns every process below p, depth first, children before
// their children's siblings.
func (p *Process) Descendants() []*Process {
	var out []*Process
	var walk func(*Process)
	walk = func(q *Process) {
		for _, k := range q.Kids {
			out = append(out, k)
			walk(k)
		}
	}
	walk(p)
	return out
}

// Uptime is how long the process has been running.
func (p *Process) Uptime(now time.Time) time.Duration { return now.Sub(p.Started) }

var interpreters = map[string]bool{
	"node.exe": true, "bun.exe": true, "deno.exe": true, "python.exe": true, "python3.exe": true,
	"pythonw.exe": true, "ruby.exe": true, "java.exe": true, "javaw.exe": true, "php.exe": true,
	"dotnet.exe": true, "pwsh.exe": true, "powershell.exe": true, "cmd.exe": true, "bash.exe": true,
	"sh.exe": true, "uv.exe": true, "uvx.exe": true, "npx.exe": true,
}

// scriptHint picks the most telling words of an interpreter's command line:
// "next dev" from node …\next\dist\bin\next dev --turbo.
func scriptHint(exe, cmd string) string {
	if !interpreters[strings.ToLower(exe)] || cmd == "" {
		return ""
	}
	args := SplitArgs(cmd)
	if len(args) < 2 {
		return ""
	}
	args = args[1:]
	// skip interpreter flags; -c / -Command / /c take the rest as a script
	for len(args) > 0 && (strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[0], "/") && len(args[0]) == 2) {
		f := strings.ToLower(args[0])
		args = args[1:]
		switch f {
		case "-m":
			if len(args) > 0 {
				return args[0]
			}
		case "-c", "-command", "/c", "/k":
			words := strings.Fields(shellPayload(strings.Join(args, " ")))
			return strings.Join(words[:min(3, len(words))], " ")
		}
	}
	if len(args) == 0 {
		return ""
	}
	first := args[0]
	if strings.ContainsAny(first, `\/`) {
		first = scriptName(first)
	}
	words := []string{first}
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "-") || len(words) >= 2 {
			break
		}
		if strings.ContainsAny(a, `\/`) {
			a = filepath.Base(a)
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

// scriptName names a script path: the package for node_modules/<pkg>/…,
// otherwise the file name without extension (index.js → parent dir).
func scriptName(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	if i := strings.LastIndex(p, "node_modules/"); i >= 0 {
		rest := p[i+len("node_modules/"):]
		parts := strings.Split(rest, "/")
		if strings.HasPrefix(parts[0], "@") && len(parts) > 1 {
			return parts[0] + "/" + parts[1]
		}
		return parts[0]
	}
	base := filepath.Base(p)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if !generic[stem] {
		return stem
	}
	// index.js → the nearest meaningful folder: …/codex-subagents/0.3.1/dist/index.js
	for d := filepath.Dir(p); d != "." && d != "/" && d != filepath.Dir(d); d = filepath.Dir(d) {
		if b := filepath.Base(d); !generic[b] && !versionLike(b) {
			return b
		}
	}
	return stem
}

var generic = map[string]bool{"index": true, "main": true, "cli": true, "dist": true, "build": true,
	"bin": true, "lib": true, "out": true, "src": true, "server": true, "esm": true, "cjs": true}

func versionLike(s string) bool {
	s = strings.TrimPrefix(s, "v")
	return s != "" && strings.Trim(s, "0123456789.-") == "" || strings.Count(s, ".") >= 2 && s[0] >= '0' && s[0] <= '9'
}

// shellPayload finds the real command in a shell -c script, past the
// setup agents prepend (source …, export …, builtin …) and eval quoting.
func shellPayload(script string) string {
	if i := strings.LastIndex(script, "eval '"); i >= 0 {
		script = script[i+len("eval '"):]
	}
	for _, seg := range strings.FieldsFunc(script, func(r rune) bool { return r == '&' || r == ';' || r == '|' || r == '\n' }) {
		seg = strings.TrimSpace(strings.Trim(strings.TrimSpace(seg), "{}()"))
		w := strings.Fields(seg)
		if len(w) == 0 {
			continue
		}
		switch strings.TrimLeft(w[0], "\\") {
		case "source", ".", "export", "builtin", "shopt", "unalias", "unset", "true", "set", "cd", "pwd", "2>/dev/null", ">/dev/null":
			continue
		}
		return seg
	}
	return script
}

// SplitArgs splits a Windows command line the way CommandLineToArgvW does
// (close enough for display: quotes and backslash-quote escapes).
func SplitArgs(s string) []string {
	var out []string
	var b strings.Builder
	inQ, has := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\':
			n := 0
			for i < len(s) && s[i] == '\\' {
				n++
				i++
			}
			if i < len(s) && s[i] == '"' {
				b.WriteString(strings.Repeat(`\`, n/2))
				if n%2 == 1 {
					b.WriteByte('"')
				} else {
					inQ = !inQ
				}
				has = true
			} else {
				b.WriteString(strings.Repeat(`\`, n))
				i--
				has = true
			}
		case c == '"':
			inQ = !inQ
			has = true
		case (c == ' ' || c == '\t') && !inQ:
			if has {
				out = append(out, b.String())
				b.Reset()
				has = false
			}
		default:
			b.WriteByte(c)
			has = true
		}
	}
	if has {
		out = append(out, b.String())
	}
	return out
}

// link connects parents and children. A parent is accepted only when it
// was created before the child, which rejects reused PIDs.
func link(list []*Process) {
	byPID := make(map[uint32]*Process, len(list))
	for _, p := range list {
		byPID[p.PID] = p
	}
	for _, p := range list {
		if p.PPID == 0 || p.PPID == p.PID {
			continue
		}
		par := byPID[p.PPID]
		if par == nil || par.Created == 0 || p.Created == 0 || par.Created > p.Created {
			continue
		}
		p.Parent = par
		par.Kids = append(par.Kids, p)
	}
	for _, p := range list {
		sort.Slice(p.Kids, func(i, j int) bool { return p.Kids[i].Created < p.Kids[j].Created })
	}
}
