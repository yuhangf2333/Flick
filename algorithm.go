package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

// 设置 › 记忆算法
//------------------------------------------------------------------

// The library schedules with FSRS-6 alone. 记忆算法 is its page: a word's
// forgetting curve, what the four answers give for a new word and for one
// seen ten days ago, the fit to the user's own reviews, the target
// retention, and the steps.

const sampleDays = 10

// memoryPage is FSRS-6's page.
func (a *app) memoryPage(p palette) {
	a.fsrsSettings(p)
	a.stepsSettings(p)
}

// samples is what each answer gives: a row for a new word, one for a word
// last seen sampleDays ago and due today.
func (a *app) samples(p palette) {
	fresh, due := a.lib.SamplePreviews(time.Now(), sampleDays)
	card(p).Style(s.Padding(6, 16), s.Margin(12, 0, 0, 0)).Children(func() {
		row := func(key, name string, pv [4]library.Preview) {
			ui.Row().Key(key).Style(s.Height(58), s.Align(s.Center)).Children(func() {
				ui.Text(name).Style(s.FontSize(14), s.FontWeight(600), s.Width(78), s.SingleLine(true))
				for _, r := range []library.Rating{library.Again, library.Hard, library.Good, library.Easy} {
					ui.Column().Key(fmt.Sprint(key, r)).Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(2)).Children(func() {
						ui.Text(r.Label()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.rating(r)))
						ui.Text(pv[r-1].Label).Style(s.FontSize(14.5), s.FontWeight(600), s.FontFeatures("tnum"), s.SingleLine(true))
					})
				}
			})
		}
		row("new", "新词", fresh)
		rule(p)
		row("due", fmt.Sprintf("隔 %d 天", sampleDays), due)
	})
}

// subPage is a page over the settings: a bar with the way back and the
// title, and what it holds, scrolling.
func (a *app) subPage(title string, body func(p palette)) {
	ui.Column().Style(fill, s.Align(s.Center)).Children(func() {
		ui.Column().Style(grow, s.Width(s.Fill), s.MaxWidth(pageWidth)).Children(func() {
			a.live(func(p palette) {
				ui.Row().Style(s.Padding(16, pagePad, 0, pagePad), s.Gap(10), s.Align(s.Center)).Children(func() {
					circle(iconBack, "返回", 40, p.fill, p).OnClick(a.nav.Back)
					ui.Text(title).Style(s.FontSize(16), s.FontWeight(600), grow, s.TextAlign(s.Center), s.SingleLine(true))
					ui.Box().Style(size(40))
				})
			})
			ui.ScrollView().Style(grow).Children(func() {
				ui.Column().Style(s.Padding(6, pagePad, 32, pagePad)).Children(func() { a.live(body) })
			})
		})
	})
}

// stepsSettings are the learning and relearning steps and the longest
// interval.
func (a *app) stepsSettings(p palette) {
	group(p, "步骤", func() {
		a.textRow(p, "新词步骤", "learn_steps", "无")
		rule(p)
		a.textRow(p, "重学步骤", "relearn_steps", "无")
		rule(p)
		a.maxIntervalRow(p)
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
func (a *app) textRow(p palette, name, key, empty string) {
	settingRow(p, name, "", func() {
		a.textBox(p, name, key, empty).Style(s.Width(170), s.TextAlign(s.End))
	})
}

// textBox edits gaps as text, "1分钟 10分钟" or "1m 10m"; what doesn't read
// shows red and isn't kept.
func (a *app) textBox(p palette, name, key, empty string) ui.Element {
	if a.drafts == nil {
		a.drafts = map[string]string{}
	}
	draft := ui.NewSignal(a.draftOf(key))
	in := ui.TextInput(draft).Placeholder(empty).OnChange(func() {
		a.drafts[key] = draft.Peek()
		if steps, err := library.ParseSteps(draft.Peek()); err == nil {
			a.saveQuietly(key, library.FormatSteps(steps))
			a.typed.Set(a.typed.Peek() + 1)
		}
	})
	return in.Key("in-"+key).Label(name).Style(s.FontSize(14), s.TextColor(func() s.Color {
		if _, err := library.ParseSteps(draft.Get()); err != nil {
			return p.again
		}
		return p.ink
	}))
}

var maxIntervals = []struct {
	days int
	name string
}{{30, "1 个月"}, {90, "3 个月"}, {180, "半年"}, {365, "1 年"}, {1095, "3 年"}, {3650, "10 年"}, {36500, "100 年"}}

// maxIntervalRow chooses the longest interval from a menu.
func (a *app) maxIntervalRow(p palette) {
	cur, _ := strconv.Atoi(a.lib.Setting("max_interval"))
	label := fmt.Sprintf("%d 天", cur)
	for _, m := range maxIntervals {
		if m.days == cur {
			label = m.name
		}
	}
	settingRow(p, "最长间隔", "", func() {
		b := ui.ButtonBase().Key("max-interval").Label("最长间隔 "+label).
			Style(s.Height(34), s.PaddingX(14), s.Gap(6), s.Radius(17), s.Align(s.Center), respond(p.raised, p.raised.MixOklab(p.ink, 0.06), 0.96))
		b.Children(func() {
			ui.Text(label).Style(s.FontSize(14), s.FontWeight(600))
			ui.Row().Style(s.TextColor(p.sub)).Children(func() { ui.Icon(iconChevron).Style(size(13)) })
		})
		b.PopoverMenuButton(func(m *ui.Menu) {
			for _, o := range maxIntervals {
				m.Item(o.name).Checked(o.days == cur).OnClick(a.on(func() { a.save("max_interval", strconv.Itoa(o.days)) }))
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
