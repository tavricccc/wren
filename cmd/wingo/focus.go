package main

import (
	"time"

	"github.com/egoist/mygo"
)

const (
	focusPoll = 50 * time.Millisecond
	// focusGrace is how long a window that just opened may take to get the
	// keyboard focus before it counts as not having it.
	focusGrace = 300 * time.Millisecond
)

type focusAction int

const (
	focusKeep  focusAction = iota
	focusRetry             // ask for the focus again
	focusHide
)

// focusGuard decides what becomes of an open window from whether it has the
// focus. Blur events alone are not enough: Windows may refuse a window the
// focus as it opens, and one that never had it never loses it.
type focusGuard struct {
	opened time.Time
	had    bool
}

func (g *focusGuard) check(focused bool, now time.Time) focusAction {
	switch {
	case focused:
		g.had = true
		return focusKeep
	case !g.had && now.Sub(g.opened) < focusGrace:
		return focusRetry
	}
	return focusHide
}

// guardFocus hides the launcher as soon as it is open without the focus,
// until it closes or opens again. Main thread only.
func (a *app) guardFocus() {
	g := &focusGuard{opened: time.Now()}
	a.lguard = g
	go func() {
		for {
			time.Sleep(focusPoll)
			more := make(chan bool, 1)
			mygo.RunOnMain(func() {
				if a.lguard != g || !a.lmo.visible() {
					more <- false
					return
				}
				act := g.check(a.lwin.IsFocused(), time.Now())
				switch act {
				case focusRetry:
					a.lwin.Focus()
				case focusHide:
					a.lmo.hide()
				}
				more <- act != focusHide
			})
			if !<-more {
				return
			}
		}
	}()
}
