package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
)

// The app's look follows the "Articles" reading app: white pages, a large
// bold title over a gray date, and quiet gray cards (no borders, no
// shadows) that each hold one figure drawn as data: tick bars, dots,
// segments, columns. One green carries what has been done; the buttons
// that start something are black pills; the rest is shades of gray. The
// swipes keep a muted colour each, which the card shows only while it is
// swiped that way. Dark mode has its own shades. applyTheme gives MyGo's
// widgets the same palette.

type palette struct {
	dark bool
	// bg is the page; card the gray of the cards; fill the warmer gray of
	// the round buttons and pills on the page.
	bg, card, fill ui.Color
	// ink is text; subtle the labels inside cards; sub the date and
	// secondary lines; faint meta text and axis labels.
	ink, subtle, sub, faint, muted ui.Color
	line                           ui.Color
	// hover shades what is under the pointer, press what is held.
	hover, press ui.Color
	// shade is the card's shadow while it is held.
	shade ui.Color
	// accent is the green of what is done: the bars, dots and segments
	// filled; accentSoft and accentMid are its lighter steps.
	accent, accentSoft, accentMid, accentHover, onAccent ui.Color
	// track is an empty tick bar, column a past day's column, dot an empty
	// day.
	track, column, columnLive, dot ui.Color
	// solid is the black of the buttons that start something.
	solid, solidHover, onSolid ui.Color
	// raised is the white of the round buttons on a gray card.
	raised                  ui.Color
	good, again, easy, hard ui.Color
}

// serif is the family of the words on the cards; what it lacks, as
// Chinese, falls back to the system's sans.
const serif = "Georgia"

func colors(c *ui.Context) palette {
	if c.Theme().Dark {
		accent := ui.Hex("#34b864")
		card := ui.Hex("#1b1b1e")
		return palette{
			dark: true,
			bg:   ui.Hex("#111113"), card: card, fill: ui.Hex("#232326"),
			ink: ui.Hex("#f3f3f5"), subtle: ui.RGBA(235, 235, 245, 0.72), sub: ui.RGBA(235, 235, 245, 0.55),
			faint: ui.RGBA(235, 235, 245, 0.38), muted: ui.RGBA(235, 235, 245, 0.3), line: ui.RGBA(255, 255, 255, 0.08),
			hover: ui.RGBA(255, 255, 255, 0.06), press: ui.RGBA(255, 255, 255, 0.1),
			shade:  ui.RGBA(0, 0, 0, 0.5),
			accent: accent, accentSoft: accent.MixOklab(card, 0.62), accentMid: accent.MixOklab(card, 0.3),
			accentHover: accent.MixOklab(ui.Hex("#ffffff"), 0.15), onAccent: ui.Hex("#ffffff"),
			track: ui.Hex("#2c2c30"), column: ui.Hex("#5b5d63"), columnLive: ui.Hex("#3c3d42"), dot: ui.Hex("#2c2c30"),
			solid: ui.Hex("#f3f3f5"), solidHover: ui.Hex("#d9d9de"), onSolid: ui.Hex("#111113"),
			raised: ui.Hex("#2a2a2e"),
			good:   ui.Hex("#4cc48a"), again: ui.Hex("#f07068"), easy: ui.Hex("#6a9ef0"), hard: ui.Hex("#f0b44a"),
		}
	}
	accent := ui.Hex("#179838")
	return palette{
		bg: ui.Hex("#ffffff"), card: ui.Hex("#f7f7f7"), fill: ui.Hex("#f3f4f1"),
		ink: ui.Hex("#111111"), subtle: ui.Hex("#6f6f6f"), sub: ui.Hex("#8d8d8b"),
		faint: ui.Hex("#abaca8"), muted: ui.Hex("#c4c4c1"), line: ui.Hex("#e8e8e6"),
		hover: ui.RGBA(0, 0, 0, 0.04), press: ui.RGBA(0, 0, 0, 0.08),
		shade:  ui.RGBA(0, 0, 0, 0.14),
		accent: accent, accentSoft: ui.Hex("#aad6b5"), accentMid: ui.Hex("#65b87a"),
		accentHover: accent.MixOklab(ui.Hex("#000000"), 0.1), onAccent: ui.Hex("#ffffff"),
		track: ui.Hex("#e5e3dc"), column: ui.Hex("#afb1b7"), columnLive: ui.Hex("#d4d4d6"), dot: ui.Hex("#e2e2e2"),
		solid: ui.Hex("#111111"), solidHover: ui.Hex("#2a2a2a"), onSolid: ui.Hex("#ffffff"),
		raised: ui.Hex("#ffffff"),
		good:   ui.Hex("#2f9b6a"), again: ui.Hex("#d2544b"), easy: ui.Hex("#3a78d0"), hard: ui.Hex("#d99a2b"),
	}
}

// applyTheme gives the window the palette: the accent with its hover and
// press (which MyGo would leave blue, and fade to gray while the window
// is inactive), background and text.
func applyTheme(c *ui.Context) palette {
	p := colors(c)
	t := *c.Theme().WithAccent(p.accent)
	t.AccentText = p.onAccent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accent.MixOklab(ui.Hex("#000000"), 0.2)
	t.InactiveAccent = t.Accent
	t.Selection = p.accent.Alpha(0.3)
	t.Background = p.bg
	t.Text = p.ink
	t.TextMuted = p.sub
	t.Border = p.line
	t.Radius = 12
	c.SetTheme(&t)
	return p
}

func (p palette) rating(r library.Rating) ui.Color {
	switch r {
	case library.Good:
		return p.good
	case library.Again:
		return p.again
	case library.Easy:
		return p.easy
	case library.Hard:
		return p.hard
	}
	return p.line
}

// onRating is the text on a fill of an answer's colour: white on the
// deep ones, near black on amber and on the light colours of the dark
// theme, so that it reads.
func (p palette) onRating(r library.Rating) ui.Color {
	if p.dark || r == library.Hard {
		return ui.Hex("#17140e")
	}
	return ui.Hex("#ffffff")
}

// ramp is the green of a filled tick at t along the filled ones: the
// first pale, the last the full accent.
func (p palette) ramp(t float32) ui.Color {
	return p.accentSoft.MixOklab(p.accent, t)
}

// Hues the kubai icons are moved to (the files are blue, at about 218°).
const (
	hueGreen = 140
	hueRed   = 2
	hueAmber = 38
	hueBlue  = -1 // as drawn
)

// fade is how colours under the pointer come and go.
var fade = ui.Animation{Duration: 120 * time.Millisecond}

// respond gives a button the app's answer to the pointer: rest, its
// background, turns to hover under it, and pressed, it shrinks to scale.
func respond(b ui.Element, rest, hover ui.Color, scale float32) ui.Element {
	bg := rest
	if b.Hovered() {
		bg = hover
	}
	b.Background(b.AnimateColor("bg", bg, fade))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = scale
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pill is a rounded button of an icon, if any, a label, and after it a
// quieter note ("8 min" in "→ Read 8 min"), filled with bg.
func pill(c *ui.Context, icon *ui.SVG, label, note string, height float32, bg, hover, fg, noteColor ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(height).Padding(0, 15, 0, 11).Gap(5).Radius(999).AlignItems(ui.Center).TextColor(fg).Label(label)
	respond(b, bg, hover, 0.97)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine()
		if note != "" {
			ui.Text(c, note).FontSize(13).FontWeight(500).TextColor(noteColor).FontFeatures("tnum").SingleLine().Margin(0, 0, 0, 2)
		}
	})
	return b
}

// primary is the black pill that starts something.
func primary(c *ui.Context, icon *ui.SVG, label string, p palette) ui.Element {
	return pill(c, icon, label, "", 34, p.solid, p.solidHover, p.onSolid, p.onSolid)
}

// soft is the gray pill of a secondary action, with its note.
func soft(c *ui.Context, icon *ui.SVG, label, note string, p palette) ui.Element {
	return pill(c, icon, label, note, 33, p.fill, p.fill.MixOklab(p.ink, 0.06), p.ink, p.faint)
}

// circle is a round button holding a line icon, filled with bg.
func circle(c *ui.Context, s *ui.SVG, label string, size float32, bg ui.Color, p palette) ui.Element {
	b := ui.ButtonBase(c).Size(size, size).Radius(size / 2).Center().TextColor(p.ink).Label(label).Tooltip(label)
	respond(b, bg, bg.MixOklab(p.ink, 0.07), 0.9)
	b.Children(func() { ui.Icon(c, s).Size(18, 18) })
	return b
}

// card is the gray rounded panel that holds one figure.
func card(c *ui.Context, p palette) ui.Element {
	return ui.Column(c).Radius(24).Background(p.card)
}

// Motion
//------------------------------------------------------------------

// cardIn is how the next study card steps forward: a quick spring with a
// little give.
var cardIn = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.12}}

// rise is how a card or a row comes in: up from a little below, fading
// in, the i-th a moment after the one before it; once there, it glides to
// where the layout moves it.
func rise(i int) ui.ElementTransition {
	return ui.ElementTransition{
		Enter:        &ui.Motion{Y: 16, Opacity: 0},
		Animation:    &ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.08}, Delay: time.Duration(min(i, 10)) * 40 * time.Millisecond},
		ExitDuration: -1,
		Position:     true,
	}
}

// fadeIn is how a tab's page comes in when it is chosen.
var fadeIn = ui.ElementTransition{Enter: &ui.Motion{Y: 8, Opacity: 0}, Duration: 220 * time.Millisecond, ExitDuration: -1}

// counted is a figure that counts to its new value when it changes, as
// the Articles screens' numbers roll: e carries the animation.
func counted(e ui.Element, key string, to float64) float64 {
	return float64(e.AnimateTo(key, float32(to), ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.EaseOut}))
}
