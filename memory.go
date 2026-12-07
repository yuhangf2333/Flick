package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

// 设置 › 记忆算法
//------------------------------------------------------------------

// The library schedules with FSRS-6, as Anki does: with its default
// parameters (checked against the reference implementation, py-fsrs
// 6.3.4, to within 1e-14 over 36 000 random reviews), or with parameters
// fitted to the user's own reviews (fit.go). The page shows what the one
// thing it lets the user choose, the target retention, does: a word's
// forgetting curve, and the day it comes back.

// forgetting is FSRS-6's forgetting curve for a set of parameters: its
// shape is the 21st parameter, the decay.
type forgetting struct{ decay, factor float64 }

func forgettingOf(p library.Params) forgetting {
	decay := -p[20]
	return forgetting{decay, math.Pow(0.9, 1/decay) - 1}
}

// recall is the chance a word of stability s days is remembered t days
// after it was last seen.
func (f forgetting) recall(t, s float64) float64 {
	return math.Pow(1+f.factor*t/s, f.decay)
}

// dueAfter is how many days after it was seen a word of stability s falls
// to the retention r: when it comes back.
func (f forgetting) dueAfter(s, r float64) float64 {
	return s * (math.Pow(r, 1/f.decay) - 1) / f.factor
}

// useFSRS sets a library that was set to another algorithm, when the app
// offered five, back to FSRS-6, the one it offers now.
func useFSRS(lib *library.Library) {
	if lib.Setting("algorithm") != "fsrs" {
		_ = lib.SetSetting("algorithm", "fsrs")
	}
}

// retention is the target the library schedules for.
func (a *app) retention() float64 {
	v, err := strconv.ParseFloat(a.lib.Setting("desired_retention"), 64)
	if err != nil || v <= 0 || v >= 1 {
		return 0.9
	}
	return v
}

// fsrsSettings are FSRS's part of the 记忆算法 page: a word's forgetting
// curve, what each answer gives, the fit to the user's reviews and the
// target retention. The slider moves the curve as it goes.
func (a *app) fsrsSettings(p palette) {
	const stability = 10.0 // a word that has been remembered for a while
	_, custom := a.lib.CurrentFit()
	f := forgettingOf(a.lib.Params())
	pct := ui.NewSignal(math.Round(a.retention() * 100))
	r := func() float64 { return pct.Get() / 100 }
	due := func() float64 { return f.dueAfter(stability, r()) }
	shownDue := ui.AnimateTo(func() float32 { return float32(due()) }, counting)
	card(p).Style(style.Padding(17, 18, 18, 18), style.Margin(14, 0, 0, 0)).Children(func() {
		ui.Row().Style(style.Height(20), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("一个词会怎样被忘掉").Style(style.FontSize(14), style.TextColor(p.subtle))
			model := "FSRS-6"
			if custom {
				model = "FSRS-6 · 你的参数"
			}
			ui.Text(model).Style(style.FontSize(13), style.FontWeight(700))
		})
		ui.Row().Key("due").Style(style.Align(style.Baseline), style.Gap(6), style.Margin(10, 0, 0, 0)).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%.0f", shownDue.Get()) }).Style(style.Font(pixel), style.FontSize(38), style.LineHeight(1.1))
			ui.Text("天后再见").Style(style.FontSize(14), style.FontWeight(500), style.TextColor(p.subtle))
		})
		forgettingCurve(p, f, stability, r, due)
	})

	// What the answers give follows the target as the slider keeps it.
	ui.Dynamic(func() {
		a.typed.Get()
		v := strconv.FormatFloat(pct.Get()/100, 'f', 2, 64)
		if v != a.lib.Setting("desired_retention") {
			a.saveQuietly("desired_retention", v)
		}
		a.samples(p)
	})
	a.fitSection(p)

	group(p, "目标记住率", func() {
		ui.Column().Key("retention").Style(style.Padding(14, 0, 14, 0), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text("复习时还记得的比例").Style(style.FontSize(15), style.FontWeight(500))
				ui.Textf("%.0f%%", pct).Style(style.FontSize(15), style.FontWeight(700), style.FontFeatures("tnum"))
			})
			ui.StepSlider(pct, 80, 97, 1).Label("目标记住率")
			ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text("80%").Style(style.FontSize(11.5), style.TextColor(p.faint))
				ui.Text("97%").Style(style.FontSize(11.5), style.TextColor(p.faint))
			})
		})
		rule(p)
		ui.Row().Style(style.Height(50), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("复习量").Style(style.FontSize(15), style.FontWeight(500))
			ui.Text(func() string {
				return fmt.Sprintf("约为 90%% 时的 %.1f 倍", f.dueAfter(stability, 0.9)/due())
			}).Style(style.FontSize(14), style.FontWeight(600), style.FontFeatures("tnum"))
		})
	})
}

// forgettingCurve draws a word's chance of being remembered over the next
// 40 days as columns, as the 统计 tab draws time: green while it stays above
// the target, the day it falls to it marked, gray after; a dashed line at
// the target.
func forgettingCurve(p palette, f forgetting, s float64, r, due func() float64) {
	const days, height = 40, float32(86)
	const floor = 0.6 // the chart's bottom: 60%
	h := func(v float64) float32 { return float32((v-floor)/(1-floor)) * height }
	line := ui.AnimateTo(func() float32 { return h(r()) }, ui.Snappy)
	ui.Box().Key("curve-chart").Style(style.Height(height+18), style.Margin(14, 0, 0, 0)).Children(func() {
		ui.Box().Style(absolute, style.Left(0), style.Right(0), style.Height(1.3), style.BorderWidth(0.65), style.BorderColor(p.column),
			style.BorderStyle(style.Dashed), style.Bottom(line.Get))
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", r()*100) }).
			Style(style.FontSize(9), style.FontWeight(600), style.TextColor(p.subtle), absolute, style.Right(2), style.Bottom(func() float32 { return line.Get() + 3 }))
		ui.Row().Style(absolute, style.Left(0), style.Right(0), style.Bottom(0), style.Height(height), style.Align(style.End)).Children(func() {
			for t := 0; t <= days; t++ {
				v := f.recall(float64(t), s)
				col := func() style.Color {
					reviewDay := int(math.Round(due()))
					switch {
					case t == reviewDay:
						return p.accent
					case t < reviewDay:
						return p.accentSoft
					}
					return p.track
				}
				ui.Row().Key(t).Style(grow, style.Height(height), style.Align(style.End), style.Justify(style.Center)).Children(func() {
					ui.Box().Style(style.Width(4.2), style.Height(max(2, h(v))), style.Radius(2.1), style.Background(col),
						ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond}, Colors: true}))
				})
			}
		})
	})
	ui.Row().Style(style.Justify(style.SpaceBetween), style.Margin(6, 0, 0, 0)).Children(func() {
		for _, t := range []int{0, 10, 20, 30, 40} {
			label := fmt.Sprintf("%d天", t)
			if t == 0 {
				label = "今天"
			}
			ui.Text(label).Key(fmt.Sprint("tick", t)).Style(style.FontSize(9.5), style.TextColor(p.faint))
		}
	})
}
