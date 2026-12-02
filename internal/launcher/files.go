package launcher

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"wingo/internal/everything"
)

// FileFilter keeps system, cache and hidden folders out of file results.
const FileFilter = ` !c:\windows\ !\$recycle.bin\ !\appdata\ !\node_modules\ !\.`

// RankFiles orders Everything's hits (newest first) by how well the
// name matches q, then by depth, keeping recency among equals; at most n.
func RankFiles(q string, hits []everything.Hit, n int) []everything.Hit {
	q = strings.ToLower(strings.TrimSpace(q))
	score := func(h everything.Hit) int {
		name := strings.ToLower(filepath.Base(h.Path))
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		s := 0
		switch {
		case stem == q || name == q:
			s = 100
		case strings.HasPrefix(name, q):
			s = 70
		case wordStart(name, q):
			s = 50
		case strings.Contains(name, q):
			s = 30
		}
		s -= strings.Count(h.Path, `\`) * 2 // deep paths are rarely wanted
		return s
	}
	out := slices.Clone(hits)
	slices.SortStableFunc(out, func(a, b everything.Hit) int { return cmp.Compare(score(b), score(a)) })
	return out[:min(n, len(out))]
}

func wordStart(name, q string) bool {
	for i := 1; i < len(name); i++ {
		c := name[i-1]
		if (c == ' ' || c == '-' || c == '_' || c == '.') && strings.HasPrefix(name[i:], q) {
			return true
		}
	}
	return false
}
