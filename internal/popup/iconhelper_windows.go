//go:build windows

package popup

import (
	"context"
	"encoding/gob"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/egoist/mygo/ui"
)

// IconHelperArg, as the first argument, makes this program an icon helper:
// it answers one iconRequest on standard input and exits.
const IconHelperArg = "--icon-helper"

type iconRequest struct {
	Paths []string
	Px    int
}

// LoadFileIconsApart is LoadFileIcons in a process of its own, for many
// icons at once: for large ones the Windows shell can keep a 256 px copy of
// each for as long as the process lives, 38 MB for 150 apps.
func LoadFileIconsApart(paths []string, px int) map[string]*ui.Bitmap {
	imgs, err := askIconHelper(iconRequest{paths, px})
	if err != nil {
		log.Print("icon helper: ", err)
		return LoadFileIcons(paths, px)
	}
	return iconBitmaps(paths, imgs)
}

func askIconHelper(req iconRequest) (map[string]*image.NRGBA, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, IconHelperArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var imgs map[string]*image.NRGBA
	err = gob.NewEncoder(in).Encode(req)
	in.Close()
	if err == nil {
		err = gob.NewDecoder(out).Decode(&imgs)
	}
	if err != nil {
		cancel()
		_ = cmd.Wait()
		return nil, err
	}
	return imgs, cmd.Wait()
}

// ServeIcons is the helper's side of LoadFileIconsApart.
func ServeIcons(in io.Reader, out io.Writer) error {
	var req iconRequest
	if err := gob.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("request: %w", err)
	}
	imgs := loadFileImages(req.Paths, req.Px)
	for p, img := range imgs {
		if img == nil {
			delete(imgs, p) // gob has no nil pointers in maps
		}
	}
	return gob.NewEncoder(out).Encode(imgs)
}

// iconBitmaps converts imgs; a path without one gets nil, so that it is not
// asked for again.
func iconBitmaps(paths []string, imgs map[string]*image.NRGBA) map[string]*ui.Bitmap {
	out := make(map[string]*ui.Bitmap, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		out[p] = nil
		if img := imgs[p]; img != nil {
			out[p] = ui.NewBitmap(img)
		}
	}
	return out
}
