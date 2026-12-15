//go:build !windows

package popup

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// LoadFileIcon loads a file icon via mygo.Shell.FileIcon on non-Windows platforms.
func LoadFileIcon(path string, px int) *ui.Bitmap {
	if path == "" || px <= 0 {
		return nil
	}
	data, err := mygo.Shell.FileIcon(path, px)
	if err != nil {
		return nil
	}
	bmp, _ := ui.DecodeBitmap(data)
	return bmp
}

// LoadFileIcons loads file icons for all unique non-empty paths.
func LoadFileIcons(paths []string, px int) map[string]*ui.Bitmap {
	out := make(map[string]*ui.Bitmap, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, ok := out[p]; ok {
			continue
		}
		out[p] = LoadFileIcon(p, px)
	}
	return out
}

// LoadFileIconsApart is LoadFileIcons: only Windows needs a process for it.
func LoadFileIconsApart(paths []string, px int) map[string]*ui.Bitmap {
	return LoadFileIcons(paths, px)
}
