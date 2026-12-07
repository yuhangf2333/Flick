package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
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
	bg, card, fill style.Color
	// ink is text; subtle the labels inside cards; sub the date and
	// secondary lines; faint meta text and axis labels.
	ink, subtle, sub, faint, muted style.Color
	line                           style.Color
	// hover shades what is under the pointer, press what is held.
	hover, press style.Color
	// shade is the card's shadow while it is held.
	shade style.Color
	// accent is the green of what is done: the bars, dots and segments
	// filled; accentSoft and accentMid are its lighter steps.
	accent, accentSoft, accentMid, accentHover, onAccent style.Color
	// track is an empty tick bar, column a past day's column, dot an empty
	// day.
	track, column, columnLive, dot style.Color
	// solid is the black of the buttons that start something.
	solid, solidHover, onSolid style.Color
	// raised is the white of the round buttons on a gray card.
	raised                  style.Color
	good, again, easy, hard style.Color
}

// serif is the family of the words on the cards; what it lacks, as
// Chinese, falls back to the system's sans.
const serif = "Georgia"

func colors(dark bool) palette {
	if dark {
		accent := style.Hex("#34b864")
		card := style.Hex("#1b1b1e")
		return palette{
			dark: true,
			bg:   style.Hex("#111113"), card: card, fill: style.Hex("#232326"),
			ink: style.Hex("#f3f3f5"), subtle: style.RGBA(235, 235, 245, 0.72), sub: style.RGBA(235, 235, 245, 0.55),
			faint: style.RGBA(235, 235, 245, 0.38), muted: style.RGBA(235, 235, 245, 0.3), line: style.RGBA(255, 255, 255, 0.08),
			hover: style.RGBA(255, 255, 255, 0.06), press: style.RGBA(255, 255, 255, 0.1),
			shade:  style.RGBA(0, 0, 0, 0.5),
			accent: accent, accentSoft: accent.MixOklab(card, 0.62), accentMid: accent.MixOklab(card, 0.3),
			accentHover: accent.MixOklab(style.Hex("#ffffff"), 0.15), onAccent: style.Hex("#ffffff"),
			track: style.Hex("#2c2c30"), column: style.Hex("#5b5d63"), columnLive: style.Hex("#3c3d42"), dot: style.Hex("#2c2c30"),
			solid: style.Hex("#f3f3f5"), solidHover: style.Hex("#d9d9de"), onSolid: style.Hex("#111113"),
			raised: style.Hex("#2a2a2e"),
			good:   style.Hex("#4cc48a"), again: style.Hex("#f07068"), easy: style.Hex("#6a9ef0"), hard: style.Hex("#f0b44a"),
		}
	}
	accent := style.Hex("#179838")
	return palette{
		bg: style.Hex("#ffffff"), card: style.Hex("#f7f7f7"), fill: style.Hex("#f3f4f1"),
		ink: style.Hex("#111111"), subtle: style.Hex("#6f6f6f"), sub: style.Hex("#8d8d8b"),
		faint: style.Hex("#abaca8"), muted: style.Hex("#c4c4c1"), line: style.Hex("#e8e8e6"),
		hover: style.RGBA(0, 0, 0, 0.04), press: style.RGBA(0, 0, 0, 0.08),
		shade:  style.RGBA(0, 0, 0, 0.14),
		accent: accent, accentSoft: style.Hex("#aad6b5"), accentMid: style.Hex("#65b87a"),
		accentHover: accent.MixOklab(style.Hex("#000000"), 0.1), onAccent: style.Hex("#ffffff"),
		track: style.Hex("#e5e3dc"), column: style.Hex("#afb1b7"), columnLive: style.Hex("#d4d4d6"), dot: style.Hex("#e2e2e2"),
		solid: style.Hex("#111111"), solidHover: style.Hex("#2a2a2a"), onSolid: style.Hex("#ffffff"),
		raised: style.Hex("#ffffff"),
		good:   style.Hex("#2f9b6a"), again: style.Hex("#d2544b"), easy: style.Hex("#3a78d0"), hard: style.Hex("#d99a2b"),
	}
}

// applyTheme gives the window the palette, light and dark: the accent
// with its hover and press (which MyGo would leave blue, and fade to gray
// while the window is inactive), background and text. The window follows
// the system's appearance, or the one 设置 chose, with them.
func applyTheme() {
	ui.Current().SetThemes(themeOf(ui.LightTheme(), colors(false)), themeOf(ui.DarkTheme(), colors(true)))
}

func themeOf(base *ui.Theme, p palette) *ui.Theme {
	t := *base.WithAccent(p.accent)
	t.AccentText = p.onAccent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accent.MixOklab(style.Hex("#000000"), 0.2)
	t.InactiveAccent = t.Accent
	t.Selection = p.accent.Alpha(0.3)
	t.Background = p.bg
	t.Text = p.ink
	t.TextMuted = p.sub
	t.Border = p.line
	t.Radius = 12
	return &t
}

func (p palette) rating(r library.Rating) style.Color {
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
func (p palette) onRating(r library.Rating) style.Color {
	if p.dark || r == library.Hard {
		return style.Hex("#17140e")
	}
	return style.Hex("#ffffff")
}

// ramp is the green of a filled tick at t along the filled ones: the
// first pale, the last the full accent.
func (p palette) ramp(t float32) style.Color {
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
func respond(rest, hover style.Color, scale float32) style.Attr {
	return style.Of(
		style.Background(rest),
		style.Hover(style.Background(hover)),
		style.Pressed(style.Scale(scale)),
		ui.Animate(&ui.Transition{Animation: fade, Colors: true, Pose: true}),
	)
}

// pill is a rounded button of an icon, if any, a label, and after it a
// quieter note ("8 min" in "→ Read 8 min"), filled with bg.
func pill(icon *ui.SVG, label, note string, height float32, bg, hover, fg, noteColor style.Color) ui.Element {
	b := ui.ButtonBase().Label(label).Style(style.Height(height), style.Padding(0, 15, 0, 11), style.Gap(5), style.Radius(999),
		style.Align(style.Center), style.TextColor(fg), respond(bg, hover, 0.97))
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(size(15))
		}
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
		if note != "" {
			ui.Text(note).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(noteColor), style.FontFeatures("tnum"), style.SingleLine(true), style.Margin(0, 0, 0, 2))
		}
	})
	return b
}

// primary is the black pill that starts something.
func primary(icon *ui.SVG, label string, p palette) ui.Element {
	return pill(icon, label, "", 34, p.solid, p.solidHover, p.onSolid, p.onSolid)
}

// soft is the gray pill of a secondary action, with its note.
func soft(icon *ui.SVG, label, note string, p palette) ui.Element {
	return pill(icon, label, note, 33, p.fill, p.fill.MixOklab(p.ink, 0.06), p.ink, p.faint)
}

// circle is a round button holding a line icon, filled with bg.
func circle(icon *ui.SVG, label string, sz float32, bg style.Color, p palette) ui.Element {
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(size(sz), style.Radius(sz/2), centered,
		style.TextColor(p.ink), respond(bg, bg.MixOklab(p.ink, 0.07), 0.9))
	b.Children(func() { ui.Icon(icon).Style(size(18)) })
	return b
}

// card is the gray rounded panel that holds one figure.
func card(p palette) ui.Element {
	return ui.Column().Style(style.Radius(24), style.Background(p.card))
}

// Layout
//------------------------------------------------------------------

var (
	// fill fills the room the parent gives.
	fill = style.Of(style.Width(style.Fill), style.Height(style.Fill))
	// centered puts what an element holds in its middle.
	centered = style.Of(style.Align(style.Center), style.Justify(style.Center))
	// absolute takes an element out of the flow, to be placed by its
	// insets.
	absolute = style.Position(style.Absolute)
	// grow takes the room left along the parent, sharing it equally.
	grow = style.Of(style.Grow(1), style.Basis(0))
)

// size is a width and a height, or a square of one.
func size(wh ...float32) style.Attr {
	if len(wh) == 1 {
		return style.Of(style.Width(wh[0]), style.Height(wh[0]))
	}
	return style.Of(style.Width(wh[0]), style.Height(wh[1]))
}

// Motion
//------------------------------------------------------------------

// cardIn is how the next study card steps forward: a quick spring with a
// little give.
var cardIn = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.12}}

// rise is how a card or a row comes in: up from a little below, fading
// in, the i-th a moment after the one before it; once there, it glides to
// where the layout moves it.
func rise(i int) style.Attr {
	if stale {
		return style.Of()
	}
	return style.Of(
		style.Enter(style.Y(16), style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.08}, Delay: time.Duration(min(i, 10)) * 40 * time.Millisecond},
			Opacity:      true,
			Pose:         true,
			Position:     true,
			ExitDuration: -1,
		}),
	)
}

// fadeIn is how a tab's page comes in when it is chosen.
var fadeIn = style.Of(
	style.Enter(style.Y(8), style.Opacity(0)),
	ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond}, Opacity: true, Pose: true, ExitDuration: -1}),
)

// counting is how a figure counts to its new value when it changes, as
// the Articles screens' numbers roll.
var counting = ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.EaseOut}
