package main

import (
	"time"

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
	if a.screen == screenStudy && !a.guide && a.lib.Setting(tourSeen) != "1" {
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
func (a *app) tourView(c *ui.Context, p palette) {
	if !a.touring || a.guide {
		return
	}
	// With no card on the page, half the pill is gone: wait for a session
	// with one.
	if a.card == nil {
		a.touring = false
		return
	}
	// Skip the buttons not on the page (撤销 while going through the
	// starred words).
	for a.tourStep < pillButtons && !a.pillShown(a.tourStep) {
		a.tourStep++
	}
	if a.tourStep >= pillButtons {
		a.endTour()
		return
	}
	r := a.pill[a.tourStep].Bounds(c)
	if r.W == 0 {
		// Laid out in the next frame.
		c.After(16 * time.Millisecond)
		return
	}
	winW, winH := c.Size()
	step := a.tourStep
	ui.Overlay(c, func() {
		root := ui.Box(c.Key("tour")).Absolute().Left(0).Top(0).Size(winW, winH).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0}, Animation: &ui.Animation{Duration: 220 * time.Millisecond}})
		move := ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.12}}
		// The light glides from one button to the next.
		cx := root.AnimateTo("x", r.X+r.W/2, move)
		cy := root.AnimateTo("y", r.Y+r.H/2, move)
		root.Children(func() {
			// The dim; a tap on it goes on.
			dim := ui.ButtonBase(c.Key("tour-dim")).Absolute().Left(0).Top(0).Size(winW, winH).
				Background(ui.RGBA(0, 0, 0, 0.6)).FocusRing(false).Label("下一个按钮")
			if dim.Clicked() {
				a.tourNext()
			}
			// The lit button: drawn again on a white disc above the dim,
			// with a soft halo.
			const d = 48
			lit := ui.ButtonBase(c.Key("tour-lit")).Absolute().Left(cx-d/2).Top(cy-d/2).Size(d, d).Radius(d/2).
				Center().Background(p.raised).TextColor(p.ink).FocusRing(false).Label(tourSteps[step].title).
				Shadow(0, 0, 0, 6, ui.RGBA(255, 255, 255, 0.28))
			lit.Children(func() { ui.Icon(c, a.pillIcon(step)).Size(20, 20) })
			if lit.Clicked() {
				a.tourNext()
			}
			// The caret, pointing up at it.
			ui.Box(c.Key("caret")).Absolute().Left(cx-7).Top(cy+d/2+11).Size(14, 14).Rotate(45).Background(p.raised)
			// The bubble, below the button, kept inside the window.
			bw := min(300, winW-32)
			bx := min(max(16, cx-bw+44), winW-bw-16)
			bubble := ui.Column(c.Key("bubble")).Absolute().Left(bx).Top(cy+d/2+16).Width(bw).
				Padding(16, 18, 14, 18).Radius(18).Background(p.raised).Gap(6).
				Shadow(0, 8, 28, -6, ui.RGBA(0, 0, 0, 0.35))
			bubble.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tourSteps[step].title).FontSize(16).FontWeight(700).Grow(1)
					ui.Textf(c, "%d / %d", a.tourIndex()+1, a.tourCount()).FontSize(12).FontFeatures("tnum").TextColor(p.sub)
				})
				ui.Text(c, tourSteps[step].body).FontSize(14).LineHeight(1.45).TextColor(p.subtle).Wrap()
				ui.Row(c).Gap(8).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
					last := a.tourIndex()+1 == a.tourCount()
					if !last {
						skip := ui.ButtonBase(c.Key("tour-skip")).Height(34).Padding(0, 14).Radius(17).Center().TextColor(p.sub).Label("跳过")
						respond(skip, ui.Transparent, p.hover, 0.97)
						skip.Children(func() { ui.Text(c, "跳过").FontSize(14).FontWeight(500) })
						if skip.Clicked() {
							a.endTour()
						}
					}
					label := "下一个"
					if last {
						label = "知道了"
					}
					ok := ui.ButtonBase(c.Key("tour-ok")).Height(34).Padding(0, 16).Radius(17).Center().TextColor(p.onSolid).Label(label)
					respond(ok, p.solid, p.solidHover, 0.97)
					ok.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(600) })
					if ok.Clicked() {
						a.tourNext()
					}
				})
			})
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
