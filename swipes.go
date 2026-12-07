package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"flick/internal/library"
)

// Swipe directions
//------------------------------------------------------------------

// dir is a way the card can be swiped.
type dir int

const (
	dirUp dir = iota
	dirDown
	dirLeft
	dirRight
)

// dirs are the four ways, in the order the guide and 设置 show them.
var dirs = []dir{dirUp, dirLeft, dirRight, dirDown}

func (d dir) label() string { return [...]string{"上滑", "下滑", "左滑", "右滑"}[d] }

// key is the arrow key that answers as a swipe this way does.
func (d dir) key() ui.Key { return [...]ui.Key{ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight}[d] }

// unit is a step of one point this way.
func (d dir) unit() ui.Point {
	return [...]ui.Point{{Y: -1}, {Y: 1}, {X: -1}, {X: 1}}[d]
}

func (d dir) arrow() *ui.SVG {
	return [...]*ui.SVG{iconArrowUp, iconArrowDown, iconArrowLeft, iconArrowRight}[d]
}

// swipeMap is the answer each way gives, indexed by dir: each answer
// once.
type swipeMap [4]library.Rating

// settingSwipes keeps the map as four digits, the ratings of up, down,
// left and right: "3214" is the first preset's. settingCustomSwipes keeps
// the last map the user made that is no preset, for 自定义 to go back to.
const (
	settingSwipes       = "swipe_map"
	settingCustomSwipes = "swipe_custom"
)

type swipePreset struct {
	name string
	m    swipeMap
}

// presets are the maps 设置 offers in one tap.
var presets = []swipePreset{
	// Douyin's way: up to go on, which is knowing it.
	{"上滑记得", swipeMap{library.Good, library.Hard, library.Again, library.Easy}},
	// Tinder's: right for yes, left for no.
	{"右滑记得", swipeMap{library.Easy, library.Hard, library.Again, library.Good}},
	// Up and down only for the two that matter most.
	{"上记下忘", swipeMap{library.Good, library.Again, library.Hard, library.Easy}},
}

var defaultSwipes = presets[0].m

func (m swipeMap) String() string {
	return fmt.Sprintf("%d%d%d%d", m[0], m[1], m[2], m[3])
}

// valid reports whether the map gives each answer once.
func (m swipeMap) valid() bool {
	seen := map[library.Rating]bool{}
	for _, r := range m {
		if r < library.Again || r > library.Easy || seen[r] {
			return false
		}
		seen[r] = true
	}
	return true
}

// dirOf is the way that gives r.
func (m swipeMap) dirOf(r library.Rating) dir {
	for d, x := range m {
		if x == r {
			return dir(d)
		}
	}
	return dirUp
}

// with gives d the answer r, and the way that gave r the answer d gave:
// the map stays one answer each.
func (m swipeMap) with(d dir, r library.Rating) swipeMap {
	other := m.dirOf(r)
	m[other], m[d] = m[d], r
	return m
}

// ways is the map the library keeps, or the first preset's.
func (a *app) ways() swipeMap {
	if m, ok := parseSwipes(a.lib.Setting(settingSwipes)); ok {
		return m
	}
	return defaultSwipes
}

// customWays is the user's own map, if they made one.
func (a *app) customWays() (swipeMap, bool) {
	return parseSwipes(a.lib.Setting(settingCustomSwipes))
}

func parseSwipes(s string) (swipeMap, bool) {
	var m swipeMap
	if len(s) != 4 {
		return m, false
	}
	for i, ch := range s {
		m[i] = library.Rating(ch - '0')
	}
	return m, m.valid()
}

// preset reports whether m is one of the presets.
func (m swipeMap) preset() bool {
	for _, pr := range presets {
		if pr.m == m {
			return true
		}
	}
	return false
}

func (a *app) setSwipes(m swipeMap) {
	if m == a.ways() {
		return
	}
	if err := a.lib.SetSetting(settingSwipes, m.String()); err != nil {
		a.status = "保存设置失败：" + err.Error()
		return
	}
	mygo.Haptics.Selection()
}

// 设置 › 滑动方向
//------------------------------------------------------------------

// swipeSettings is the 滑动方向 page: the card with each way's answer by
// its edge, a tap on one choosing another; the presets, as a list with a
// small cross of their colours; and the demo.
func (a *app) swipeSettings(p palette) {
	c := ui.Current()
	m := a.ways()
	card(p).Style(style.Padding(10), style.Margin(14, 0, 0, 0)).Children(func() {
		ui.Column().Style(style.Radius(18), style.Background(p.raised), style.Padding(18, 8), style.Align(style.Center), style.Gap(12)).Children(func() {
			a.swipeChoice(p, m, dirUp)
			ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
				a.swipeChoice(p, m, dirLeft)
				ui.Column().Style(size(92, 118)).Style(style.Radius(18), style.Background(p.card), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: -8, Color: p.shade.Alpha(0.8)})).Children(func() {
					ui.Text("cabeça").Style(style.Font(serif), style.FontSize(19))
					ui.Box().Style(size(28, 1)).Style(style.Background(p.line))
					ui.Text("头").Style(style.FontSize(13), style.TextColor(p.subtle))
				})
				a.swipeChoice(p, m, dirRight)
			})
			a.swipeChoice(p, m, dirDown)
		})
	})

	group(p, "预设", func() {
		custom := true
		for i, pr := range presets {
			if i > 0 {
				rule(p)
			}
			on := m == pr.m
			custom = custom && !on
			b := ui.ButtonBase().Key(fmt.Sprint("preset", i)).Style(style.Height(54), style.Gap(12), style.Align(style.Center), style.Margin(0, -8), style.Padding(0, 8), style.Radius(12)).FocusRing(false).Label(pr.name)
			b.Style(respond(style.Transparent, p.hover, 0.99))
			b.Children(func() {
				miniCross(p, pr.m)
				ui.Text(pr.name).Style(style.FontSize(15), style.FontWeight(500), style.Grow(1), style.Basis(0), style.SingleLine(true))
				checkMark(p, on)
			})
			b.OnClick(a.on(func() { a.setSwipes(pr.m) }))
		}
		// 自定义: the user's own map, the one in use or the last they made.
		rule(p)
		own, has := a.customWays()
		if custom {
			own, has = m, true
		}
		b := ui.ButtonBase().Key("custom").Style(style.Height(54), style.Gap(12), style.Align(style.Center), style.Margin(0, -8), style.Padding(0, 8), style.Radius(12)).FocusRing(false).Label("自定义")
		b.Style(respond(style.Transparent, p.hover, 0.99))
		b.Children(func() {
			if has {
				miniCross(p, own)
			} else {
				ui.Box().Style(size(30)).Style(style.Radius(9), style.Background(p.raised), style.Align(style.Center), style.Justify(style.Center), style.TextColor(p.sub)).Children(func() {
					ui.Icon(iconPlus).Style(size(14))
				})
			}
			ui.Text("自定义").Style(style.FontSize(15), style.FontWeight(500), style.Grow(1), style.Basis(0))
			checkMark(p, custom)
		})
		// Read again as it is clicked: the map kept may have changed since.
		b.OnClick(a.on(func() {
			m := a.ways()
			for _, pr := range presets {
				if m == pr.m {
					if own, has := a.customWays(); has {
						a.setSwipes(own)
					} else {
						c.Toast("点上面的方向，换成别的答案")
					}
					return
				}
			}
		}))
	})

	group(p, "演示", func() {
		entryRow(p, iconPlay, "看看怎么刷", "").OnClick(a.on(a.openGuide))
	})
}

// miniCross is a map drawn small: a dot each way, in its answer's colour.
func miniCross(p palette, m swipeMap) {
	ui.Box().Style(size(30)).Style(style.Radius(9), style.Background(p.raised)).Children(func() {
		for _, d := range dirs {
			var at style.Attr
			switch d {
			case dirUp:
				at = style.Of(style.Top(4), style.Left(11))
			case dirDown:
				at = style.Of(style.Bottom(4), style.Left(11))
			case dirLeft:
				at = style.Of(style.Left(4), style.Top(11))
			case dirRight:
				at = style.Of(style.Right(4), style.Top(11))
			}
			ui.Box().Key(fmt.Sprint("dot", d)).Style(absolute, size(8), style.Radius(4), style.Background(p.rating(m[d])), at)
		}
	})
}

// checkMark is the green tick of the row chosen, or room for it.
func checkMark(p palette, on bool) {
	ui.Box().Style(size(22)).Style(style.Radius(11), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if on {
			ui.Box().Style(size(22)).Style(style.Radius(11), style.Align(style.Center), style.Justify(style.Center), style.Background(p.accent), style.TextColor(p.onAccent)).Children(func() {
				ui.Icon(iconCheck).Style(size(12))
			})
		}
	})
}

// swipeChoice is a way's answer as a pill in its colour, the arrow first;
// a tap opens a menu of the four answers.
func (a *app) swipeChoice(p palette, m swipeMap, d dir) {
	r := m[d]
	col := p.rating(r)
	b := ui.ButtonBase().Key(fmt.Sprint("swipe", d)).Style(style.Height(36), style.Padding(0, 12, 0, 11), style.Gap(5), style.Radius(18), style.Align(style.Center), style.TextColor(p.onRating(r))).Label(d.label() + " " + r.Label())
	b.Style(respond(col, col.MixOklab(p.ink, 0.12), 0.95))
	b.Children(func() {
		ui.Icon(d.arrow()).Style(size(15))
		ui.Text(r.Label()).Style(style.FontSize(14.5), style.FontWeight(700))
		ui.Row().Style(style.Opacity(0.7)).Children(func() { ui.Icon(iconUpDown).Style(size(11)) })
	})
	b.PopoverMenuButton(func(menu *ui.Menu) {
		for _, x := range []library.Rating{library.Good, library.Again, library.Easy, library.Hard} {
			menu.Item(d.label() + " " + x.Label()).Checked(x == r).OnClick(a.on(func() {
				next := m.with(d, x)
				a.setSwipes(next)
				if !next.preset() {
					a.lib.SetSetting(settingCustomSwipes, next.String())
				}
			}))
		}
	})
}

// The guide
//------------------------------------------------------------------

// The guide's demo plays in steps: a tap that flips the card, then a
// swipe each way, the card going out a little with its answer's colour
// and label and coming back; then again.
const (
	demoTap   = 1600 * time.Millisecond
	demoSwipe = 1500 * time.Millisecond
)

// demoAt is what the demo shows t after it started: -1 for the tap, else
// the way the card is being swiped; and whether it is out, as opposed to
// resting or coming back.
func demoAt(t time.Duration) (step int, out bool, next time.Duration) {
	cycle := demoTap + 4*demoSwipe
	t %= cycle
	if t < demoTap {
		return -1, t > 300*time.Millisecond && t < 1100*time.Millisecond, nextIn(t, demoTap, 300*time.Millisecond, 1100*time.Millisecond)
	}
	t -= demoTap
	i := int(t / demoSwipe)
	in := t % demoSwipe
	return i, in > 250*time.Millisecond && in < 1050*time.Millisecond, nextIn(in, demoSwipe, 250*time.Millisecond, 1050*time.Millisecond)
}

// nextIn is how long from t until the next of the marks, or the step's end.
func nextIn(t, end time.Duration, marks ...time.Duration) time.Duration {
	for _, m := range marks {
		if t < m {
			return m - t
		}
	}
	return end - t
}

func (a *app) openGuide() {
	a.guide.Set(true)
}

// guideSheet shows how to study, rising from the bottom over the page at
// path while when is true: a small card that shows each gesture in turn,
// the answers by the stage's edges, one line, and the way to start.
func (a *app) guideSheet(path string, when func() bool) {
	c := ui.Current()
	// Each page has its sheet: only the one of the page shown opens.
	open := ui.NewSignal(false)
	ui.Watch(func() bool {
		a.ver.Get()
		return a.guide.Get() && a.nav.Path() == path && when()
	}, func(v, _ bool) { open.Set(v) })
	// Dragged away or tapped outside: seen as well.
	ui.Watch(open.Get, func(v, was bool) {
		if was && !v && a.guide.Peek() {
			a.closeGuide()
			a.bump()
		}
	})
	// The sheet is as tall as what it holds, on any window.
	const need = 470
	detent := float32(0.9)
	if winH := c.Size().Peek().Height; winH > 0 {
		detent = min(0.9, max(0.4, need/winH))
	}
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{detent}, Label: "怎么刷", Background: style.Palette.Background}, func() {
		ui.DynamicOn(func() bool { return ui.Current().Theme().Dark }, func(dark bool) {
			p := colors(dark)
			ui.ScrollView().Style(grow).Children(func() {
				ui.Column().Style(style.Padding(4, 22, 28, 22)).Children(func() {
					a.guideDemo(p)
					ui.Text("点一下看答案，往哪边滑就是哪个答案").Style(style.FontSize(17), style.FontWeight(600), style.LetterSpacing(-0.2),
						style.TextAlign(style.Center), style.Wrap(true), style.Margin(22, 0, 0, 0))
					label := func() string {
						a.ver.Get()
						if a.screen == screenStudy {
							return "知道了，开始刷"
						}
						return "知道了"
					}
					ui.ButtonBase().Key("guide-ok").Label(label).
						Style(style.Height(50), style.Radius(25), centered, style.TextColor(p.onSolid), style.Margin(22, 0, 0, 0), respond(p.solid, p.solidHover, 0.98)).
						OnClick(a.on(a.closeGuide)).
						Children(func() { ui.Text(label).Style(style.FontSize(15), style.FontWeight(600)) })
				})
			})
		})
	})
}

// demo is where the guide's demo is: -1 for the tap, else the way the
// card is being swiped; and whether it is out.
type demo struct {
	step int
	out  bool
}

// guideDemo is the demo: a small card on a gray stage, the answers' names
// by the stage's edges, and a finger that taps it and drags it out. It
// plays from when it shows, a step at a time.
func (a *app) guideDemo(p palette) {
	c := ui.Current()
	m := a.ways()
	start := c.Now()
	step, out, next := demoAt(0)
	phase := ui.NewSignal(demo{step, out})
	var cancel func()
	var tick func()
	tick = func() {
		step, out, next := demoAt(c.Now().Sub(start))
		phase.Set(demo{step, out})
		cancel = c.After(next, tick)
	}
	cancel = c.After(next, tick)
	ui.OnCleanup(func() { cancel() })

	active := func() dir {
		if ph := phase.Get(); ph.step >= 0 && ph.out {
			return dirs[ph.step]
		}
		return -1
	}
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.16}}
	x := ui.AnimateTo(func() float32 {
		if d := active(); d >= 0 {
			return d.unit().X * 58
		}
		return 0
	}, spring)
	y := ui.AnimateTo(func() float32 {
		if d := active(); d >= 0 {
			return d.unit().Y * 44
		}
		return 0
	}, spring)
	flipped := ui.AnimateTo(func() float32 {
		ph := phase.Get()
		return b2f(ph.step == -1 && ph.out || ph.step >= 0)
	}, ui.Snappy)
	press := ui.AnimateTo(func() float32 { return b2f(phase.Get().out) }, ui.Animation{Duration: 160 * time.Millisecond})

	const stageH = 260
	card(p).Key("demo").Style(style.Height(stageH), centered).Children(func() {
		// The answers by the edges, the one being given strong.
		for _, d := range dirs {
			r := m[d]
			col := p.rating(r)
			var at style.Attr
			switch d {
			case dirUp:
				at = style.Of(style.Top(14), style.Left(0), style.Right(0), style.Justify(style.Center))
			case dirDown:
				at = style.Of(style.Bottom(14), style.Left(0), style.Right(0), style.Justify(style.Center))
			case dirLeft:
				at = style.Of(style.Left(16), style.Top(0), style.Bottom(0))
			case dirRight:
				at = style.Of(style.Right(16), style.Top(0), style.Bottom(0))
			}
			o := ui.AnimateTo(func() float32 { return 0.55 + 0.45*b2f(active() == d) }, ui.Animation{Duration: 180 * time.Millisecond})
			ui.Row().Key(fmt.Sprint("lab", d)).Style(absolute, style.Gap(4), style.Align(style.Center), at, style.Opacity(o.Get)).Children(func() {
				ui.Row().Style(style.TextColor(col)).Children(func() { ui.Icon(d.arrow()).Style(size(14)) })
				ui.Text(r.Label()).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(col))
			})
		}
		// The card.
		cardW, cardH := float32(108), float32(132)
		ui.Column().Key("mini").Style(size(cardW, cardH), style.Radius(18), style.Background(p.raised), centered, style.Gap(6),
			style.X(x.Get), style.Y(y.Get), style.Overflow(style.Clip),
			style.Shadow(func() style.BoxShadow {
				pr := press.Get()
				return style.BoxShadow{Y: 4 + 6*pr, Blur: 14 + 10*pr, Spread: -4, Color: p.shade.Alpha(0.6 + 0.4*pr)}
			})).
			Children(func() {
				ui.Text("cabeça").Style(style.Font(serif), style.FontSize(19))
				ui.Box().Style(style.Height(1), style.Width(func() float32 { return 36 * flipped.Get() }), style.Background(p.line), style.Opacity(flipped.Get))
				ui.Text("头 · s.f.").Style(style.FontSize(12), style.TextColor(p.subtle), style.Opacity(flipped.Get))
				ui.DynamicOn(active, func(d dir) {
					if d < 0 {
						return
					}
					var at style.Attr
					switch d {
					case dirUp:
						at = style.Of(style.Top(0), style.Left(18), style.Right(18), style.Height(4))
					case dirDown:
						at = style.Of(style.Bottom(0), style.Left(18), style.Right(18), style.Height(4))
					case dirLeft:
						at = style.Of(style.Left(0), style.Top(22), style.Bottom(22), style.Width(4))
					case dirRight:
						at = style.Of(style.Right(0), style.Top(22), style.Bottom(22), style.Width(4))
					}
					ui.Box().Style(absolute, style.Background(p.rating(m[d])), style.Radius(2), at,
						style.Opacity(func() float32 { return min(1, (abs(x.Get())+abs(y.Get()))/44) }))
				})
			})
		// The finger: a soft ring by the card's lower corner, clear of its
		// words, pressed while it drags.
		ring := func() float32 { return 28 - 6*press.Get() }
		ui.Box().Key("finger").Style(absolute, style.Width(ring), style.Height(ring),
			style.Radius(func() float32 { return ring() / 2 }),
			style.Left(style.Percent(50)), style.Top(func() float32 { return stageH/2 + cardH/2 - ring()/2 - 16 }),
			style.X(func() float32 { return x.Get() - ring()/2 + cardW/2 - 22 }), style.Y(y.Get),
			style.Background(func() style.Color { return p.ink.Alpha(0.1 + 0.1*press.Get()) }),
			style.BorderWidth(2), style.BorderColor(func() style.Color { return p.ink.Alpha(0.18 + 0.2*press.Get()) }),
			style.Opacity(func() float32 { return 0.25 + 0.75*press.Get() }))
	})
}

// describe is a map as one line: "上滑记得 · 左滑忘了 · …".
func (m swipeMap) describe() string {
	var parts []string
	for _, d := range dirs {
		parts = append(parts, d.label()+m[d].Label())
	}
	return strings.Join(parts, " · ")
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
