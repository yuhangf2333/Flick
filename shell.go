package main

import (
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

// The app is one window on every platform: on a phone the tabs along the
// bottom, as a phone app's; the pages over them (a deck being studied, a
// card) slide in from the right and go back with Android's back button
// and iOS's swipe from the left edge, which ui.Router gives. The same code
// runs on the desktop, in a browser, and on Android and iOS, where MyGo
// lays the window out in the screen's safe area.

// Settings the app keeps that the library doesn't use itself.
const (
	settingAutoplay = "autoplay" // "0" stops sounds playing as a side shows
	settingTheme    = "theme"    // "", "light" or "dark"
)

func (a *app) view() {
	c := ui.Current()
	applyTheme()
	// Packages dropped anywhere on the window: in browsers the only way in.
	dragging := ui.NewSignal(false)
	root := ui.Column().Style(fill, s.Background(s.Palette.Background), s.TextColor(s.Palette.Text),
		s.When(dragging, s.BorderWidth(2), s.BorderColor(s.Palette.Accent)))
	root.OnFileDragOver(dragging.Set).OnFileDrop(func(files []string) {
		dragging.Set(false)
		for _, f := range files {
			a.importFile(f)
		}
		a.bump()
	})
	if a.lib == nil {
		return
	}
	// The system's back left the study page on its own: locked, it goes
	// straight back to it; else the session ends. Any page shown again
	// shows what changed while it was away.
	ui.Watch(a.nav.Path, func(path, prev string) {
		if prev == "" {
			return // as the window opens
		}
		if a.screen == screenStudy && path != "/study" {
			if a.locked && a.nav.CanGoForward() {
				a.nav.Forward()
				c.Toast("已锁定")
				return
			}
			a.leaveStudy()
		}
		a.bump()
	})
	root.Children(func() {
		a.nav.View(func(r *ui.Route) {
			switch {
			case r.Match("/study"):
				r.Title(func() string {
					a.ver.Get()
					return a.deckName()
				})
				a.studyView()
			case r.Match("/settings/{section}"):
				r.Title(sections[r.Param("section")].title)
				a.settingsPage(r.Param("section"))
			case r.Match("/topic/{id}"):
				r.Title("专题")
				a.topicPage(r.Param("id"))
			case r.Match("/card/{id}"):
				r.Title("卡片")
				id, _ := strconv.ParseInt(r.Param("id"), 10, 64)
				a.cardPage(id)
			default:
				r.Title("Flick")
				a.tabsView()
			}
		})
	})
}

// pageWidth is as wide as the pages grow, centered, in a wide window.
const pageWidth = 560

// tabsView is the tab chosen in the bottom bar, over the bar.
func (a *app) tabsView() {
	ui.Column().Style(fill).Children(func() {
		// Made anew with its tab, which comes in.
		ui.DynamicOn(func() int {
			a.ver.Get()
			return a.tab
		}, func(tab int) {
			ui.Column().Style(grow, s.Width(s.Fill), s.Align(s.Center), fadeIn).Children(func() {
				ui.Column().Style(grow, s.Width(s.Fill), s.MaxWidth(pageWidth)).Children(func() {
					switch tab {
					case tabWords:
						a.wordsView()
					case tabTopics:
						a.topicsView()
					case tabStats:
						a.statsView()
					case tabSettings:
						a.settingsView()
					default:
						a.homeView()
					}
				})
			})
		})
		a.tabBar()
		// The guide, opened from 设置, shows over the tabs as it does over
		// a card.
		a.guideSheet("/", func() bool { return a.screen != screenStudy })
	})
}

type tabItem struct {
	label string
	icon  *ui.SVG
}

var tabItems = []tabItem{
	{"刷词", tabIcon(`<rect x="7" y="3.5" width="12.5" height="15.5" rx="3"/><path d="M4.5 7.5v10.5a3 3 0 0 0 3 3h8"/>`)},
	{"词库", tabIcon(`<path d="M5 5.5a2 2 0 0 1 2-2h10.5a1.5 1.5 0 0 1 1.5 1.5v14.5H7a2 2 0 0 1-2-2z"/><path d="M5 17.5a2 2 0 0 1 2-2h12M9 7.5h6"/>`)},
	{"专题", tabIcon(`<rect x="4" y="4" width="6.5" height="6.5" rx="2"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="2"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="2"/><circle cx="16.75" cy="16.75" r="3.4"/>`)},
	{"统计", tabIcon(`<path d="M5 20v-8M12 20V5M19 20v-5"/>`)},
	{"设置", tabIcon(`<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2.2"/><circle cx="9" cy="17" r="2.2"/>`)},
}

func tabIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// tabBar is the row of tabs along the bottom, as a phone app's: the chosen
// one in black, the others gray, and what is left today on 刷词. It
// reaches under the system's bar at the bottom of a phone, keeping its
// buttons above it.
func (a *app) tabBar() {
	safe := ui.Current().SafeArea()
	a.live(func(p palette) {
		bottom := safe.Get().Bottom
		left := 0
		if len(a.lib.Decks) > 0 && !a.busy {
			left = a.due().Total()
		}
		ui.Row().Role(ui.RoleTabList).Label("标签").
			Style(s.Width(s.Fill), s.NoShrink(true), s.Background(p.bg), s.Padding(4, 6, 4+bottom, 6), s.Margin(0, 0, -bottom, 0), s.Justify(s.Center)).
			Children(func() {
				ui.Box().Style(absolute, s.Top(0), s.Left(0), s.Right(0), s.Height(1), s.Background(p.line))
				ui.Row().Style(s.Grow(1), s.MaxWidth(pageWidth)).Children(func() { a.tabButtons(p, left) })
			})
	})
}

// tabButtons are the bar's tabs, side by side.
func (a *app) tabButtons(p palette, left int) {
	for i, it := range tabItems {
		col, hover := p.faint, p.subtle
		if i == a.tab {
			col, hover = p.ink, p.ink
		}
		b := ui.ButtonBase().FocusRing(false).Label(it.label+"页").
			Style(grow, s.Height(50), centered, s.TextColor(col), s.Hover(s.TextColor(hover)), s.Pressed(s.Scale(0.92)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}))
		b.Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
				ui.Icon(it.icon).Style(size(23))
				ui.Text(it.label).Style(s.FontSize(10.5), s.FontWeight(600))
			})
			if i == tabStudy && left > 0 {
				ui.Row().Style(absolute, s.Top(2), s.Left(s.Percent(50)), s.Translate(6, 0), s.Height(16), s.PaddingX(5), s.Radius(8),
					s.Align(s.Center), s.Background(p.accent)).Children(func() {
					ui.Textf("%d", left).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(p.onAccent), s.FontFeatures("tnum"))
				})
			}
		})
		b.OnClick(func() {
			if a.tab == i {
				return
			}
			a.tab = i
			a.barHover.Set(0)
			a.dotHover.Set(0)
			mygo.Haptics.Selection()
			a.bump()
		})
	}
}

// applyThemeSetting makes the app light, dark, or follow the system, as
// the 设置 tab chooses.
func applyThemeSetting(lib *library.Library) {
	switch lib.Setting(settingTheme) {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
