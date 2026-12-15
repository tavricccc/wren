//go:build windows

package popup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFileIcon(t *testing.T) {
	dir := os.TempDir()
	bmp := LoadFileIcon(dir, 80)
	if bmp == nil {
		t.Fatalf("LoadFileIcon(%q, 80) returned nil", dir)
	}
	w, h := bmp.Size()
	if w != 80 || h != 80 {
		t.Fatalf("LoadFileIcon size = %dx%d, want 80x80", w, h)
	}
	if LoadFileIcon(filepath.Join(dir, "definitely-missing-file-wingo-test"), 32) != nil {
		t.Fatalf("LoadFileIcon of missing file should return nil")
	}
	batch := LoadFileIcons([]string{dir, dir, ""}, 32)
	if len(batch) != 1 || batch[dir] == nil {
		t.Fatalf("LoadFileIcons returned unexpected map: %+v", batch)
	}
}
