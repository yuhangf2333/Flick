package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// MyGo's views run once and then follow signals. The app keeps its state
// in plain fields, which handlers change, and counts the changes in ver:
// the parts of the view that show that state are made again (live) as it
// moves, as the whole view was made in every frame before MyGo 1.0. What
// moves on its own, as a dragged card, follows signals of its own.

// bump tells the views the state changed. It is called where handlers
// run: in an element's handler, a shortcut, a Watch's apply, or a
// window's Update.
func (a *app) bump() { a.ver.Set(a.ver.Peek() + 1) }

// live makes fn's elements in the window's palette, and makes them again
// after each change of the state or of the theme.
func (a *app) live(fn func(p palette)) {
	first := true
	ui.Dynamic(func() {
		a.ver.Get()
		was := stale
		stale = was || !first
		first = false
		fn(a.pal())
		stale = was
	})
}

// stale is true while live makes a part again, which was there before:
// what it holds doesn't come in again (rise), it is just there.
var stale bool

// on is a handler that changes the state: fn, then the views follow.
func (a *app) on(fn func()) func() {
	return func() {
		fn()
		a.bump()
	}
}

// onWindow runs fn on the window's thread, from another goroutine, and
// then the views follow.
func (a *app) onWindow(win *mygo.Window, fn func()) {
	if win == nil {
		return
	}
	win.Update(func() {
		fn()
		a.bump()
	})
}

// pal is the palette of the window's theme, light or dark. Read in live,
// a change of theme makes the part again.
func (a *app) pal() palette { return colors(ui.Current().Theme().Dark) }

// themed makes fn's elements in the window's palette, and makes them
// again only when the theme changes, not with the state: for what keeps
// state of its own, as a text input its focus.
func (a *app) themed(fn func(p palette)) {
	// The context is taken as the part is made: the key is read again
	// as signals change, which may be outside the window's handlers.
	c := ui.Current()
	ui.DynamicOn(func() bool { return c.Theme().Dark }, func(dark bool) {
		fn(colors(dark))
	})
}
