package main

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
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

func (a *app) view(c *ui.Context) {
	p := applyTheme(c)
	root := ui.Column(c).Fill().Background(p.bg).TextColor(p.ink)
	root.Children(func() {
		if a.lib == nil {
			return
		}
		// The system's back left the study page on its own: locked, it goes
		// straight back to it, before the frame shows.
		a.keepLocked(c)
		if a.screen == screenStudy && a.nav.Path() != "/study" {
			a.leaveStudy()
		}
		defer a.keepLocked(c)
		a.nav.View(c, func(r *ui.Route) {
			switch {
			case r.Match("/study"):
				r.Title(a.deckName())
				if a.screen == screenStudy && !a.busy {
					a.studyView(c, p)
				}
			case r.Match("/settings/{section}"):
				r.Title(sections[r.Param("section")].title)
				a.settingsPage(c, p, r.Param("section"))
			case r.Match("/topic/{id}"):
				r.Title("专题")
				a.topicPage(c, p, r.Param("id"))
			case r.Match("/card/{id}"):
				r.Title("卡片")
				id, _ := strconv.ParseInt(r.Param("id"), 10, 64)
				a.cardPage(c, p, id)
			default:
				r.Title("刷词")
				a.tabsView(c, p)
			}
		})
	})
	// Packages dropped anywhere on the window: in browsers the only way in.
	if files := root.DroppedFiles(); len(files) > 0 {
		for _, f := range files {
			a.importFile(f)
		}
	}
	if root.FileDragOver() {
		root.Border(2, p.accent)
	}
}

// pageWidth is as wide as the pages grow, centered, in a wide window.
const pageWidth = 560

// tabsView is the tab chosen in the bottom bar, over the bar.
func (a *app) tabsView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Children(func() {
		// Keyed by its tab: each keeps its own scroll.
		ui.Column(c.Key(fmt.Sprint("tab", a.tab))).Grow(1).Basis(0).FillWidth().AlignItems(ui.Center).Transition(fadeIn).Children(func() {
			ui.Column(c).Grow(1).Basis(0).FillWidth().MaxWidth(pageWidth).Children(func() {
				switch a.tab {
				case tabWords:
					a.wordsView(c, p)
				case tabTopics:
					a.topicsView(c, p)
				case tabStats:
					a.statsView(c, p)
				case tabSettings:
					a.settingsView(c, p)
				default:
					a.homeView(c, p)
				}
			})
		})
		a.tabBar(c, p)
		// The guide, opened from 设置, shows over the tabs as it does over
		// a card.
		if a.screen != screenStudy {
			a.guideSheet(c, p)
		}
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
func (a *app) tabBar(c *ui.Context, p palette) {
	_, _, bottom, _ := c.SafeArea()
	left := 0
	if len(a.lib.Decks) > 0 && !a.busy {
		left = a.due().Total()
	}
	bar := ui.Row(c).FillWidth().Shrink(0).Background(p.bg).Padding(4, 6, 4+bottom, 6).Margin(0, 0, -bottom, 0).
		Role(ui.RoleTabList).Label("标签")
	bar.Justify(ui.Center).Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(1).Background(p.line)
		ui.Row(c).Grow(1).MaxWidth(pageWidth).Children(func() { a.tabButtons(c, p, left) })
	})
}

// tabButtons are the bar's tabs, side by side.
func (a *app) tabButtons(c *ui.Context, p palette, left int) {
	for i, it := range tabItems {
		b := ui.ButtonBase(c.Key(fmt.Sprint("tabbtn", i))).Grow(1).Basis(0).Height(50).Center().
			FocusRing(false).Label(it.label + "页")
		col := p.faint
		if i == a.tab {
			col = p.ink
		} else if b.Hovered() {
			col = p.subtle
		}
		pose := ui.Pose{}
		if b.Pressed() {
			pose.Scale = 0.92
		}
		b.AnimatePose(pose, ui.Snappy)
		b.TextColor(b.AnimateColor("c", col, fade))
		b.Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
				ui.Icon(c, it.icon).Size(23, 23)
				ui.Text(c, it.label).FontSize(10.5).FontWeight(600)
			})
			if i == tabStudy && left > 0 {
				ui.Row(c).Absolute().Top(2).LeftPercent(50).Translate(6, 0).Height(16).PaddingX(5).Radius(8).
					AlignItems(ui.Center).Background(p.accent).Children(func() {
					ui.Textf(c, "%d", left).FontSize(10).FontWeight(700).TextColor(p.onAccent).FontFeatures("tnum")
				})
			}
		})
		if b.Clicked() && a.tab != i {
			a.tab = i
			a.barHover, a.dotHover = 0, 0
			mygo.Haptics.Selection()
		}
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
