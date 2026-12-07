package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/cardview"
	"flick/internal/library"
)

// The views are MyGo's widgets in the palette of style.go, laid out as
// the "Articles" reading app lays out its pages: a large bold title over
// the date, gray cards that each draw one figure, a feed below them, black
// pills that start things (home.go, stats.go). The card's four coloured
// edges are the four swipes. Draggable moves and throws the card; mobile's
// swipe rows delete decks, and its sheet holds the guide.

// progress is a thin rounded track, filled green as far as frac.
func progress(frac float64, label string, p palette) ui.Element {
	return ui.ProgressBar(frac).Label(label).Style(style.Height(4), style.Radius(2), style.TextColor(p.accent), style.Background(p.track))
}

// Study
//------------------------------------------------------------------

func (a *app) studyView() {
	c := ui.Current()
	// Locked, the system's back (Android's swipe from a screen edge)
	// returns here at once (shell.go); iOS's swipe from the edge is the
	// router's only while it slides pages.
	ui.Watch(func() bool {
		a.ver.Get()
		return a.locked
	}, func(locked, _ bool) {
		if locked {
			a.nav.Transition = ui.PageFade
		} else {
			a.nav.Transition = ui.PageAuto
		}
	})
	ui.Shortcut(0, ui.KeySpace, a.on(a.flip))
	ui.Shortcut(0, ui.KeyEnter, a.on(a.flip))
	// The arrow keys answer as the swipes their way do.
	for _, d := range dirs {
		ui.Shortcut(0, d.key(), a.on(func() {
			if a.locked {
				c.Toast("已锁定")
				return
			}
			a.rate(a.ways()[d])
		}))
	}
	ui.Shortcut(ui.Cmd, ui.KeyZ, a.on(a.undo))
	ui.Shortcut(0, ui.KeyEscape, a.on(func() {
		switch {
		case a.guide.Peek():
			a.closeGuide()
		case a.touring:
			a.endTour()
		case a.locked:
			c.Toast("已锁定")
		default:
			a.back()
		}
	}))

	studying := func() bool {
		a.ver.Get()
		return a.screen == screenStudy && !a.busy
	}
	ui.Show(studying, func() {
		// On a tablet the page keeps to a card's width, in the middle.
		ui.Column().Style(fill, style.Align(style.Center)).Children(func() {
			ui.Column().Style(grow, style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
				a.live(a.studyHeader)
				ui.Column().Style(grow, style.Padding(16, pagePad, 26, pagePad)).Children(func() {
					// The next card steps forward from behind the one that
					// went; the summary takes the card's place at the end.
					ui.DynamicOn(func() cardKey {
						a.ver.Get()
						dark := ui.Current().Theme().Dark
						if a.card == nil {
							return cardKey{dark: dark}
						}
						return cardKey{a.card.Card.ID, a.answered, dark}
					}, func(k cardKey) {
						if k.id == 0 {
							a.doneView()
							return
						}
						a.cardView()
					})
				})
			})
		})
	})
	a.guideSheet("/study", func() bool { return true })
	a.tourView()
}

// cardKey tells the cards of a session apart: a card seen again is
// another.
type cardKey struct {
	id       int64
	answered int
	// dark makes the card again in the other theme's palette.
	dark bool
}

// studyHeader is the top of the study page, as the Articles header: a
// round button back, the deck and where the session is in the middle,
// undo and help in one gray pill; and the session's progress under it.
func (a *app) studyHeader(p palette) {
	left := a.counts.Total()
	ui.Row().Style(style.Padding(16, pagePad, 0, pagePad), style.Gap(10), style.Align(style.Center)).Children(func() {
		circle(iconBack, "返回", 40, p.fill, p).OnClick(a.on(a.back))
		ui.Column().Style(grow, style.MinWidth(0), style.Align(style.Center), style.Gap(1)).Children(func() {
			ui.Text(a.deckName()).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			sub := style.Of(style.FontSize(12.5), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(p.sub))
			switch {
			case a.cramMode:
				ui.Textf("记住 %d / %d", a.cramKnown, a.cramTotal).Style(sub)
			case a.card != nil:
				ui.Textf("%d / %d", a.answered+1, a.answered+left).Style(sub)
			}
		})
		ui.Row().Style(style.Height(40), style.Radius(999), style.Background(p.fill), style.Padding(0, 4)).Children(func() {
			if a.card != nil {
				star, label, col := iconStar, "收藏这张", p.ink
				if a.card.Card.Starred {
					star, label, col = iconStarFill, "取消收藏", p.hard
				}
				half(star, label, p).Ref(&a.pill[pillStar]).Style(style.TextColor(col)).OnClick(a.on(func() {
					on := !a.card.Card.Starred
					a.setStarred(a.card.Card.ID, on)
					a.card.Card.Starred = on
				}))
			}
			if !a.cramMode {
				half(iconUndo, "撤销", p).Ref(&a.pill[pillUndo]).OnClick(a.on(a.undo))
			}
			if a.card != nil {
				lock, label, col := iconUnlock, "锁定", p.ink
				if a.locked {
					lock, label, col = iconLock, "解锁", p.accent
				}
				half(lock, label, p).Ref(&a.pill[pillLock]).Style(style.TextColor(col)).OnClick(a.on(func() { a.setLocked(!a.locked) }))
			}
			half(iconDots, "更多", p).Ref(&a.pill[pillMore]).PopoverMenuButton(func(m *ui.Menu) {
				m.Item("怎么刷").OnClick(a.on(a.openGuide))
				m.Item("这些按钮是干嘛的").Disabled(a.card == nil).OnClick(a.on(a.startTour))
				m.Item("暂停这张（不再出现）").Disabled(a.card == nil).OnClick(a.on(a.suspendCurrent))
			})
		})
	})
	frac := 0.0
	switch {
	case a.cramMode && a.cramTotal > 0:
		frac = float64(a.cramKnown) / float64(a.cramTotal)
	case a.answered+left > 0:
		frac = float64(a.answered) / float64(a.answered+left)
	}
	progress(frac, "这次的进度", p).Style(style.Margin(16, pagePad, 0, pagePad))
}

// deckName is the last part of the deck's name.
func (a *app) deckName() string {
	name := a.deck.Name
	if i := strings.LastIndex(name, "::"); i >= 0 {
		name = name[i+2:]
	}
	return name
}

// cardView is the card: MyGo's Draggable moves it with the pointer and
// throws it; snap sends it away in a rating's direction or back. It rests
// flat, as the Articles cards do, and casts a shadow once picked up.
func (a *app) cardView() {
	p := a.pal()
	m := a.ways()
	// swipe is the way the card shows swiped, the answer it gives, and
	// how far along it is toward giving it.
	type swipe struct {
		d     dir
		r     library.Rating
		along float32
	}
	swiped := func() swipe {
		d, ok, along := swipeAt(a.shown.Get())
		if !ok {
			return swipe{}
		}
		return swipe{d, m[d], along}
	}
	// A tick on the phone as the drag goes far enough to answer, and again
	// for another answer.
	ui.Watch(func() library.Rating {
		if sw := swiped(); sw.along >= 1 {
			return sw.r
		}
		return 0
	}, func(armed, _ library.Rating) {
		if armed != 0 && armed != a.armed && a.leaving == 0 {
			mygo.Haptics.Selection()
		}
		a.armed = armed
	})
	// Gone: record it and bring the next as soon as it has left the card's
	// place, without waiting for its spring to settle far away.
	gone := func() {
		if a.leaving != 0 && a.offset.Peek() == awayFor(m.dirOf(a.leaving)) {
			a.commit()
			a.bump()
		}
	}
	ui.Watch(func() bool {
		shown, _ := a.shown.Get(), a.offset.Get()
		return a.cardBox.Valid() && offPlace(shown, a.cardBox.Bounds())
	}, func(off, _ bool) {
		if off {
			gone()
		}
	})
	ui.Column().Style(grow, style.Enter(style.Scale(0.92), style.Y(22), style.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: cardIn, Pose: true, Opacity: true, Position: true})).Children(func() {
		// Locked, the card stays where it is: a tap still turns it over,
		// but no drag answers it.
		ui.DynamicOn(func() bool {
			a.ver.Get()
			return a.locked && a.leaving == 0
		}, func(locked bool) {
			opts := ui.DraggableOptions{Snap: a.snap, Shown: a.shown, OnSettle: func(ui.Point) { gone() }}
			if locked {
				opts = ui.DraggableOptions{Bounds: &ui.Rect{}, Rigid: true, Shown: a.shown}
			}
			card := ui.Column().Label("卡片").Ref(&a.cardBox).Draggable(a.offset, opts).
				Style(grow, style.Radius(28), style.Background(p.card), style.Overflow(style.Clip),
					style.When(!locked, style.Cursor(style.CursorGrab)),
					// Flat at rest, as the Articles cards are; picked up, it
					// casts a shadow.
					style.Shadow(func() style.BoxShadow {
						if a.shown.Get() == (ui.Point{}) {
							return style.BoxShadow{Y: 0, Blur: 0, Spread: -8, Color: p.shade.Alpha(0)}
						}
						return style.BoxShadow{Y: 14, Blur: 34, Spread: -8, Color: p.shade}
					}),
					ui.Animate(&ui.Transition{Animation: ui.Snappy, Shadow: true}))
			card.OnClick(a.on(a.flip))
			// While it is swiped, the card's whole edge takes the colour of
			// the answer it gives, stronger and thicker as it goes. The edge
			// is painted over the card rather than set as its border: a
			// border that thickens would lay the card's words out again in
			// every frame of the drag.
			card.DrawOver(func(pt *ui.Painter, box ui.Rect) {
				d, ok, along := swipeAt(a.shown.Peek())
				switch {
				case ok:
					r := m[d]
					pt.Border(box, p.rating(r).Alpha(0.35+0.65*along), 2+2.5*along, 28)
				case p.dark:
					pt.Border(box, p.line, 1, 28)
				}
			})
			ui.Effect(func() {
				a.shown.Get()
				card.Repaint()
			})
			card.Children(func() {
				a.cardContent()
				// While it moves: the answer it points at and when the card
				// returns, in a solid pill by the edge it leaves, which stays
				// on screen.
				ui.DynamicOn(func() dir {
					if sw := swiped(); sw.r != 0 {
						return sw.d
					}
					return -1
				}, func(d dir) {
					if d < 0 || a.card == nil {
						return
					}
					r := m[d]
					// Absolute elements don't align themselves: a box along
					// the edge centers the label.
					var box ui.Element
					switch d {
					case dirUp:
						box = ui.Row().Style(absolute, style.Bottom(22), style.Left(0), style.Right(0), style.Justify(style.Center))
					case dirDown:
						box = ui.Row().Style(absolute, style.Top(22), style.Left(0), style.Right(0), style.Justify(style.Center))
					case dirLeft:
						box = ui.Column().Style(absolute, style.Right(18), style.Top(0), style.Bottom(0), style.Justify(style.Center))
					case dirRight:
						box = ui.Column().Style(absolute, style.Left(18), style.Top(0), style.Bottom(0), style.Justify(style.Center))
					}
					label := a.card.Previews[r-1].Label
					box.Style(style.Opacity(func() float32 { return 0.55 + 0.45*swiped().along })).Children(func() {
						ui.Row().Style(style.Height(38), style.PaddingX(16), style.Gap(6), style.Radius(999), style.Align(style.Center),
							style.Background(p.rating(r)), style.Shadow(style.BoxShadow{Y: 6, Blur: 16, Spread: -6, Color: p.rating(r).Alpha(0.6)})).
							Children(func() {
								ui.Text(r.Label()).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(p.onRating(r)), style.SingleLine(true))
								ui.Text(label).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.onRating(r)), style.FontFeatures("tnum"), style.SingleLine(true))
							})
					})
				})
			})
		})
	})
}

// cardContent is what the card holds, centered in it. It doesn't scroll,
// so that every drag up or down answers, on a phone too: pictures shrink
// to leave the words room, by how tall the card is.
func (a *app) cardContent() {
	box := a.cardBox.Size()
	imgMax := func() float32 {
		a.ver.Get()
		share := float32(0.42)
		if a.flipped {
			share = 0.3
		}
		inner := box.Get().Height - 2
		if inner <= 0 {
			return 260
		}
		return min(260, max(80, inner*share))
	}
	ui.Column().Style(grow, style.Padding(30, 26), style.Gap(14), centered).Children(func() {
		a.live(func(p palette) {
			if a.card == nil {
				return
			}
			if a.cardErr != "" {
				ui.Text("这张卡片显示不了："+a.cardErr).Style(style.TextColor(p.again), style.Wrap(true))
				return
			}
			ui.Column().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
				a.blocks("q", a.card.Question.Blocks, imgMax, p)
			})
		})
		// The answer comes up into place under the question.
		ui.Show(func() bool {
			a.ver.Get()
			return a.flipped && a.card != nil && a.cardErr == ""
		}, func() {
			ui.Column().Style(style.Gap(14), style.Align(style.Center),
				style.Enter(style.Y(14), style.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true})).
				Children(func() {
					a.live(func(p palette) {
						if a.card == nil {
							return
						}
						ui.Box().Style(style.Height(1), style.Width(56), style.Background(p.line), style.Margin(6, 0))
						a.blocks("a", library.AnswerOnly(a.card.Answer.Blocks), imgMax, p)
					})
				})
		})
	})
}

// offPlace reports whether a card moved by d has left its place, of the
// size r, entirely.
func offPlace(d ui.Point, r ui.Rect) bool {
	if r.W == 0 || r.H == 0 {
		return false
	}
	return abs(d.X) > r.W+16 || abs(d.Y) > r.H+16
}

// Card content
//------------------------------------------------------------------

// blocks draws a side of a card: the question in the serif, larger.
// Pictures are at most imgMax tall.
func (a *app) blocks(side string, blocks []cardview.Block, imgMax func() float32, p palette) {
	base := float32(20)
	if side == "q" {
		base = 30
	}
	for i, b := range blocks {
		k := fmt.Sprint(side, i)
		switch b.Kind {
		case cardview.Paragraph:
			spans := make([]ui.Span, len(b.Spans))
			for j, s := range b.Spans {
				spans[j] = a.span(p, s, base*b.Scale)
			}
			t := ui.Spans(spans).Key(k).Style(style.FontSize(base*b.Scale), style.TextAlign(style.Center), style.Wrap(true))
			if side == "q" {
				t.Style(style.Font(serif))
			}
		case cardview.Image:
			if bm := a.bitmap(b.Src); bm != nil {
				ui.Image(bm).Fit(ui.Contain).Key(k).
					Style(style.MaxWidth(style.Percent(100)), style.MaxHeight(imgMax), style.Radius(12))
			}
		case cardview.Sound:
			src := b.Src
			ui.ButtonBase().Key(k).Label("播放 "+src).
				Style(size(40), style.Radius(20), centered, style.TextColor(p.ink), respond(p.raised, p.raised.MixOklab(p.ink, 0.07), 0.9)).
				OnClick(func() { a.play(src) }).
				Children(func() { ui.Icon(iconSound).Style(size(18)) })
		case cardview.Rule:
			ui.Box().Key(k).Style(style.Height(1), style.Width(56), style.Background(p.line), style.Margin(6, 0))
		}
	}
}

func (a *app) span(p palette, s cardview.Span, size float32) ui.Span {
	attrs := []style.Attr{style.Italic(s.Italic), style.Underline(s.Underline), style.Strikethrough(s.Strikethrough)}
	if s.Bold {
		attrs = append(attrs, style.FontWeight(600))
	}
	if s.Small {
		attrs = append(attrs, style.FontSize(size*0.6))
	}
	if col, ok := cssColor(s.Color); ok {
		attrs = append(attrs, style.TextColor(col))
	}
	if s.Muted {
		attrs = append(attrs, style.TextColor(p.sub))
	}
	if s.Cloze {
		attrs = append(attrs, style.TextColor(p.accent), style.FontWeight(600))
	}
	return ui.Span{Text: s.Text, Style: style.Of(attrs...)}
}

var namedColors = map[string]string{
	"red": "#c0392b", "green": "#2e7d32", "blue": "#2563c9", "orange": "#d9731f", "purple": "#7b3fa0",
	"brown": "#8d4f2a", "gray": "#808080", "grey": "#808080", "navy": "#1a237e", "teal": "#00796b",
	"maroon": "#880e4f", "darkred": "#8b0000", "darkgreen": "#006400", "darkblue": "#00008b",
	"crimson": "#c0283c", "magenta": "#ad1457", "fuchsia": "#ad1457",
}

// cssColor reads the colors cards use: #rgb, #rrggbb and common names.
// Black and white, which cards set for Anki's light theme, are left to the
// theme, so that they show in dark mode.
func cssColor(s string) (style.Color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if hex, ok := namedColors[s]; ok {
		s = hex
	}
	switch s {
	case "", "#000", "#000000", "#fff", "#ffffff", "black", "white", "inherit", "initial", "currentcolor":
		return style.Color{}, false
	}
	if strings.HasPrefix(s, "#") && (len(s) == 4 || len(s) == 7) {
		return style.Hex(s), true
	}
	return style.Color{}, false
}
