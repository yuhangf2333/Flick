package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
)

// 设置 › 记忆算法
//------------------------------------------------------------------

// The library schedules with FSRS-6 alone. 记忆算法 is its page: a word's
// forgetting curve, what the four answers give for a new word and for one
// seen ten days ago, the fit to the user's own reviews, the target
// retention, and the steps.

const sampleDays = 10

// memoryPage is FSRS-6's page.
func (a *app) memoryPage(c *ui.Context, p palette) {
	a.fsrsSettings(c, p)
	a.stepsSettings(c, p)
}

// samples is what each answer gives: a row for a new word, one for a word
// last seen sampleDays ago and due today.
func (a *app) samples(c *ui.Context, p palette) {
	fresh, due := a.lib.SamplePreviews(time.Now(), sampleDays)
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

// stepsSettings are the learning and relearning steps and the longest
// interval.
func (a *app) stepsSettings(c *ui.Context, p palette) {
	group(c, p, "步骤", func() {
		a.textRow(c, p, "新词步骤", "learn_steps", "无")
		rule(c, p)
		a.textRow(c, p, "重学步骤", "relearn_steps", "无")
		rule(c, p)
		a.maxIntervalRow(c, p)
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

// memorySummary is what the directory says of the memory model.
func (a *app) memorySummary() string {
	model := "FSRS-6"
	if _, custom := a.lib.CurrentFit(); custom {
		model = "你的参数"
	}
	return strings.Join([]string{model, fmt.Sprintf("%.0f%%", a.retention()*100)}, " · ")
}
