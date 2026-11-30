package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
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
// target retention.
func (a *app) fsrsSettings(c *ui.Context, p palette) {
	r := a.retention()
	const stability = 10.0 // a word that has been remembered for a while
	_, custom := a.lib.CurrentFit()
	f := forgettingOf(a.lib.Params())
	due := f.dueAfter(stability, r)
	card(c.Key("curve"), p).Padding(17, 18, 18, 18).Margin(14, 0, 0, 0).Children(func() {
		ui.Row(c).Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "一个词会怎样被忘掉").FontSize(14).TextColor(p.subtle)
			model := "FSRS-6"
			if custom {
				model = "FSRS-6 · 你的参数"
			}
			ui.Text(c, model).FontSize(13).FontWeight(700)
		})
		big := ui.Row(c.Key("due")).AlignItems(ui.Baseline).Gap(6).Margin(10, 0, 0, 0)
		shown := counted(big, "d", due)
		big.Children(func() {
			ui.Textf(c, "%.0f", shown).Font(pixel).FontSize(38).LineHeight(1.1)
			ui.Text(c, "天后再见").FontSize(14).FontWeight(500).TextColor(p.subtle)
		})
		forgettingCurve(c, p, f, stability, r, due)
	})

	a.samples(c, p)
	a.fitSection(c, p)

	group(c, p, "目标记住率", func() {
		ui.Column(c.Key("retention")).Padding(14, 0, 14, 0).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "复习时还记得的比例").FontSize(15).FontWeight(500)
				ui.Textf(c, "%.0f%%", r*100).FontSize(15).FontWeight(700).FontFeatures("tnum")
			})
			pct := math.Round(r * 100)
			if ui.Slider(c, &pct, 80, 97).Step(1).Label("目标记住率").Changed() {
				a.save("desired_retention", strconv.FormatFloat(pct/100, 'f', 2, 64))
			}
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "80%").FontSize(11.5).TextColor(p.faint)
				ui.Text(c, "97%").FontSize(11.5).TextColor(p.faint)
			})
		})
		rule(c, p)
		load := f.dueAfter(stability, 0.9) / due
		ui.Row(c).Height(50).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "复习量").FontSize(15).FontWeight(500)
			ui.Textf(c, "约为 90%% 时的 %.1f 倍", load).FontSize(14).FontWeight(600).FontFeatures("tnum")
		})
	})
}

// forgettingCurve draws a word's chance of being remembered over the next
// 40 days as columns, as the 统计 tab draws time: green while it stays above
// the target, the day it falls to it marked, gray after; a dashed line at
// the target.
func forgettingCurve(c *ui.Context, p palette, f forgetting, s, r, due float64) {
	const days, height = 40, float32(86)
	const floor = 0.6 // the chart's bottom: 60%
	h := func(v float64) float32 { return float32((v-floor)/(1-floor)) * height }
	reviewDay := int(math.Round(due))
	ui.Box(c.Key("curve-chart")).Height(height+18).Margin(14, 0, 0, 0).Children(func() {
		line := ui.Box(c).Absolute().Left(0).Right(0).Height(1.3).Border(0.65, p.column).BorderStyle(ui.BorderDashed)
		line.Bottom(line.AnimateTo("line", h(r), ui.Snappy))
		ui.Textf(c, "%.0f%%", r*100).FontSize(9).FontWeight(600).TextColor(p.subtle).Absolute().Right(2).
			Bottom(h(r) + 3)
		ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(height).AlignItems(ui.End).Children(func() {
			for t := 0; t <= days; t++ {
				v := f.recall(float64(t), s)
				col := p.track
				switch {
				case t == reviewDay:
					col = p.accent
				case t < reviewDay:
					col = p.accentSoft
				}
				ui.Row(c.Key(t)).Grow(1).Basis(0).Height(height).AlignItems(ui.End).Justify(ui.Center).Children(func() {
					bar := ui.Box(c).Width(4.2).Height(max(2, h(v))).Radius(2.1)
					bar.Background(bar.AnimateColor("c", col, ui.Animation{Duration: 220 * time.Millisecond}))
				})
			}
		})
	})
	ui.Row(c).Justify(ui.SpaceBetween).Margin(6, 0, 0, 0).Children(func() {
		for _, t := range []int{0, 10, 20, 30, 40} {
			label := fmt.Sprintf("%d天", t)
			if t == 0 {
				label = "今天"
			}
			ui.Text(c.Key(fmt.Sprint("tick", t)), label).FontSize(9.5).TextColor(p.faint)
		}
	})
}
