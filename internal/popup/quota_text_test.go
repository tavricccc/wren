package popup

import (
	"strings"
	"testing"
)

func TestOpaqueAccountKey(t *testing.T) {
	cases := map[string]bool{
		strings.Repeat("a1", 32):  true,
		strings.Repeat("A1", 32):  false,
		"claude-desktop":          false,
		`C:\Users\x\.claude-work`: false,
		"":                        false,
	}
	for key, want := range cases {
		if got := opaqueAccountKey(key); got != want {
			t.Errorf("opaqueAccountKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestLocalizeQuotaError(t *testing.T) {
	// Engine texts from tb_core_ffi (agent_antigravity.rs, agent_cursor.rs).
	engine := []string{
		"Antigravity CLI (agy) was not found. Install and sign in to `agy`, or enable \"Read from running Antigravity IDE\" in Settings › Accounts › Antigravity.",
		"Antigravity CLI is not signed in. Sign in to `agy`, or enable \"Read from running Antigravity IDE\" in Settings › Accounts › Antigravity.",
		"Antigravity isn't running. Open it to see quota, or install `agy` CLI for compliant quota checks.",
		"Cursor sign-in is encrypted and no key is held.",
	}
	for _, msg := range engine {
		if got := localizeQuotaError(msg); got == msg {
			t.Errorf("not localized: %q", msg)
		}
	}
}
