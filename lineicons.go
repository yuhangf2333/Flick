package main

import "github.com/egoist/mygo/ui"

// Line icons for the chrome on a 24-point grid, drawn by ui.Icon in the
// text's colour: a 1.75-point stroke, and the play mark filled.

func lineIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func fillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor">` + paths + `</svg>`))
}

var (
	iconPlus  = lineIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconBack  = lineIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconUndo  = lineIcon(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>`)
	iconHelp  = lineIcon(`<circle cx="12" cy="12" r="9"/><path d="M9.6 9.3a2.5 2.5 0 0 1 4.8.9c0 1.7-2.4 2.3-2.4 2.3M12 16.6h.01"/>`)
	iconSound = lineIcon(`<path d="M11 5 6.5 9H3v6h3.5L11 19V5z"/><path d="M15.5 9a4 4 0 0 1 0 6M18.5 6.5a8 8 0 0 1 0 11"/>`)
	iconPlay  = fillIcon(`<path d="M8 5.2v13.6a1.1 1.1 0 0 0 1.7.9l10.6-6.8a1.1 1.1 0 0 0 0-1.8L9.7 4.3A1.1 1.1 0 0 0 8 5.2z"/>`)

	// The Articles chrome draws heavier: the arrow of "→ Read", the
	// chevrons by the title, the three dots of "More".
	iconArrow      = boldIcon(`<path d="M5 12h14M13 6l6 6-6 6"/>`)
	iconCheck      = boldIcon(`<path d="m5 12.5 4.5 4.5L19 7.5"/>`)
	iconUpDown     = boldIcon(`<path d="m7 9.5 5-5 5 5M7 14.5l5 5 5-5"/>`)
	iconSearch     = boldIcon(`<circle cx="11" cy="11" r="6.5"/><path d="m20 20-4.4-4.4"/>`)
	iconChart      = boldIcon(`<path d="M5 20V11M12 20V5M19 20v-6"/>`)
	iconArrowUp    = boldIcon(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	iconArrowDown  = boldIcon(`<path d="M12 5v14M6 13l6 6 6-6"/>`)
	iconArrowLeft  = boldIcon(`<path d="M19 12H5M11 6l-6 6 6 6"/>`)
	iconArrowRight = boldIcon(`<path d="M5 12h14M13 6l6 6-6 6"/>`)
	iconMinus      = boldIcon(`<path d="M5 12h14"/>`)
	iconClose      = boldIcon(`<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>`)
	iconStar       = lineIcon(`<path d="m12 3.6 2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z"/>`)
	iconStarFill   = fillIcon(`<path d="m12 3.6 2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z"/>`)
	iconLock       = lineIcon(`<rect x="5" y="10.5" width="14" height="9.5" rx="2.5"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5"/>`)
	iconUnlock     = lineIcon(`<rect x="5" y="10.5" width="14" height="9.5" rx="2.5"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 6.9-.8"/>`)
	iconDots       = fillIcon(`<circle cx="5" cy="12" r="2.1"/><circle cx="12" cy="12" r="2.1"/><circle cx="19" cy="12" r="2.1"/>`)
)

// The app's mark, as its icon (resources/icon.png): a green card with an
// arrow up, on a gray one.
var logo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="28" height="28" viewBox="0 0 28 28"><rect x="9" y="2" width="15" height="20" rx="5" fill="#d8d8d2" transform="rotate(9 16 12)"/><rect x="4" y="6" width="16" height="21" rx="5" fill="#179838"/><path d="M12 21v-9m-3.6 3.6L12 12l3.6 3.6" stroke="#fff" stroke-width="2.2" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

// The two algorithms drawn small: FSRS's forgetting curve, falling and
// coming back slower each time; SM-2's intervals, each a fixed times the
// one before.
var (
	drawFSRS = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6c6 12 12 18 20 20V6c9 11 20 17 34 19V6c17 7 36 11 58 12"/></svg>`))
	drawSM2  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44" fill="currentColor"><rect x="6" y="36" width="20" height="6" rx="3"/><rect x="34" y="30" width="20" height="12" rx="3"/><rect x="62" y="20" width="20" height="22" rx="3"/><rect x="90" y="4" width="20" height="38" rx="3"/></svg>`))
	// 艾宾浩斯: reviews on a time line, further apart each time.
	drawEbbinghaus = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44" fill="currentColor"><rect x="4" y="21" width="112" height="2.5" rx="1.25" opacity=".45"/><circle cx="8" cy="22" r="5"/><circle cx="17" cy="22" r="5"/><circle cx="29" cy="22" r="5"/><circle cx="46" cy="22" r="5"/><circle cx="71" cy="22" r="5"/><circle cx="108" cy="22" r="5"/></svg>`))
	// 莱特纳: a row of boxes, cards moving up one box at a time.
	drawLeitner = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44" fill="none" stroke="currentColor" stroke-width="3" stroke-linejoin="round"><rect x="4" y="14" width="18" height="24" rx="4"/><rect x="27" y="14" width="18" height="24" rx="4"/><rect x="50" y="14" width="18" height="24" rx="4" fill="currentColor"/><rect x="73" y="14" width="18" height="24" rx="4"/><rect x="96" y="14" width="18" height="24" rx="4"/><path d="M52 8h14m-4-4 4 4-4 4" stroke-linecap="round"/></svg>`))
	// 固定间隔: the same gap every time.
	drawFixed = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="44" viewBox="0 0 120 44" fill="currentColor"><rect x="6" y="18" width="20" height="24" rx="3"/><rect x="34" y="18" width="20" height="24" rx="3"/><rect x="62" y="18" width="20" height="24" rx="3"/><rect x="90" y="18" width="20" height="24" rx="3"/></svg>`))
)

func boldIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// iconButton is a borderless round button holding a line icon, named for
// screen readers: a soft circle shows under the pointer, and it gives a
// little as it is pressed.
func iconButton(c *ui.Context, s *ui.SVG, label string, p palette) ui.Element {
	b := ui.ButtonBase(c).Size(38, 38).Radius(19).Center().TextColor(p.ink).Label(label).Tooltip(label)
	respond(b, ui.Transparent, p.press, 0.88)
	b.Children(func() { ui.Icon(c, s).Size(20, 20) })
	return b
}
