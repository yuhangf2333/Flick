package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
)

// 设置 › 记忆算法, and each algorithm's page
//------------------------------------------------------------------

// The library schedules with one of five algorithms. 记忆算法 lists them;
// each opens its own page ("/settings/memory/{id}"): its picture, what the
// four answers give with it for a new word and for one seen ten days ago,
// the way to use it, and its numbers.

type algorithm struct {
	id, name, tag string
	art           *ui.SVG
}

var algorithms = []algorithm{
	{"fsrs", "FSRS-6", "按记忆自动排", drawFSRS},
	{"sm2", "SM-2", "Anki 经典", drawSM2},
	{"ebbinghaus", "艾宾浩斯", "经典复习表", drawEbbinghaus},
	{"leitner", "莱特纳盒子", "一盒一盒升级", drawLeitner},
	{"fixed", "固定间隔", "时间自己定", drawFixed},
}

func algorithmByID(id string) (algorithm, bool) {
	for _, al := range algorithms {
		if al.id == id {
			return al, true
		}
	}
	return algorithms[0], false
}

// currentAlgorithm is the one the library schedules with.
func (a *app) currentAlgorithm() algorithm {
	al, _ := algorithmByID(a.lib.Setting("algorithm"))
	return al
}

const sampleDays = 10

// memoryPage is the list of the algorithms, the one in use marked.
func (a *app) memoryPage(c *ui.Context, p palette) {
	cur := a.currentAlgorithm().id
	card(c.Key("algorithms"), p).Padding(2, 14).Margin(14, 0, 0, 0).Children(func() {
		for i, al := range algorithms {
			if i > 0 {
				rule(c.Key("r-"+al.id), p)
			}
			on := al.id == cur
			b := ui.ButtonBase(c.Key("algo-"+al.id)).Height(70).Gap(12).AlignItems(ui.Center).Margin(0, -8).Padding(0, 8).
				Radius(12).FocusRing(false).Label(al.name)
			respond(b, ui.Transparent, p.hover, 0.99)
			b.Children(func() {
				art := p.faint
				if on {
					art = p.accent
				}
				ui.Row(c).Size(64, 44).Radius(10).Background(p.raised).Center().TextColor(art).Children(func() {
					ui.Icon(c, al.art).Size(52, 19)
				})
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, al.name).FontSize(15.5).FontWeight(600).SingleLine()
					ui.Text(c, al.tag).FontSize(12.5).TextColor(p.sub).SingleLine()
				})
				if on {
					ui.Row(c).Height(24).PaddingX(9).Radius(12).Background(p.accent.Alpha(0.12)).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "使用中").FontSize(12).FontWeight(600).TextColor(p.accent)
					})
				}
				ui.Row(c).TextColor(p.muted).Children(func() { ui.Icon(c, iconChevron).Size(15, 15) })
			})
			if b.Clicked() {
				a.drafts = nil
				a.nav.Push("/settings/memory/" + al.id)
			}
		}
	})
}

// algorithmPage is an algorithm's own page.
func (a *app) algorithmPage(c *ui.Context, p palette, id string) {
	al, ok := algorithmByID(id)
	a.subPage(c, p, al.name, func() {
		if !ok {
			ui.Text(c, "没有这一页").TextColor(p.sub)
			return
		}
		a.algorithmHead(c, p, al)
		a.samples(c, p, al.id)
		switch al.id {
		case "fsrs":
			a.fsrsSettings(c, p)
			a.stepsSettings(c, p)
		case "sm2":
			a.sm2Settings(c, p)
			a.stepsSettings(c, p)
		case "ebbinghaus":
			a.ladderSettings(c, p, "复习时间表", "ebbinghaus_steps")
			a.maxIntervalGroup(c, p)
		case "leitner":
			a.ladderSettings(c, p, "盒子", "leitner_boxes")
			a.maxIntervalGroup(c, p)
		case "fixed":
			a.fixedSettings(c, p)
			a.maxIntervalGroup(c, p)
		}
	})
}

// algorithmHead is the algorithm drawn large, its name, and the way to use
// it, or that it is in use.
func (a *app) algorithmHead(c *ui.Context, p palette, al algorithm) {
	on := a.currentAlgorithm().id == al.id
	card(c.Key("head"), p).Padding(14).Margin(14, 0, 0, 0).Gap(14).Children(func() {
		art := p.muted
		if on {
			art = p.accent
		}
		ui.Row(c).Height(92).Radius(16).Background(p.raised).Center().TextColor(art).Children(func() {
			ui.Icon(c, al.art).Size(180, 66)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 4, 2, 4).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, al.name).FontSize(19).FontWeight(700).SingleLine()
				ui.Text(c, al.tag).FontSize(13).TextColor(p.sub).SingleLine()
			})
			if on {
				ui.Row(c).Height(34).PaddingX(14).Gap(6).Radius(17).Background(p.accent.Alpha(0.12)).AlignItems(ui.Center).TextColor(p.accent).Children(func() {
					ui.Icon(c, iconCheck).Size(13, 13)
					ui.Text(c, "使用中").FontSize(13).FontWeight(600)
				})
			} else if primary(c.Key("use"), nil, "用这个", p).Clicked() {
				a.save("algorithm", al.id)
			}
		})
	})
}

// samples is what each answer gives with the algorithm: a row for a new
// word, one for a word last seen sampleDays ago and due today.
func (a *app) samples(c *ui.Context, p palette, id string) {
	fresh, due := a.lib.SamplePreviewsFor(id, time.Now(), sampleDays)
	card(c.Key("samples"), p).Padding(6, 16).Margin(12, 0, 0, 0).Children(func() {
		row := func(key, name string, pv [4]library.Preview) {
			ui.Row(c.Key(key)).Height(58).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(14).FontWeight(600).Width(78).SingleLine()
				for _, r := range []library.Rating{library.Again, library.Hard, library.Good, library.Easy} {
					ui.Column(c.Key(fmt.Sprint(key, r))).Grow(1).Basis(0).AlignItems(ui.Center).Gap(2).Children(func() {
						ui.Text(c, r.Label()).FontSize(12).FontWeight(600).TextColor(p.rating(r))
						ui.Text(c, pv[r-1].Label).FontSize(14.5).FontWeight(600).FontFeatures("tnum").SingleLine()
					})
				}
			})
		}
		row("new", "新词", fresh)
		rule(c, p)
		row("due", fmt.Sprintf("隔 %d 天", sampleDays), due)
	})
}

// subPage is a page over the settings: a bar with the way back and the
// title, and what it holds, scrolling.
func (a *app) subPage(c *ui.Context, p palette, title string, body func()) {
	ui.Column(c).Fill().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).FillWidth().MaxWidth(pageWidth).Children(func() {
			ui.Row(c).Padding(16, pagePad, 0, pagePad).Gap(10).AlignItems(ui.Center).Children(func() {
				if circle(c.Key("settings-back"), iconBack, "返回", 40, p.fill, p).Clicked() {
					a.nav.Back()
				}
				ui.Text(c, title).FontSize(16).FontWeight(600).Grow(1).Basis(0).TextAlign(ui.Center).SingleLine()
				ui.Box(c).Size(40, 40)
			})
			ui.Scroll(c).Grow(1).Basis(0).Children(func() {
				ui.Column(c).Padding(6, pagePad, 32, pagePad).Children(body)
			})
		})
	})
}

// sm2Settings are SM-2's numbers.
func (a *app) sm2Settings(c *ui.Context, p palette) {
	group(c, p, "间隔", func() {
		a.stepRow(c, p, "毕业间隔", "graduating_interval", 1, 365, 1, "%.0f 天")
		rule(c, p)
		a.stepRow(c, p, "简单间隔", "easy_interval", 1, 365, 1, "%.0f 天")
	})
	group(c, p, "倍数", func() {
		a.ratioRow(c, p, "起始难度", "starting_ease", 1.5, 5, 0.1)
		rule(c, p)
		a.ratioRow(c, p, "简单奖励", "easy_bonus", 1, 3, 0.05)
		rule(c, p)
		a.ratioRow(c, p, "困难间隔", "hard_interval", 0.5, 1.3, 0.05)
		rule(c, p)
		a.ratioRow(c, p, "间隔系数", "interval_modifier", 0.5, 2, 0.05)
		rule(c, p)
		a.ratioRow(c, p, "忘了后保留", "new_interval", 0, 1, 0.05)
	})
}

// ratioRow is a multiplier setting shown as a percentage, changed a step
// at a time.
func (a *app) ratioRow(c *ui.Context, p palette, name, key string, lo, hi, step float64) {
	v, err := strconv.ParseFloat(a.lib.Setting(key), 64)
	if err != nil {
		v = lo
	}
	settingRow(c, p, name, "", func() {
		ui.Row(c).Height(34).Radius(17).Background(p.raised).Padding(0, 3).Gap(2).AlignItems(ui.Center).Children(func() {
			set := func(n float64) {
				n = math.Round(math.Min(hi, math.Max(lo, n))*100) / 100
				if n != v {
					a.save(key, strconv.FormatFloat(n, 'f', -1, 64))
				}
			}
			if stepButton(c.Key("minus"), iconMinus, "减少"+name, v > lo+1e-9, p).Clicked() {
				set(v - step)
			}
			ui.Textf(c, "%.0f%%", v*100).FontSize(14).FontWeight(600).FontFeatures("tnum").MinWidth(58).TextAlign(ui.Center)
			if stepButton(c.Key("plus"), iconPlus, "增加"+name, v < hi-1e-9, p).Clicked() {
				set(v + step)
			}
		})
	})
}

// stepsSettings are the learning and relearning steps and the longest
// interval, which FSRS and SM-2 take.
func (a *app) stepsSettings(c *ui.Context, p palette) {
	group(c, p, "步骤", func() {
		a.textRow(c, p, "新词步骤", "learn_steps", "无")
		rule(c, p)
		a.textRow(c, p, "重学步骤", "relearn_steps", "无")
		rule(c, p)
		a.maxIntervalRow(c, p)
	})
}

// maxIntervalGroup is the longest interval on its own.
func (a *app) maxIntervalGroup(c *ui.Context, p palette) {
	group(c, p, "上限", func() { a.maxIntervalRow(c, p) })
}

// ladderSettings edits a ladder of gaps as text, across the card, and
// draws it as a line of stops.
func (a *app) ladderSettings(c *ui.Context, p palette, title, key string) {
	group(c, p, title, func() {
		ui.Column(c.Key("ladder-edit")).Padding(14, 0, 14, 0).Children(func() {
			a.textBox(c, p, title, key, "").FillWidth().TextAlign(ui.Start)
		})
		steps, err := library.ParseSteps(a.draftOf(key))
		if err != nil || len(steps) == 0 {
			return
		}
		rule(c, p)
		ui.Row(c.Key("ladder")).Wrap().Gap(6).Padding(14, 0, 16, 0).AlignItems(ui.Center).Children(func() {
			for i, s := range steps {
				if i > 0 {
					ui.Row(c.Key(fmt.Sprint("to", i))).TextColor(p.muted).Children(func() { ui.Icon(c, iconChevron).Size(12, 12) })
				}
				ui.Row(c.Key(fmt.Sprint("stop", i))).Height(28).PaddingX(10).Radius(14).Background(p.raised).AlignItems(ui.Center).Children(func() {
					ui.Text(c, durLabel(s)).FontSize(13).FontWeight(600).FontFeatures("tnum")
				})
			}
		})
	})
}

// fixedSettings are the gap each answer gives.
func (a *app) fixedSettings(c *ui.Context, p palette) {
	group(c, p, "每个答案隔多久", func() {
		for i, x := range []struct {
			r   library.Rating
			key string
		}{
			{library.Again, "fixed_again"}, {library.Hard, "fixed_hard"}, {library.Good, "fixed_good"}, {library.Easy, "fixed_easy"},
		} {
			if i > 0 {
				rule(c.Key("r-"+x.key), p)
			}
			a.textRow(c, p, x.r.Label(), x.key, "")
		}
	})
}

// draftOf is what the box of a setting holds: what is being typed, or the
// setting, in Chinese units.
func (a *app) draftOf(key string) string {
	if d, ok := a.drafts[key]; ok {
		return d
	}
	steps, err := library.ParseSteps(a.lib.Setting(key))
	if err != nil {
		return a.lib.Setting(key)
	}
	return stepsText(steps)
}

// stepsText writes gaps as the boxes show them: "1分钟 10分钟", "12小时 1天",
// in units the library reads back.
func stepsText(steps []time.Duration) string {
	parts := make([]string, len(steps))
	for i, d := range steps {
		switch day := 24 * time.Hour; {
		case d%day == 0:
			parts[i] = fmt.Sprintf("%d天", d/day)
		case d%time.Hour == 0:
			parts[i] = fmt.Sprintf("%d小时", d/time.Hour)
		case d%time.Minute == 0:
			parts[i] = fmt.Sprintf("%d分钟", d/time.Minute)
		default:
			parts[i] = fmt.Sprintf("%d秒", d/time.Second)
		}
	}
	return strings.Join(parts, " ")
}

// textRow is a setting of gaps, edited as text at the end of its row.
func (a *app) textRow(c *ui.Context, p palette, name, key, empty string) {
	settingRow(c, p, name, "", func() {
		a.textBox(c, p, name, key, empty).Width(170).TextAlign(ui.End)
	})
}

// textBox edits gaps as text, "1分钟 10分钟" or "1m 10m"; what doesn't read
// shows red and isn't kept.
func (a *app) textBox(c *ui.Context, p palette, name, key, empty string) ui.Element {
	if a.drafts == nil {
		a.drafts = map[string]string{}
	}
	draft := a.draftOf(key)
	_, err := library.ParseSteps(draft)
	in := ui.TextInput(c.Key("in-"+key), &draft).Placeholder(empty).Label(name).FontSize(14)
	if err != nil {
		in.TextColor(p.again)
	}
	if in.Changed() {
		a.drafts[key] = draft
		if steps, err := library.ParseSteps(draft); err == nil {
			a.save(key, library.FormatSteps(steps))
		}
	}
	return in
}

// durLabel is a gap in words: "5分钟", "12小时", "15天".
func durLabel(d time.Duration) string {
	day := 24 * time.Hour
	n := func(v float64, unit string) string {
		return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) + unit
	}
	switch {
	case d >= 365*day && d%(365*day) == 0:
		return n(float64(d)/float64(365*day), "年")
	case d >= 30*day && d%(30*day) == 0:
		return n(float64(d)/float64(30*day), "个月")
	case d >= day:
		return n(float64(d)/float64(day), "天")
	case d >= time.Hour:
		return n(float64(d)/float64(time.Hour), "小时")
	case d >= time.Minute:
		return n(float64(d)/float64(time.Minute), "分钟")
	}
	return n(d.Seconds(), "秒")
}

var maxIntervals = []struct {
	days int
	name string
}{{30, "1 个月"}, {90, "3 个月"}, {180, "半年"}, {365, "1 年"}, {1095, "3 年"}, {3650, "10 年"}, {36500, "100 年"}}

// maxIntervalRow chooses the longest interval from a menu.
func (a *app) maxIntervalRow(c *ui.Context, p palette) {
	cur, _ := strconv.Atoi(a.lib.Setting("max_interval"))
	label := fmt.Sprintf("%d 天", cur)
	for _, m := range maxIntervals {
		if m.days == cur {
			label = m.name
		}
	}
	settingRow(c, p, "最长间隔", "", func() {
		b := ui.ButtonBase(c.Key("max-interval")).Height(34).PaddingX(14).Gap(6).Radius(17).AlignItems(ui.Center).Label("最长间隔 " + label)
		respond(b, p.raised, p.raised.MixOklab(p.ink, 0.06), 0.96)
		b.Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(600)
			ui.Row(c).TextColor(p.sub).Children(func() { ui.Icon(c, iconChevron).Size(13, 13) })
		})
		b.PopoverMenuButton(func(m *ui.Menu) {
			for _, o := range maxIntervals {
				if m.Item(o.name).Checked(o.days == cur).Chosen() {
					a.save("max_interval", strconv.Itoa(o.days))
				}
			}
		})
	})
}

// memorySummary is what the directory says of the algorithm in use.
func (a *app) memorySummary() string {
	al := a.currentAlgorithm()
	if al.id != "fsrs" {
		return al.name
	}
	model := "FSRS-6"
	if _, custom := a.lib.CurrentFit(); custom {
		model = "你的参数"
	}
	return strings.Join([]string{model, fmt.Sprintf("%.0f%%", a.retention()*100)}, " · ")
}
