package usage

import (
	"slices"
	"testing"
)

func TestPiSubscriptions(t *testing.T) {
	got := piSubscriptions([]byte(`{
		"openai-codex": {"type": "oauth", "access": "x"},
		"openai": {"type": "oauth", "access": "x"},
		"anthropic": {"type": "oauth", "access": "x"},
		"openrouter": {"type": "oauth", "access": "x"},
		"groq": {"type": "api_key", "key": "x"}
	}`))
	if want := []string{"ChatGPT", "Claude"}; !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := piSubscriptions([]byte(`not json`)); got != nil {
		t.Fatalf("broken file: got %q", got)
	}
}
