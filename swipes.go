package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"douyin_word/internal/library"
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
func (a *app) swipeSettings(c *ui.Context, p palette) {
	m := a.ways()
	card(c.Key("swipe-stage"), p).Padding(10).Margin(14, 0, 0, 0).Children(func() {
		ui.Column(c).Radius(18).Background(p.raised).Padding(18, 8).AlignItems(ui.Center).Gap(12).Children(func() {
			a.swipeChoice(c, p, m, dirUp)
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				a.swipeChoice(c, p, m, dirLeft)
				ui.Column(c).Size(92, 118).Radius(18).Background(p.card).Center().Gap(6).
					Shadow(0, 6, 18, -8, p.shade.Alpha(0.8)).Children(func() {
					ui.Text(c, "cabeça").Font(serif).FontSize(19)
					ui.Box(c).Size(28, 1).Background(p.line)
					ui.Text(c, "头").FontSize(13).TextColor(p.subtle)
				})
				a.swipeChoice(c, p, m, dirRight)
			})
			a.swipeChoice(c, p, m, dirDown)
		})
	})

	group(c, p, "预设", func() {
		custom := true
		for i, pr := range presets {
			if i > 0 {
				rule(c.Key(fmt.Sprint("pr", i)), p)
			}
			on := m == pr.m
			custom = custom && !on
			b := ui.ButtonBase(c.Key(fmt.Sprint("preset", i))).Height(54).Gap(12).AlignItems(ui.Center).Margin(0, -8).Padding(0, 8).
				Radius(12).FocusRing(false).Label(pr.name)
			respond(b, ui.Transparent, p.hover, 0.99)
			b.Children(func() {
				miniCross(c, p, pr.m)
				ui.Text(c, pr.name).FontSize(15).FontWeight(500).Grow(1).Basis(0).SingleLine()
				checkMark(c, p, on)
			})
			if b.Clicked() {
				a.setSwipes(pr.m)
			}
		}
		// 自定义: the user's own map, the one in use or the last they made.
		rule(c.Key("pr-custom"), p)
		own, has := a.customWays()
		if custom {
			own, has = m, true
		}
		b := ui.ButtonBase(c.Key("custom")).Height(54).Gap(12).AlignItems(ui.Center).Margin(0, -8).Padding(0, 8).
			Radius(12).FocusRing(false).Label("自定义")
		respond(b, ui.Transparent, p.hover, 0.99)
		b.Children(func() {
			if has {
				miniCross(c, p, own)
			} else {
				ui.Box(c).Size(30, 30).Radius(9).Background(p.raised).Center().TextColor(p.sub).Children(func() {
					ui.Icon(c, iconPlus).Size(14, 14)
				})
			}
			ui.Text(c, "自定义").FontSize(15).FontWeight(500).Grow(1).Basis(0)
			checkMark(c, p, custom)
		})
		if b.Clicked() && !custom {
			if has {
				a.setSwipes(own)
			} else {
				c.Toast("点上面的方向，换成别的答案")
			}
		}
	})

	group(c, p, "演示", func() {
		if entryRow(c.Key("swipe-demo"), p, iconPlay, "看看怎么刷", "").Clicked() {
			a.openGuide()
		}
	})
}

// miniCross is a map drawn small: a dot each way, in its answer's colour.
func miniCross(c *ui.Context, p palette, m swipeMap) {
	ui.Box(c).Size(30, 30).Radius(9).Background(p.raised).Children(func() {
		for _, d := range dirs {
			dot := ui.Box(c.Key(fmt.Sprint("dot", d))).Absolute().Size(8, 8).Radius(4).Background(p.rating(m[d]))
			switch d {
			case dirUp:
				dot.Top(4).Left(11)
			case dirDown:
				dot.Bottom(4).Left(11)
			case dirLeft:
				dot.Left(4).Top(11)
			case dirRight:
				dot.Right(4).Top(11)
			}
		}
	})
}

// checkMark is the green tick of the row chosen, or room for it.
func checkMark(c *ui.Context, p palette, on bool) {
	ui.Box(c).Size(22, 22).Radius(11).Center().Children(func() {
		if on {
			ui.Box(c).Size(22, 22).Radius(11).Center().Background(p.accent).TextColor(p.onAccent).Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12)
			})
		}
	})
}

// swipeChoice is a way's answer as a pill in its colour, the arrow first;
// a tap opens a menu of the four answers.
func (a *app) swipeChoice(c *ui.Context, p palette, m swipeMap, d dir) {
	r := m[d]
	col := p.rating(r)
	b := ui.ButtonBase(c.Key(fmt.Sprint("swipe", d))).Height(36).Padding(0, 12, 0, 11).Gap(5).Radius(18).
		AlignItems(ui.Center).TextColor(p.onRating(r)).Label(d.label() + " " + r.Label())
	respond(b, col, col.MixOklab(p.ink, 0.12), 0.95)
	b.Children(func() {
		ui.Icon(c, d.arrow()).Size(15, 15)
		ui.Text(c, r.Label()).FontSize(14.5).FontWeight(700)
		ui.Row(c).Opacity(0.7).Children(func() { ui.Icon(c, iconUpDown).Size(11, 11) })
	})
	b.PopoverMenuButton(func(menu *ui.Menu) {
		for _, x := range []library.Rating{library.Good, library.Again, library.Easy, library.Hard} {
			if menu.Item(d.label() + " " + x.Label()).Checked(x == r).Chosen() {
				next := m.with(d, x)
				a.setSwipes(next)
				if !next.preset() {
					a.lib.SetSetting(settingCustomSwipes, next.String())
				}
			}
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
	a.guide = true
	a.guideStart = time.Time{}
}

// guideSheet shows how to study, rising from the bottom: a small card that
// shows each gesture in turn, the answers by the stage's edges, one line,
// and the way to start.
func (a *app) guideSheet(c *ui.Context, p palette) {
	was := a.guide
	m := a.ways()
	// The sheet is as tall as what it holds, on any window.
	const need = 470
	_, winH := c.Size()
	detent := float32(0.9)
	if winH > 0 {
		detent = min(0.9, max(0.4, need/winH))
	}
	mobile.Sheet(c, &a.guide, mobile.SheetOptions{Detents: []float32{detent}, Label: "怎么刷", Background: &p.bg}, func() {
		if a.guideStart.IsZero() {
			a.guideStart = c.Now()
		}
		step, out, next := demoAt(c.Now().Sub(a.guideStart))
		c.After(next)
		ui.Scroll(c).Grow(1).Basis(0).Children(func() {
			ui.Column(c).Padding(4, 22, 28, 22).Children(func() {
				a.guideDemo(c, p, m, step, out)
				ui.Text(c, "点一下看答案，往哪边滑就是哪个答案").FontSize(17).FontWeight(600).LetterSpacing(-0.2).
					TextAlign(ui.Center).Wrap().Margin(22, 0, 0, 0)
				label := "知道了"
				if a.screen == screenStudy {
					label = "知道了，开始刷"
				}
				ok := ui.ButtonBase(c.Key("guide-ok")).Height(50).Radius(25).Center().TextColor(p.onSolid).Label(label).Margin(22, 0, 0, 0)
				respond(ok, p.solid, p.solidHover, 0.98)
				ok.Children(func() { ui.Text(c, label).FontSize(15).FontWeight(600) })
				if ok.Clicked() {
					a.closeGuide()
				}
			})
		})
	})
	// Dragged away or tapped outside: seen as well.
	if was && !a.guide {
		a.closeGuide()
	}
}

// guideDemo is the demo: a small card on a gray stage, the answers' names
// by the stage's edges, and a finger that taps it and drags it out.
func (a *app) guideDemo(c *ui.Context, p palette, m swipeMap, step int, out bool) {
	const stageH = 260
	stage := card(c.Key("demo"), p).Height(stageH).Center()
	var target ui.Point
	if step >= 0 && out {
		u := dirs[step].unit()
		target = ui.Point{X: u.X * 58, Y: u.Y * 44}
	}
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.16}}
	x := stage.AnimateTo("x", target.X, spring)
	y := stage.AnimateTo("y", target.Y, spring)
	flipped := stage.AnimateTo("flip", b2f(step == -1 && out || step >= 0), ui.Snappy)
	press := stage.AnimateTo("press", b2f(out), ui.Animation{Duration: 160 * time.Millisecond})
	var active dir = -1
	if step >= 0 && out {
		active = dirs[step]
	}
	stage.Children(func() {
		// The answers by the edges, the one being given strong.
		for _, d := range dirs {
			r := m[d]
			on := d == active
			col := p.rating(r)
			lab := ui.Row(c.Key(fmt.Sprint("lab", d))).Absolute().Gap(4).AlignItems(ui.Center)
			switch d {
			case dirUp:
				lab.Top(14).Left(0).Right(0).Justify(ui.Center)
			case dirDown:
				lab.Bottom(14).Left(0).Right(0).Justify(ui.Center)
			case dirLeft:
				lab.Left(16).Top(0).Bottom(0)
			case dirRight:
				lab.Right(16).Top(0).Bottom(0)
			}
			o := lab.AnimateTo("o", 0.55+0.45*b2f(on), ui.Animation{Duration: 180 * time.Millisecond})
			lab.Opacity(o).Children(func() {
				ui.Row(c).TextColor(col).Children(func() { ui.Icon(c, d.arrow()).Size(14, 14) })
				ui.Text(c, r.Label()).FontSize(14).FontWeight(700).TextColor(col)
			})
		}
		// The card.
		cardW, cardH := float32(108), float32(132)
		mini := ui.Column(c.Key("mini")).Size(cardW, cardH).Radius(18).Background(p.raised).Center().Gap(6).
			Translate(x, y).Shadow(0, 4+6*press, 14+10*press, -4, p.shade.Alpha(0.6+0.4*press)).Clip()
		mini.Children(func() {
			ui.Text(c, "cabeça").Font(serif).FontSize(19)
			ui.Box(c).Height(1).Width(36 * flipped).Background(p.line).Opacity(flipped)
			ui.Text(c, "头 · s.f.").FontSize(12).TextColor(p.subtle).Opacity(flipped)
			if active >= 0 {
				r := m[active]
				along := min(1, (abs(x)+abs(y))/44)
				e := ui.Box(c).Absolute().Background(p.rating(r)).Radius(2).Opacity(along)
				switch active {
				case dirUp:
					e.Top(0).Left(18).Right(18).Height(4)
				case dirDown:
					e.Bottom(0).Left(18).Right(18).Height(4)
				case dirLeft:
					e.Left(0).Top(22).Bottom(22).Width(4)
				case dirRight:
					e.Right(0).Top(22).Bottom(22).Width(4)
				}
			}
		})
		// The finger: a soft ring by the card's lower corner, clear of its
		// words, pressed while it drags.
		ring := float32(28) - 6*press
		ui.Box(c.Key("finger")).Absolute().Size(ring, ring).Radius(ring/2).
			LeftPercent(50).Top(stageH/2+cardH/2-ring/2-16).Translate(x-ring/2+cardW/2-22, y).
			Background(p.ink.Alpha(0.1+0.1*press)).Border(2, p.ink.Alpha(0.18+0.2*press)).
			Opacity(0.25 + 0.75*press)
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
