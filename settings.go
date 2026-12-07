package main

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"flick/internal/library"
)

// 设置
//------------------------------------------------------------------

// The 设置 tab is a directory, as a phone's settings are: rows grouped
// under small titles, each saying what it is set to now and opening its
// own page, which slides in over the tabs ("/settings/{section}").

type settingsSection struct {
	id, title string
	icon      *ui.SVG
}

var sections = map[string]settingsSection{
	"plan":   {"plan", "每天的量", lineIcon(`<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3.5"/>`)},
	"memory": {"memory", "记忆算法", lineIcon(`<path d="M4.5 4.5v15h15"/><path d="M7 7.5c2.6.4 3.6 8.5 12 9"/>`)},
	"swipes": {"swipes", "滑动方向", lineIcon(`<path d="M12 4.5v15M4.5 12h15M9.5 7 12 4.5 14.5 7M9.5 17l2.5 2.5 2.5-2.5M7 9.5 4.5 12 7 14.5M17 9.5l2.5 2.5-2.5 2.5"/>`)},
	"cards":  {"cards", "卡片与声音", iconSound},
	"decks":  {"decks", "牌组", lineIcon(`<rect x="4" y="8.5" width="16" height="11" rx="2.5"/><path d="M6.5 5h11"/>`)},
	"about":  {"about", "关于 Flick", lineIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5M12 7.8h.01"/>`)},
}

var iconChevron = lineIcon(`<path d="m9.5 6 6 6-6 6"/>`)

// settingsView is the 设置 tab's directory.
func (a *app) settingsView() {
	c := ui.Current()
	ui.ScrollView().Style(fill).Children(func() {
		a.live(func(p palette) {
			ui.Column().Style(style.Padding(0, pagePad, 32, pagePad)).Children(func() {
				a.plainHeader(p, "设置", "Flick 0.1.0")
				a.notices(p)

				directory(p, "学习", func() {
					a.entry(p, "plan", fmt.Sprintf("新词 %s · 复习 %s", a.lib.Setting("new_per_day"), a.lib.Setting("reviews_per_day")))
					rule(p)
					a.entry(p, "memory", a.memorySummary())
					rule(p)
					a.entry(p, "swipes", a.ways().short())
				})
				directory(p, "显示", func() {
					autoplay := "自动发音"
					if a.lib.Setting(settingAutoplay) == "0" {
						autoplay = "不自动发音"
					}
					a.entry(p, "cards", autoplay)
				})
				// The colours, chosen here from three small screens.
				ui.Text("外观").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.sub), style.Margin(22, 0, 8, 4))
				a.themeChoice(p)
				directory(p, "数据", func() {
					total := 0
					for _, d := range a.lib.Decks {
						if a.topLevel(d) {
							total += a.totals[d.ID]
						}
					}
					a.entry(p, "decks", fmt.Sprintf("%d 个 · %d 词", len(a.lib.Decks), total))
				})
				directory(p, "帮助", func() {
					entryRow(p, iconHelp, "怎么刷", "看演示").OnClick(a.on(a.openGuide))
					rule(p)
					entryRow(p, iconHelp, "刷词页右上角的按钮", "再看一遍").OnClick(func() {
						a.lib.SetSetting(tourSeen, "0")
						c.Toast("下次进刷词页会再讲一遍")
					})
					rule(p)
					a.entry(p, "about", "0.1.0")
				})
				ui.Text("单词和进度只存在这台设备上").Style(style.FontSize(12), style.TextColor(p.faint), style.AlignSelf(style.Center), style.Margin(22, 0, 0, 0))
			})
		})
	})
}

// directory is a titled gray card of entries.
func directory(p palette, title string, rows func()) {
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.sub), style.Margin(22, 0, 8, 4))
	card(p).Style(style.Padding(2, 14)).Children(rows)
}

// entry is a row of the directory that opens a section's page.
func (a *app) entry(p palette, id, value string) {
	s := sections[id]
	entryRow(p, s.icon, s.title, value).OnClick(func() {
		a.drafts = nil
		a.nav.Push("/settings/" + id)
	})
}

// entryRow is an icon on a white tile, a name, what it is set to, and a
// chevron.
func entryRow(p palette, icon *ui.SVG, title, value string) ui.Element {
	b := ui.ButtonBase().FocusRing(false).Label(title).
		Style(style.Height(54), style.Gap(12), style.Align(style.Center), style.Margin(0, -8), style.Padding(0, 8), style.Radius(12),
			respond(style.Transparent, p.hover, 0.99))
	b.Children(func() {
		ui.Box().Style(size(30), style.Radius(9), centered, style.Background(p.raised), style.TextColor(p.ink)).Children(func() {
			ui.Icon(icon).Style(size(17))
		})
		ui.Text(title).Style(style.FontSize(15), style.FontWeight(500), style.SingleLine(true), grow)
		ui.Text(value).Style(style.FontSize(13.5), style.TextColor(p.sub), style.FontFeatures("tnum"), style.SingleLine(true), style.Shrink(1), style.MaxWidth(190))
		ui.Row().Style(style.TextColor(p.muted)).Children(func() { ui.Icon(iconChevron).Style(size(15)) })
	})
	return b
}

// settingsPage is a section's page: a bar with the way back and its
// name, and what it sets.
func (a *app) settingsPage(id string) {
	s, ok := sections[id]
	a.subPage(s.title, func(p palette) {
		if !ok {
			ui.Text("没有这一页").Style(style.TextColor(p.sub))
			return
		}
		switch id {
		case "plan":
			a.planPage(p)
		case "memory":
			a.memoryPage(p)
		case "swipes":
			a.swipeSettings(p)
		case "cards":
			a.cardsPage(p)
		case "decks":
			a.decksPage(p)
		case "about":
			a.aboutPage(p)
		}
	})
	// The guide, opened here, shows over the page.
	a.guideSheet("/settings/"+id, func() bool { return true })
}

// Pages
//------------------------------------------------------------------

func (a *app) planPage(p palette) {
	group(p, "每天", func() {
		a.stepRow(p, "新词", "new_per_day", 0, 200, 5, "%.0f 个")
		rule(p)
		a.stepRow(p, "复习最多", "reviews_per_day", 0, 2000, 50, "%.0f 次")
	})
	group(p, "一天从几点开始", func() {
		a.stepRow(p, "新的一天开始于", "day_rollover_hour", 0, 23, 1, "%.0f:00")
	})
}

func (a *app) cardsPage(p palette) {
	group(p, "声音", func() {
		on := ui.NewSignal(a.lib.Setting(settingAutoplay) != "0")
		settingRow(p, "自动播放发音", "", func() {
			mobile.Switch(on, "自动播放发音").Key("autoplay").OnChange(a.on(func() {
				v := "1"
				if !on.Peek() {
					v = "0"
				}
				a.save(settingAutoplay, v)
			}))
		})
	})
}

// The three looks, in the order the 外观 card shows them: a sun, a moon,
// and a circle half sun, half moon for the system's.
var themes = []struct {
	name, value string
	icon        *ui.SVG
}{
	{"浅色", "light", lineIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2.8v2.1M12 19.1v2.1M5.5 5.5 7 7M17 17l1.5 1.5M2.8 12h2.1M19.1 12h2.1M5.5 18.5 7 17M17 7l1.5-1.5"/>`)},
	{"深色", "dark", lineIcon(`<path d="M19.5 14.6A7.8 7.8 0 0 1 9.4 4.5a7.8 7.8 0 1 0 10.1 10.1z"/>`)},
	{"跟随系统", "", lineIcon(`<circle cx="12" cy="12" r="8"/><path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor"/>`)},
}

// themeChoice chooses the colours from a sun, a moon and the system's
// mark, side by side in one card: the one chosen fills in.
func (a *app) themeChoice(p palette) {
	sel := a.lib.Setting(settingTheme)
	card(p).Style(style.Padding(6)).Children(func() {
		ui.Row().Style(style.Gap(6)).Children(func() {
			for _, t := range themes {
				on := t.value == sel
				bg, fg := style.Transparent, p.subtle
				if on {
					bg, fg = p.raised, p.ink
				}
				b := ui.ButtonBase().Key("theme-"+t.name).Label(t.name).
					Style(grow, style.Height(84), style.Radius(18), centered, style.TextColor(fg), respond(bg, pick(on, p.raised, p.hover), 0.96),
						style.When(on, style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: p.shade})))
				b.Children(func() {
					ui.Column().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Box().Style(size(28), centered, style.When(on, style.TextColor(p.accent))).Children(func() { ui.Icon(t.icon).Style(size(26)) })
						ui.Text(t.name).Style(style.FontSize(13.5), style.When(on, style.FontWeight(600)))
					})
				})
				b.OnClick(a.on(func() {
					if on {
						return
					}
					if err := a.lib.SetSetting(settingTheme, t.value); err != nil {
						a.status = "保存设置失败：" + err.Error()
					}
					applyThemeSetting(a.lib)
				}))
			}
		})
	})
}

func pick(on bool, yes, no style.Color) style.Color {
	if on {
		return yes
	}
	return no
}

func (a *app) decksPage(p palette) {
	group(p, "牌组", func() {
		if len(a.lib.Decks) == 0 {
			ui.Text("还没有牌组").Style(style.FontSize(14), style.TextColor(p.sub), style.Margin(16, 0))
		}
		for i, d := range a.lib.Decks {
			if i > 0 {
				rule(p)
			}
			ui.Row().Key(fmt.Sprint("deck", d.ID)).Style(style.Height(58), style.Gap(10), style.Align(style.Center)).Children(func() {
				a.thumb(d.ID, leaf(d.Name), 32, 9, p)
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(leaf(d.Name)).Style(style.FontSize(15), style.FontWeight(500), style.SingleLine(true))
					meta := fmt.Sprintf("%d 词 · 已学 %d", a.totals[d.ID], a.stats[d.ID].Learned)
					if up := parent(d.Name); up != "" {
						meta = up + " · " + meta
					}
					ui.Text(meta).Style(style.FontSize(12.5), style.TextColor(p.sub), style.SingleLine(true))
				})
				del := ui.ButtonBase().Key("del").Label("删除 "+d.Name).
					Style(style.Height(30), style.PaddingX(12), style.Radius(15), centered, style.TextColor(p.again), respond(p.raised, p.again.Alpha(0.1), 0.95))
				del.Children(func() { ui.Text("删除").Style(style.FontSize(13), style.FontWeight(600)) })
				del.OnClick(func() {
					a.confirmDelete(d)
				})
			})
		}
	})
	primary(iconPlus, "导入 Anki 牌组", p).Style(style.AlignSelf(style.Center), style.Margin(18, 0, 0, 0)).OnClick(a.on(func() {
		if !a.busy {
			a.pickPackage()
		}
	}))
}

func (a *app) aboutPage(p palette) {
	ui.Column().Style(style.Align(style.Center), style.Gap(6), style.Margin(18, 0, 6, 0)).Children(func() {
		ui.Image(logo).Style(size(76))
		ui.Text("Flick").Style(style.FontSize(22), style.FontWeight(700), style.Margin(8, 0, 0, 0))
		ui.Text("版本 0.1.0").Style(style.FontSize(13), style.TextColor(p.sub))
	})
	group(p, "用到了", func() {
		for i, line := range [][2]string{
			{"记忆算法", "FSRS-6 · open-spaced-repetition"},
			{"界面", "MyGo"},
			{"图标", "Kubai Icons · MIT"},
			{"像素字体", "Pixelify Sans · OFL"},
		} {
			if i > 0 {
				rule(p)
			}
			ui.Row().Key(line[0]).Style(style.Height(48), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(line[0]).Style(style.FontSize(15), style.FontWeight(500))
				ui.Text(line[1]).Style(style.FontSize(13), style.TextColor(p.sub))
			})
		}
	})
}

// group is a titled gray card of rows.
func group(p palette, title string, rows func()) {
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.sub), style.Margin(22, 0, 8, 4))
	card(p).Style(style.Padding(2, 16)).Children(rows)
}

// rule is the hairline between a group's rows.
func rule(p palette) {
	ui.Box().Style(style.Height(1), style.Background(p.line))
}

// settingRow is a setting's name, a note under it if any, and its control
// at the end.
func settingRow(p palette, name, note string, control func()) {
	h := float32(54)
	if note != "" {
		h = 64
	}
	ui.Row().Key(name).Style(style.Height(h), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(name).Style(style.FontSize(15), style.FontWeight(500), style.SingleLine(true))
			if note != "" {
				ui.Text(note).Style(style.FontSize(12), style.TextColor(p.sub), style.SingleLine(true))
			}
		})
		control()
	})
}

// saveQuietly stores a setting as save does, from a box being typed in:
// the views follow it once the page opens again, so as not to be made
// anew under the typing.
func (a *app) saveQuietly(key, value string) {
	if err := a.lib.SetSetting(key, value); err != nil {
		a.status = "保存设置失败：" + err.Error()
		return
	}
	a.refresh()
}

// save stores a setting; the figures that depend on it are read again.
func (a *app) save(key, value string) {
	if err := a.lib.SetSetting(key, value); err != nil {
		a.status = "保存设置失败：" + err.Error()
		return
	}
	a.refresh()
}

// stepRow is a number setting, changed a step at a time with − and +.
func (a *app) stepRow(p palette, name, key string, lo, hi, step float64, format string) {
	v, err := strconv.ParseFloat(a.lib.Setting(key), 64)
	if err != nil {
		v = lo
	}
	settingRow(p, name, "", func() {
		ui.Row().Style(style.Height(34), style.Radius(17), style.Background(p.raised), style.Padding(0, 3), style.Gap(2), style.Align(style.Center)).Children(func() {
			set := func(n float64) {
				n = math.Min(hi, math.Max(lo, n))
				if n != v {
					a.save(key, strconv.FormatFloat(n, 'f', -1, 64))
				}
			}
			stepButton(iconMinus, "减少"+name, v > lo, p).OnClick(a.on(func() { set(v - step) }))
			ui.Textf(format, v).Style(style.FontSize(14), style.FontWeight(600), style.FontFeatures("tnum"), style.MinWidth(58), style.TextAlign(style.Center))
			stepButton(iconPlus, "增加"+name, v < hi, p).OnClick(a.on(func() { set(v + step) }))
		})
	})
}

func stepButton(icon *ui.SVG, label string, enabled bool, p palette) ui.Element {
	col := p.ink
	if !enabled {
		col = p.muted
	}
	b := ui.ButtonBase().Label(label).Disabled(!enabled).
		Style(size(28), style.Radius(14), centered, style.TextColor(col), respond(style.Transparent, p.hover, 0.88))
	b.Children(func() { ui.Icon(icon).Style(size(15)) })
	return b
}

// short is a map in a few characters, for the directory: the way 记得 is.
func (m swipeMap) short() string {
	for _, pr := range presets {
		if pr.m == m {
			return pr.name
		}
	}
	return m.dirOf(library.Good).label() + "记得 · 自定义"
}
