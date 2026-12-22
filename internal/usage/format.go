package usage

import (
	"fmt"
	"strings"
)

// FormatTokens formats token counts compactly: 29.1B, 1.2M, 45.3K, 820.
func FormatTokens(n int64) string {
	if n < 0 {
		return "0"
	}
	f := float64(n)
	switch {
	case f >= 1e9:
		return trimUsage(f/1e9) + "B"
	case f >= 1e6:
		return trimUsage(f/1e6) + "M"
	case f >= 1e3:
		return trimUsage(f/1e3) + "K"
	default:
		return fmt.Sprintf("%d", n)
	}
}

// FormatUSD formats a USD cost: $1,234.56, $12.34, <$0.01, $0.00.
func FormatUSD(v float64) string {
	if !isFinite(v) || v <= 0 {
		return "$0.00"
	}
	if v < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", v)
}

func trimUsage(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}
