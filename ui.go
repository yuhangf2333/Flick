package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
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
func progress(c *ui.Context, frac float64, label string, p palette) ui.Element {
	return ui.Progress(c, frac).Height(4).Radius(2).TextColor(p.accent).Background(p.track).Label(label)
}

// Study
//------------------------------------------------------------------

func (a *app) studyView(c *ui.Context, p palette) {
	c.OnWindowShortcut(0, ui.KeySpace, a.flip)
	c.OnWindowShortcut(0, ui.KeyEnter, a.flip)
	// The arrow keys answer as the swipes their way do.
	keys := a.ways()
	for _, d := range dirs {
		c.OnWindowShortcut(0, d.key(), func() {
			if a.locked {
				c.Toast("已锁定")
				return
			}
			a.rate(keys[d])
		})
	}
	c.OnWindowShortcut(ui.Cmd, ui.KeyZ, a.undo)
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		switch {
		case a.guide:
			a.closeGuide()
		case a.touring:
			a.endTour()
		case a.locked:
			c.Toast("已锁定")
		default:
			a.back()
		}
	})
	// Locked, the system's back (Android's swipe from a screen edge) and
	// the keys that go back return here at once (keepLocked); iOS's swipe
	// from the edge is the router's only while it slides pages.
	if a.locked {
		a.nav.Transition = ui.TransitionFade
	} else {
		a.nav.Transition = ui.TransitionAuto
	}

	// On a tablet the page keeps to a card's width, in the middle.
	ui.Column(c).Fill().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).FillWidth().MaxWidth(640).Children(func() {
			left := a.counts.Total()
			// As the Articles header: a round button back, the deck and where the
			// session is in the middle, undo and help in one gray pill.
			ui.Row(c).Padding(16, pagePad, 0, pagePad).Gap(10).AlignItems(ui.Center).Children(func() {
				if circle(c.Key("back"), iconBack, "返回", 40, p.fill, p).Clicked() {
					a.back()
				}
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(1).Children(func() {
					ui.Text(c, a.deckName()).FontSize(14).FontWeight(600).SingleLine()
					switch {
					case a.cramMode:
						ui.Textf(c, "记住 %d / %d", a.cramKnown, a.cramTotal).FontSize(12.5).FontWeight(500).FontFeatures("tnum").TextColor(p.sub)
					case a.card != nil:
						ui.Textf(c, "%d / %d", a.answered+1, a.answered+left).FontSize(12.5).FontWeight(500).FontFeatures("tnum").TextColor(p.sub)
					}
				})
				ui.Row(c).Height(40).Radius(999).Background(p.fill).Padding(0, 4).Children(func() {
					if a.card != nil {
						star, label := iconStar, "收藏这张"
						if a.card.Card.Starred {
							star, label = iconStarFill, "取消收藏"
						}
						s := half(c.Key("star"), star, label, p).Bind(&a.pill[pillStar])
						if a.card.Card.Starred {
							s.TextColor(p.hard)
						}
						if s.Clicked() {
							on := !a.card.Card.Starred
							a.setStarred(a.card.Card.ID, on)
							a.card.Card.Starred = on
						}
					}
					if !a.cramMode && half(c.Key("undo"), iconUndo, "撤销", p).Bind(&a.pill[pillUndo]).Clicked() {
						a.undo()
					}
					if a.card != nil {
						lock, label := iconUnlock, "锁定"
						if a.locked {
							lock, label = iconLock, "解锁"
						}
						l := half(c.Key("lock"), lock, label, p).Bind(&a.pill[pillLock])
						if a.locked {
							l.TextColor(p.accent)
						}
						if l.Clicked() {
							a.setLocked(!a.locked)
						}
					}
					half(c.Key("study-more"), iconDots, "更多", p).Bind(&a.pill[pillMore]).PopoverMenuButton(func(m *ui.Menu) {
						if m.Item("怎么刷").Chosen() {
							a.openGuide()
						}
						if m.Item("这些按钮是干嘛的").Disabled(a.card == nil).Chosen() {
							a.startTour()
						}
						if m.Item("暂停这张（不再出现）").Disabled(a.card == nil).Chosen() {
							a.suspendCurrent(c)
						}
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
			progress(c, frac, "这次的进度", p).Margin(16, pagePad, 0, pagePad)
			ui.Column(c).Grow(1).Basis(0).Padding(16, pagePad, 26, pagePad).Children(func() {
				if a.card == nil {
					a.doneView(c, p)
					return
				}
				a.cardView(c, p)
			})
		})
	})
	a.guideSheet(c, p)
	a.tourView(c, p)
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
// on a soft shadow, which deepens as it is picked up.
func (a *app) cardView(c *ui.Context, p palette) {
	// The next card steps forward from behind the one that went.
	card := ui.Column(c.Key(fmt.Sprint(a.card.Card.ID, a.answered))).Grow(1).Basis(0).Radius(28).Background(p.card).
		Label("卡片").Bind(&a.cardBox).
		Transition(ui.ElementTransition{Enter: &ui.Motion{Scale: 0.92, Y: 22, Opacity: 0}, Animation: &cardIn, Position: true})
	// Locked, the card stays where it is: a tap still turns it over, but
	// no drag answers it.
	if a.locked && a.leaving == 0 {
		card.Draggable(&a.offset, ui.DraggableOptions{Bounds: &ui.Rect{}, Rigid: true})
	} else {
		card.Cursor(ui.CursorGrab).Draggable(&a.offset, ui.DraggableOptions{Snap: a.snap})
	}
	m := a.ways()
	d, swiped, along := swipeAt(card.DragOffset())
	var r library.Rating
	if swiped {
		r = m[d]
	}
	// A tick on the phone as the drag goes far enough to answer, and again
	// for another answer.
	if armed := library.Rating(0); along >= 1 {
		armed = r
		if armed != a.armed && a.leaving == 0 {
			mygo.Haptics.Selection()
		}
		a.armed = armed
	} else {
		a.armed = 0
	}
	lifted := float32(0)
	if card.DragOffset() != (ui.Point{}) {
		lifted = 1
	}
	// Flat at rest, as the Articles cards are; picked up, it casts a
	// shadow.
	lift := card.AnimateTo("lift", lifted, ui.Snappy)
	card.Shadow(0, 14*lift, 34*lift, -8, p.shade.Alpha(lift))
	// While it is swiped, the card's whole edge takes the colour of the
	// answer it gives, stronger and thicker as it goes.
	// The edge is painted over the card rather than set as its border: a
	// border that thickens would lay the card's words out again in every
	// frame of the drag.
	edge, edgeW := ui.Transparent, float32(0)
	switch {
	case r != 0:
		edge, edgeW = p.rating(r).Alpha(0.35+0.65*along), 2+2.5*along
	case p.dark:
		edge, edgeW = p.line, 1
	}
	if edgeW > 0 {
		card.DrawOver(func(pt *ui.Painter, box ui.Rect) { pt.Stroke(box, edge, 28, edgeW) })
	}
	// What the card holds is centered in it. It doesn't scroll, so that
	// every drag up or down answers, on a phone too: pictures shrink to
	// leave the words room, by how tall the card was last frame.
	inner := a.cardBox.Bounds(c).H - 2
	a.imgMax = 260
	if inner > 0 {
		share := float32(0.42)
		if a.flipped {
			share = 0.3
		}
		a.imgMax = min(260, max(80, inner*share))
	}
	card.Clip()
	card.Children(func() {
		col := ui.Column(c).Grow(1).Basis(0).Padding(30, 26).Gap(14).AlignItems(ui.Center).Justify(ui.Center)
		col.Children(func() {
			if a.cardErr != "" {
				ui.Text(c, "这张卡片显示不了："+a.cardErr).TextColor(p.again).Wrap()
				return
			}
			// The question glides up as the answer comes in under it.
			ui.Column(c.Key("question")).Gap(14).AlignItems(ui.Center).
				Transition(ui.ElementTransition{Position: true, Animation: &ui.Snappy}).
				Children(func() { a.blocks(c, "q", a.card.Question.Blocks, p) })
			if a.flipped {
				// The answer comes up into place under the question.
				ui.Column(c.Key("answer")).Gap(14).AlignItems(ui.Center).
					Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 14, Opacity: 0}, Animation: &ui.Snappy}).
					Children(func() {
						ui.Box(c).Height(1).Width(56).Background(p.line).Margin(6, 0)
						a.blocks(c, "a", library.AnswerOnly(a.card.Answer.Blocks), p)
					})
			}
		})
		// While it moves: the answer it points at and when the card returns,
		// in a solid pill by the edge it leaves, which stays on screen.
		if r != 0 {
			// Absolute elements don't align themselves: a box along the edge
			// centers the label.
			var box ui.Element
			switch d {
			case dirUp:
				box = ui.Row(c).Absolute().Bottom(22).Left(0).Right(0).Justify(ui.Center)
			case dirDown:
				box = ui.Row(c).Absolute().Top(22).Left(0).Right(0).Justify(ui.Center)
			case dirLeft:
				box = ui.Column(c).Absolute().Right(18).Top(0).Bottom(0).Justify(ui.Center)
			case dirRight:
				box = ui.Column(c).Absolute().Left(18).Top(0).Bottom(0).Justify(ui.Center)
			}
			box.Opacity(0.55 + 0.45*along).Children(func() {
				ui.Row(c).Height(38).PaddingX(16).Gap(6).Radius(999).AlignItems(ui.Center).Background(p.rating(r)).
					Shadow(0, 6, 16, -6, p.rating(r).Alpha(0.6)).Children(func() {
					ui.Text(c, r.Label()).FontSize(16).FontWeight(700).TextColor(p.onRating(r)).SingleLine()
					ui.Text(c, a.card.Previews[r-1].Label).FontSize(15).FontWeight(600).TextColor(p.onRating(r)).FontFeatures("tnum").SingleLine()
				})
			})
		}
	})
	if card.Clicked() {
		a.flip()
	}
	// Gone: record it and bring the next.
	// Gone: record it and bring the next as soon as it has left the card's
	// place, without waiting for its spring to settle far away.
	if a.leaving != 0 && a.offset == awayFor(m.dirOf(a.leaving)) && (offPlace(card.DragOffset(), a.cardBox.Bounds(c)) || !card.Transitioning()) {
		a.commit(c)
	}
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
func (a *app) blocks(c *ui.Context, side string, blocks []cardview.Block, p palette) {
	base := float32(20)
	if side == "q" {
		base = 30
	}
	for i, b := range blocks {
		k := c.Key(fmt.Sprint(side, i))
		switch b.Kind {
		case cardview.Paragraph:
			spans := make([]ui.Span, len(b.Spans))
			for j, s := range b.Spans {
				spans[j] = a.span(p, s, base*b.Scale)
				if side == "q" {
					spans[j].Font = serif
				}
			}
			t := ui.RichText(k, spans...).FontSize(base * b.Scale).TextAlign(ui.Center).Wrap()
			if side == "q" {
				t.Font(serif)
			}
		case cardview.Image:
			if bm := a.bitmap(b.Src); bm != nil {
				ui.Image(k, bm).MaxWidthPercent(100).MaxHeight(max(a.imgMax, 80)).Fit(ui.Contain).Radius(12)
			}
		case cardview.Sound:
			src := b.Src
			snd := ui.ButtonBase(k).Size(40, 40).Radius(20).Center().TextColor(p.ink).Label("播放 " + src)
			respond(snd, p.raised, p.raised.MixOklab(p.ink, 0.07), 0.9)
			snd.Children(func() { ui.Icon(c, iconSound).Size(18, 18) })
			if snd.Clicked() {
				a.play(src)
			}
		case cardview.Rule:
			ui.Box(k).Height(1).Width(56).Background(p.line).Margin(6, 0)
		}
	}
}

func (a *app) span(p palette, s cardview.Span, size float32) ui.Span {
	out := ui.Span{Text: s.Text, Italic: s.Italic, Underline: s.Underline, Strikethrough: s.Strikethrough}
	if s.Bold {
		out.Weight = 600
	}
	if s.Small {
		out.Size = size * 0.6
	}
	if col, ok := cssColor(s.Color); ok {
		out.Color = col
	}
	if s.Muted {
		out.Color = p.sub
	}
	if s.Cloze {
		out.Color = p.accent
		out.Weight = 600
	}
	return out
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
func cssColor(s string) (ui.Color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if hex, ok := namedColors[s]; ok {
		s = hex
	}
	switch s {
	case "", "#000", "#000000", "#fff", "#ffffff", "black", "white", "inherit", "initial", "currentcolor":
		return ui.Color{}, false
	}
	if strings.HasPrefix(s, "#") && (len(s) == 4 || len(s) == 7) {
		return ui.Hex(s), true
	}
	return ui.Color{}, false
}
