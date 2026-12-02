package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"wingo/internal/glass"
	"wingo/internal/popup"
)

// glaze puts glass under w, which then draws a clear panel; without it
// (WINGO_NOGLASS, or no composition) the panel stays solid.
func glaze(w *mygo.Window, look *popup.Look) *glass.Glass {
	if os.Getenv("WINGO_NOGLASS") != "" {
		return nil
	}
	if os.Getenv("WINGO_DEBUG") != "" {
		glass.Debugf = log.Printf
	}
	g, err := glass.Attach(w.NativeHandle(), popup.Radius, popup.Pad, true)
	if err != nil {
		log.Print("glass: ", err)
		return nil
	}
	look.Glass = true
	look.OnTheme = g.SetDark
	return g
}
