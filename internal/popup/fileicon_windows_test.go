//go:build windows

package popup

import (
	"bytes"
	"encoding/gob"
	"image"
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

func TestServeIcons(t *testing.T) {
	dir := os.TempDir()
	missing := filepath.Join(dir, "definitely-missing-file-wingo-test")
	var in, out bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(iconRequest{[]string{dir, missing}, 80}); err != nil {
		t.Fatal(err)
	}
	if err := ServeIcons(&in, &out); err != nil {
		t.Fatal(err)
	}
	var imgs map[string]*image.NRGBA
	if err := gob.NewDecoder(&out).Decode(&imgs); err != nil {
		t.Fatal(err)
	}
	if img := imgs[dir]; img == nil || img.Bounds().Dx() != 80 {
		t.Fatalf("icon of %q = %v, want 80 px wide", dir, img)
	}
	bmps := iconBitmaps([]string{dir, missing}, imgs)
	if b, ok := bmps[missing]; !ok || b != nil || bmps[dir] == nil {
		t.Fatalf("bitmaps = %v, want one and a nil for the missing file", bmps)
	}
}
