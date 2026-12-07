package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tour
//------------------------------------------------------------------

// After the guide, the first time the study page shows a card, the tour
// lights the buttons in the header's pill one by one and says what each
// does; the rest of the window dims. A tap anywhere goes on; 跳过 ends it.
// Seen once, it stays away; 设置 brings it back for the next session, and
// the pill's 更多 plays it at once.

// tourSeen is set once the tour has been seen or skipped.
const tourSeen = "tour_seen"

// The buttons of the header's pill, in the order the tour lights them.
const (
	pillStar = iota
	pillUndo
	pillLock
	pillMore
	pillButtons
)

var tourSteps = [pillButtons]struct{ title, body string }{
	pillStar: {"收藏", "觉得这个词要多看几遍，就点星星收藏。首页「复习收藏的词」能把收藏的词单独过一遍。"},
	pillUndo: {"撤销", "滑错了？点这里撤回上一张，重新答一次。"},
	pillLock: {"锁定", "锁上以后滑动不会答题，也不会误退出，点一下卡片还能翻面。适合走路或坐车时随便看看，再点一下解锁。"},
	pillMore: {"更多", "这里能重看「怎么刷」和这个说明，也能暂停这张卡，让它以后不再出现。"},
}

// startTour lights the pill's first button.
func (a *app) startTour() {
	a.touring, a.tourStep = true, 0
}

// maybeTour starts the tour on the study page if it has not been seen and
// the guide is not showing.
func (a *app) maybeTour() {
	if a.screen == screenStudy && !a.guide.Peek() && a.lib.Setting(tourSeen) != "1" {
		a.startTour()
	}
}

// endTour ends the tour, seen.
func (a *app) endTour() {
	a.touring = false
	a.lib.SetSetting(tourSeen, "1")
}

// tourNext lights the next button that is on the page, or ends the tour.
func (a *app) tourNext() {
	for a.tourStep++; a.tourStep < pillButtons; a.tourStep++ {
		if a.pillShown(a.tourStep) {
			return
		}
	}
	a.endTour()
}

// tourView dims the window but for the lit button, and says what it does
// in a bubble below it.
func (a *app) tourView() {
	c := ui.Current()
	win := c.Size()
	// relit asks for the lit button's place again, a frame on: the
	// header's buttons are laid out after they are made.
	relit := ui.NewSignal(0)
	// lit is where the lit button is, once it is laid out: the first
	// one's place while there is no tour, where the light starts.
	lit := func() ui.Rect {
		a.ver.Get()
		relit.Get()
		if a.tourStep >= pillButtons || !a.pill[a.tourStep].Valid() {
			return ui.Rect{}
		}
		return a.pill[a.tourStep].Bounds()
	}
	move := ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.12}}
	// The light glides from one button to the next.
	cx := ui.AnimateTo(func() float32 { r := lit(); return r.X + r.W/2 }, move)
	cy := ui.AnimateTo(func() float32 { r := lit(); return r.Y + r.H/2 }, move)
	showing := func() bool {
		a.ver.Get()
		return a.touring && !a.guide.Get()
	}
	winW := func() float32 { return win.Get().Width }
	winH := func() float32 { return win.Get().Height }
	next := a.on(a.tourNext)
	ui.Show(showing, func() {
		ui.Overlay(func() {
			ui.Box().Key("tour").Style(absolute, s.Left(0), s.Top(0), s.Width(winW), s.Height(winH),
				s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond}, Opacity: true})).
				Children(func() {
					// The dim; a tap on it goes on.
					ui.ButtonBase().Key("tour-dim").FocusRing(false).Label("下一个按钮").
						Style(absolute, s.Left(0), s.Top(0), s.Width(winW), s.Height(winH), s.Background(s.RGBA(0, 0, 0, 0.6))).
						OnClick(next)
					ui.Dynamic(func() {
						a.ver.Get()
						p := a.pal()
						// With no card on the page, half the pill is gone:
						// wait for a session with one.
						if a.card == nil {
							a.touring = false
							c.After(0, a.bump)
							return
						}
						// Skip the buttons not on the page (撤销 while going
						// through the starred words).
						for a.tourStep < pillButtons && !a.pillShown(a.tourStep) {
							a.tourStep++
						}
						if a.tourStep >= pillButtons {
							a.touring = false
							a.lib.SetSetting(tourSeen, "1")
							c.After(0, a.bump)
							return
						}
						if r := lit(); r.W == 0 {
							// Laid out in the next frame.
							c.After(16*time.Millisecond, func() { relit.Set(relit.Peek() + 1) })
							return
						}
						a.tourLight(p, win.Get().Width, cx, cy)
					})
				})
		})
	})
}

// tourLight is the lit button at (cx, cy), drawn again over the dim of a
// window winW wide, and the bubble that says what it does.
func (a *app) tourLight(p palette, winW float32, cx, cy *ui.Animated) {
	step := a.tourStep
	next := a.on(a.tourNext)
	// The lit button: drawn again on a white disc above the dim, with a
	// soft halo.
	const d = 48
	ui.ButtonBase().Key("tour-lit").FocusRing(false).Label(tourSteps[step].title).
		Style(absolute, s.Left(func() float32 { return cx.Get() - d/2 }), s.Top(func() float32 { return cy.Get() - d/2 }),
			size(d), s.Radius(d/2), centered, s.Background(p.raised), s.TextColor(p.ink),
			s.Shadow(s.BoxShadow{Spread: 6, Color: s.RGBA(255, 255, 255, 0.28)})).
		OnClick(next).
		Children(func() { ui.Icon(a.pillIcon(step)).Style(size(20)) })
	// The caret, pointing up at it.
	ui.Box().Key("caret").Style(absolute, s.Left(func() float32 { return cx.Get() - 7 }), s.Top(func() float32 { return cy.Get() + d/2 + 11 }),
		size(14), s.Rotate(45), s.Background(p.raised))
	// The bubble, below the button, kept inside the window.
	bw := min(300, winW-32)
	bx := func() float32 { return min(max(16, cx.Get()-bw+44), winW-bw-16) }
	ui.Column().Key("bubble").Style(absolute, s.Left(bx), s.Top(func() float32 { return cy.Get() + d/2 + 16 }), s.Width(bw),
		s.Padding(16, 18, 14, 18), s.Radius(18), s.Background(p.raised), s.Gap(6),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 28, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)})).
		Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text(tourSteps[step].title).Style(s.FontSize(16), s.FontWeight(700), s.Grow(1))
				ui.Textf("%d / %d", a.tourIndex()+1, a.tourCount()).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.sub))
			})
			ui.Text(tourSteps[step].body).Style(s.FontSize(14), s.LineHeight(1.45), s.TextColor(p.subtle))
			ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(8, 0, 0, 0)).Children(func() {
				last := a.tourIndex()+1 == a.tourCount()
				if !last {
					ui.ButtonBase().Key("tour-skip").Label("跳过").
						Style(s.Height(34), s.PaddingX(14), s.Radius(17), centered, s.TextColor(p.sub), respond(s.Transparent, p.hover, 0.97)).
						OnClick(a.on(a.endTour)).
						Children(func() { ui.Text("跳过").Style(s.FontSize(14), s.FontWeight(500)) })
				}
				label := "下一个"
				if last {
					label = "知道了"
				}
				ui.ButtonBase().Key("tour-ok").Label(label).
					Style(s.Height(34), s.PaddingX(16), s.Radius(17), centered, s.TextColor(p.onSolid), respond(p.solid, p.solidHover, 0.97)).
					OnClick(next).
					Children(func() { ui.Text(label).Style(s.FontSize(14), s.FontWeight(600)) })
			})
		})
}

// pillShown is whether the pill holds button i now.
func (a *app) pillShown(i int) bool {
	switch i {
	case pillStar, pillLock:
		return a.card != nil
	case pillUndo:
		return !a.cramMode
	}
	return true
}

// tourCount is how many buttons the tour lights; tourIndex is which of
// them is lit.
func (a *app) tourCount() int {
	n := 0
	for i := range pillButtons {
		if a.pillShown(i) {
			n++
		}
	}
	return n
}

func (a *app) tourIndex() int {
	n := 0
	for i := range a.tourStep {
		if a.pillShown(i) {
			n++
		}
	}
	return n
}

// pillIcon is the icon of the pill's button i, as it shows now.
func (a *app) pillIcon(i int) *ui.SVG {
	switch i {
	case pillStar:
		if a.card != nil && a.card.Card.Starred {
			return iconStarFill
		}
		return iconStar
	case pillUndo:
		return iconUndo
	case pillLock:
		if a.locked {
			return iconLock
		}
		return iconUnlock
	}
	return iconDots
}
