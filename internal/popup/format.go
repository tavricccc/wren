package popup

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// bytesShort: 881M, 1.9G, 412K.
func bytesShort(b float64) string {
	switch {
	case b >= 1<<40:
		return trim(b/(1<<40)) + "T"
	case b >= 1<<30:
		return trim(b/(1<<30)) + "G"
	case b >= 1<<20:
		return fmt.Sprintf("%.0fM", b/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0fK", b/(1<<10))
	}
	return fmt.Sprintf("%.0fB", b)
}

func trim(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// rate splits a speed into number and unit: "2.1", "MB/s".
func rate(b float64) (string, string) {
	switch {
	case b >= 1<<30:
		return trim(b / (1 << 30)), "GB/s"
	case b >= 1<<20:
		return trim(b / (1 << 20)), "MB/s"
	case b >= 1<<10:
		return fmt.Sprintf("%.0f", b/(1<<10)), "KB/s"
	}
	return fmt.Sprintf("%.0f", b), "B/s"
}

// NetBits shows network speeds in bits (Mb/s) rather than bytes (MB/s).
var NetBits bool

// netRate is rate for network speeds, in bits or bytes as NetBits says.
func netRate(b float64) (string, string) {
	if !NetBits {
		return rate(b)
	}
	b *= 8
	switch {
	case b >= 1e9:
		return trim(b / 1e9), "Gb/s"
	case b >= 1e6:
		return trim(b / 1e6), "Mb/s"
	case b >= 1e3:
		return fmt.Sprintf("%.0f", b/1e3), "Kb/s"
	}
	return fmt.Sprintf("%.0f", b), "b/s"
}

// netShort is a short network speed: 12M, 3.4K (bytes) or 96Mb, 27Kb.
func netShort(b float64) string {
	if !NetBits {
		return bytesShort(b)
	}
	n, u := netRate(b)
	return n + strings.TrimSuffix(u, "/s")
}

// dur: 40s, 6m, 2h, 3d.
func dur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// durLong: 2h 13m.
func durLong(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	switch {
	case h >= 48:
		return fmt.Sprintf("%dd %dh", h/24, h%24)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// cores reads a per-core CPU percent as cores in use: 250 is "2.5".
func cores(v float64) string {
	c := v / 100
	switch {
	case c < 1:
		return fmt.Sprintf("%.2f", c)
	case c < 10:
		return fmt.Sprintf("%.1f", c)
	}
	return fmt.Sprintf("%.0f", c)
}

func pct(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.0f%%", v)
}

// formatIntComma groups the digits by three: 12,345.
func formatIntComma(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
