package update

import (
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.5.0", "0.4.1", true}, {"0.10.0", "0.9.9", true}, {"0.4.1", "0.4.1", false},
		{"0.4.0", "0.4.1", false}, {"0.5.0-beta", "0.4.1", false}, {"0.5.0", "", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestParseRelease(t *testing.T) {
	const asset = `{"tag_name":"v0.5.0","html_url":"p","assets":[{"name":"wren-setup-0.5.0-amd64.exe","browser_download_url":"u","size":7,"digest":"DIGEST"}]}`
	r, err := parseRelease(strings.NewReader(strings.Replace(asset, "DIGEST", "sha256:ab", 1)))
	if err != nil || r.version != "0.5.0" || r.installer != "u" || r.size != 7 || r.sha256 != "ab" {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := parseRelease(strings.NewReader(strings.Replace(asset, "DIGEST", "", 1))); err == nil {
		t.Fatal("accepted an installer without a checksum")
	}
}
