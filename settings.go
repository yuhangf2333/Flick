package main

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"douyin_word/internal/library"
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
	"about":  {"about", "关于刷词", lineIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5M12 7.8h.01"/>`)},
}

var iconChevron = lineIcon(`<path d="m9.5 6 6 6-6 6"/>`)

// settingsView is the 设置 tab's directory.
func (a *app) settingsView(c *ui.Context, p palette) {
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(0, pagePad, 32, pagePad).Children(func() {
			a.plainHeader(c, p, "设置", "刷词 0.1.0")
			a.notices(c, p)

			directory(c, p, "学习", func() {
				a.entry(c, p, "plan", fmt.Sprintf("新词 %s · 复习 %s", a.lib.Setting("new_per_day"), a.lib.Setting("reviews_per_day")))
				rule(c, p)
				a.entry(c, p, "memory", a.memorySummary())
				rule(c, p)
				a.entry(c, p, "swipes", a.ways().short())
			})
			directory(c, p, "显示", func() {
				autoplay := "自动发音"
				if a.lib.Setting(settingAutoplay) == "0" {
					autoplay = "不自动发音"
				}
				a.entry(c, p, "cards", autoplay)
			})
			// The colours, chosen here from three small screens.
			ui.Text(c, "外观").FontSize(13).FontWeight(600).TextColor(p.sub).Margin(22, 0, 8, 4)
			a.themeChoice(c, p)
			directory(c, p, "数据", func() {
				total := 0
				for _, d := range a.lib.Decks {
					if a.topLevel(d) {
						total += a.totals[d.ID]
					}
				}
				a.entry(c, p, "decks", fmt.Sprintf("%d 个 · %d 词", len(a.lib.Decks), total))
			})
			directory(c, p, "帮助", func() {
				g := entryRow(c.Key("guide"), p, iconHelp, "怎么刷", "看演示")
				if g.Clicked() {
					a.openGuide()
				}
				rule(c, p)
				a.entry(c, p, "about", "0.1.0")
			})
			ui.Text(c, "单词和进度只存在这台设备上").FontSize(12).TextColor(p.faint).AlignSelf(ui.Center).Margin(22, 0, 0, 0)
		})
	})
}

// directory is a titled gray card of entries.
func directory(c *ui.Context, p palette, title string, rows func()) {
	ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.sub).Margin(22, 0, 8, 4)
	card(c, p).Padding(2, 14).Children(rows)
}

// entry is a row of the directory that opens a section's page.
func (a *app) entry(c *ui.Context, p palette, id, value string) {
	s := sections[id]
	if entryRow(c.Key("entry-"+id), p, s.icon, s.title, value).Clicked() {
		a.drafts = nil
		a.nav.Push("/settings/" + id)
	}
}

// entryRow is an icon on a white tile, a name, what it is set to, and a
// chevron.
func entryRow(c *ui.Context, p palette, icon *ui.SVG, title, value string) ui.Element {
	b := ui.ButtonBase(c).Height(54).Gap(12).AlignItems(ui.Center).Margin(0, -8).Padding(0, 8).Radius(12).
		FocusRing(false).Label(title)
	respond(b, ui.Transparent, p.hover, 0.99)
	b.Children(func() {
		ui.Box(c).Size(30, 30).Radius(9).Center().Background(p.raised).TextColor(p.ink).Children(func() {
			ui.Icon(c, icon).Size(17, 17)
		})
		ui.Text(c, title).FontSize(15).FontWeight(500).SingleLine().Grow(1).Basis(0)
		ui.Text(c, value).FontSize(13.5).TextColor(p.sub).FontFeatures("tnum").SingleLine().Shrink(1).MaxWidth(190)
		ui.Row(c).TextColor(p.muted).Children(func() { ui.Icon(c, iconChevron).Size(15, 15) })
	})
	return b
}

// settingsPage is a section's page: a bar with the way back and its
// name, and what it sets.
func (a *app) settingsPage(c *ui.Context, p palette, id string) {
	s, ok := sections[id]
	a.subPage(c, p, s.title, func() {
		if !ok {
			ui.Text(c, "没有这一页").TextColor(p.sub)
			return
		}
		switch id {
		case "plan":
			a.planPage(c, p)
		case "memory":
			a.memoryPage(c, p)
		case "swipes":
			a.swipeSettings(c, p)
		case "cards":
			a.cardsPage(c, p)
		case "decks":
			a.decksPage(c, p)
		case "about":
			a.aboutPage(c, p)
		}
	})
	// The guide, opened here, shows over the page.
	a.guideSheet(c, p)
}

// Pages
//------------------------------------------------------------------

func (a *app) planPage(c *ui.Context, p palette) {
	group(c, p, "每天", func() {
		a.stepRow(c, p, "新词", "new_per_day", 0, 200, 5, "%.0f 个")
		rule(c, p)
		a.stepRow(c, p, "复习最多", "reviews_per_day", 0, 2000, 50, "%.0f 次")
	})
	group(c, p, "一天从几点开始", func() {
		a.stepRow(c, p, "新的一天开始于", "day_rollover_hour", 0, 23, 1, "%.0f:00")
	})
}

func (a *app) cardsPage(c *ui.Context, p palette) {
	group(c, p, "声音", func() {
		on := a.lib.Setting(settingAutoplay) != "0"
		settingRow(c, p, "自动播放发音", "", func() {
			if mobile.Switch(c.Key("autoplay"), &on).Changed() {
				v := "1"
				if !on {
					v = "0"
				}
				a.save(settingAutoplay, v)
			}
		})
	})
}

var themeNames = []string{"跟随系统", "浅色", "深色"}
var themeValues = []string{"", "light", "dark"}

func themeIndex(v string) int {
	for i, x := range themeValues {
		if x == v {
			return i
		}
	}
	return 0
}

// themeChoice chooses the colors from three small screens in one card:
// the one chosen ringed in green, a round mark under each.
func (a *app) themeChoice(c *ui.Context, p palette) {
	sel := themeIndex(a.lib.Setting(settingTheme))
	card(c.Key("themes"), p).Padding(16, 10, 14, 10).Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			for i, name := range themeNames {
				on := i == sel
				b := ui.ButtonBase(c.Key("theme"+name)).Grow(1).Basis(0).Padding(6, 0, 8, 0).Radius(16).Label(name)
				respond(b, ui.Transparent, p.hover, 0.97)
				b.Children(func() {
					ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(10).Children(func() {
						// The ring around the screen chosen fades in.
						ring := ui.Box(c).Padding(3).Radius(19)
						ring.Border(2, ring.AnimateColor("ring", pick(on, p.accent, ui.Transparent), fade))
						ring.Children(func() { themePreview(c, i) })
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							mark := ui.Box(c).Size(17, 17).Radius(8.5).Center()
							if on {
								mark.Background(p.accent).TextColor(p.onAccent).Children(func() { ui.Icon(c, iconCheck).Size(10, 10) })
							} else {
								mark.Border(1.5, p.muted)
							}
							t := ui.Text(c, name).FontSize(13.5)
							if on {
								t.FontWeight(600)
							} else {
								t.TextColor(p.subtle)
							}
						})
					})
				})
				if b.Clicked() && !on {
					if err := a.lib.SetSetting(settingTheme, themeValues[i]); err != nil {
						a.status = "保存设置失败：" + err.Error()
					}
					applyThemeSetting(a.lib)
				}
			}
		})
	})
}

func pick(on bool, yes, no ui.Color) ui.Color {
	if on {
		return yes
	}
	return no
}

// screenColors are a theme's colours as the previews draw them: the page,
// a card, the text and the green.
type screenColors struct{ bg, card, ink, accent ui.Color }

var (
	lightScreen = screenColors{ui.Hex("#ffffff"), ui.Hex("#f2f2f2"), ui.Hex("#111111"), ui.Hex("#179838")}
	darkScreen  = screenColors{ui.Hex("#111113"), ui.Hex("#26262a"), ui.Hex("#f3f3f5"), ui.Hex("#34b864")}
)

const previewW, previewH = 70, 116

// themePreview is a tiny screen of the app in a theme's colours: a title,
// a word card with its progress, and the tab bar; the system's is light on
// the left and dark on the right, as one screen.
func themePreview(c *ui.Context, i int) {
	frame := ui.Box(c).Size(previewW, previewH).Radius(14).Clip().Border(1, ui.RGBA(0, 0, 0, 0.1))
	frame.Children(func() {
		switch i {
		case 1:
			miniScreen(c, lightScreen)
		case 2:
			miniScreen(c, darkScreen)
		default:
			miniScreen(c, darkScreen)
			ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(previewW / 2).Clip().Children(func() {
				miniScreen(c, lightScreen)
			})
		}
	})
}

// miniScreen is the screen drawn in one theme, filling the preview.
func miniScreen(c *ui.Context, s screenColors) {
	ui.Column(c).Absolute().Left(0).Top(0).Size(previewW, previewH).Background(s.bg).Padding(12, 8, 8, 8).Gap(4).Children(func() {
		ui.Box(c).Size(28, 5).Radius(2.5).Background(s.ink)
		ui.Box(c).Size(17, 3).Radius(1.5).Background(s.ink.Alpha(0.35))
		ui.Column(c).Height(48).Radius(8).Background(s.card).Margin(6, 0, 0, 0).Padding(0, 7).Justify(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Size(24, 4).Radius(2).Background(s.ink).AlignSelf(ui.Center)
			ui.Box(c).Height(3).Radius(1.5).Background(s.ink.Alpha(0.12)).Children(func() {
				ui.Box(c).Height(3).WidthPercent(60).Radius(1.5).Background(s.accent)
			})
		})
		ui.Box(c).Grow(1)
		ui.Row(c).Justify(ui.SpaceBetween).Padding(0, 4).Children(func() {
			for k := range 4 {
				dot := ui.Box(c.Key(k)).Size(6, 6).Radius(3)
				if k == 0 {
					dot.Background(s.ink)
				} else {
					dot.Background(s.ink.Alpha(0.25))
				}
			}
		})
	})
}

func (a *app) decksPage(c *ui.Context, p palette) {
	group(c, p, "牌组", func() {
		if len(a.lib.Decks) == 0 {
			ui.Text(c, "还没有牌组").FontSize(14).TextColor(p.sub).Margin(16, 0)
		}
		for i, d := range a.lib.Decks {
			if i > 0 {
				rule(c.Key(fmt.Sprint("dr", d.ID)), p)
			}
			ui.Row(c.Key(fmt.Sprint("deck", d.ID))).Height(58).Gap(10).AlignItems(ui.Center).Children(func() {
				a.thumb(c, d.ID, leaf(d.Name), 32, 9, p)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, leaf(d.Name)).FontSize(15).FontWeight(500).SingleLine()
					meta := fmt.Sprintf("%d 词 · 已学 %d", a.totals[d.ID], a.stats[d.ID].Learned)
					if up := parent(d.Name); up != "" {
						meta = up + " · " + meta
					}
					ui.Text(c, meta).FontSize(12.5).TextColor(p.sub).SingleLine()
				})
				del := ui.ButtonBase(c.Key("del")).Height(30).PaddingX(12).Radius(15).Center().TextColor(p.again).
					Label("删除 " + d.Name)
				respond(del, p.raised, p.again.Alpha(0.1), 0.95)
				del.Children(func() { ui.Text(c, "删除").FontSize(13).FontWeight(600) })
				if del.Clicked() {
					a.confirmDelete(d)
				}
			})
		}
	})
	if primary(c.Key("import-settings"), iconPlus, "导入 Anki 牌组", p).AlignSelf(ui.Center).Margin(18, 0, 0, 0).Clicked() && !a.busy {
		a.pickPackage()
	}
}

func (a *app) aboutPage(c *ui.Context, p palette) {
	ui.Column(c).AlignItems(ui.Center).Gap(6).Margin(18, 0, 6, 0).Children(func() {
		ui.Image(c, logo).Size(76, 76)
		ui.Text(c, "刷词").FontSize(22).FontWeight(700).Margin(8, 0, 0, 0)
		ui.Text(c, "版本 0.1.0").FontSize(13).TextColor(p.sub)
	})
	group(c, p, "用到了", func() {
		for i, line := range [][2]string{
			{"记忆算法", "FSRS-6 · open-spaced-repetition"},
			{"界面", "MyGo"},
			{"图标", "Kubai Icons · MIT"},
			{"像素字体", "Pixelify Sans · OFL"},
		} {
			if i > 0 {
				rule(c, p)
			}
			ui.Row(c.Key(line[0])).Height(48).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, line[0]).FontSize(15).FontWeight(500)
				ui.Text(c, line[1]).FontSize(13).TextColor(p.sub)
			})
		}
	})
}

// group is a titled gray card of rows.
func group(c *ui.Context, p palette, title string, rows func()) {
	ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.sub).Margin(22, 0, 8, 4)
	card(c, p).Padding(2, 16).Children(rows)
}

// rule is the hairline between a group's rows.
func rule(c *ui.Context, p palette) {
	ui.Box(c).Height(1).Background(p.line)
}

// settingRow is a setting's name, a note under it if any, and its control
// at the end.
func settingRow(c *ui.Context, p palette, name, note string, control func()) {
	h := float32(54)
	if note != "" {
		h = 64
	}
	ui.Row(c.Key(name)).Height(h).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, name).FontSize(15).FontWeight(500).SingleLine()
			if note != "" {
				ui.Text(c, note).FontSize(12).TextColor(p.sub).SingleLine()
			}
		})
		control()
	})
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
func (a *app) stepRow(c *ui.Context, p palette, name, key string, lo, hi, step float64, format string) {
	v, err := strconv.ParseFloat(a.lib.Setting(key), 64)
	if err != nil {
		v = lo
	}
	settingRow(c, p, name, "", func() {
		ui.Row(c).Height(34).Radius(17).Background(p.raised).Padding(0, 3).Gap(2).AlignItems(ui.Center).Children(func() {
			set := func(n float64) {
				n = math.Min(hi, math.Max(lo, n))
				if n != v {
					a.save(key, strconv.FormatFloat(n, 'f', -1, 64))
				}
			}
			if stepButton(c.Key("minus"), iconMinus, "减少"+name, v > lo, p).Clicked() {
				set(v - step)
			}
			ui.Text(c, fmt.Sprintf(format, v)).FontSize(14).FontWeight(600).FontFeatures("tnum").MinWidth(58).TextAlign(ui.Center)
			if stepButton(c.Key("plus"), iconPlus, "增加"+name, v < hi, p).Clicked() {
				set(v + step)
			}
		})
	})
}

func stepButton(c *ui.Context, s *ui.SVG, label string, enabled bool, p palette) ui.Element {
	b := ui.ButtonBase(c).Size(28, 28).Radius(14).Center().Label(label).Disabled(!enabled)
	col := p.ink
	if !enabled {
		col = p.muted
	}
	b.TextColor(col)
	respond(b, ui.Transparent, p.hover, 0.88)
	b.Children(func() { ui.Icon(c, s).Size(15, 15) })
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
