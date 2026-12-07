package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

// 设置 › 记忆算法 › 按你的记录调整
//------------------------------------------------------------------

// FSRS starts from parameters fitted to many people's reviews. Once there
// are enough of the user's own, the library fits the 21 parameters to them,
// as Anki's optimizer does, on a goroutine of its own; the page shows how
// far it is, then how much better the fitted parameters predict what the
// user remembered, and lets them use those or keep the defaults.

// fitJob is a fit running, or finished, on another goroutine. Its fields
// are read under mu: the goroutine writes them.
type fitJob struct {
	mu       sync.Mutex
	progress float64
	done     bool
	fit      library.Fit
	err      error
	cancel   context.CancelFunc
	// shown is progress, for the window to follow.
	shown *ui.Signal[float64]
}

func (j *fitJob) state() (progress float64, done bool, fit library.Fit, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.progress, j.done, j.fit, j.err
}

// fitReviews is how many reviews a fit would learn from; it is counted
// again after the cards change.
func (a *app) fitReviews() int {
	if !a.fitCounted {
		a.fitCount, a.fitCounted = a.lib.History().Reviews(), true
	}
	return a.fitCount
}

// startFit fits the parameters to the review history on a goroutine,
// which tells the window how far it is as it goes.
func (a *app) startFit() {
	c := ui.Current()
	h := a.lib.History()
	ctx, cancel := context.WithCancel(context.Background())
	j := &fitJob{cancel: cancel, shown: ui.NewSignal(0.0)}
	a.fitting = j
	go func() {
		fit, err := h.Fit(ctx, time.Now(), func(done float64) {
			j.mu.Lock()
			j.progress = done
			j.mu.Unlock()
			c.Post(func() { j.shown.Set(done) })
		})
		j.mu.Lock()
		j.done, j.fit, j.err, j.progress = true, fit, err, 1
		j.mu.Unlock()
		c.Post(a.bump)
	}()
}

// stopFit cancels a fit and forgets it.
func (a *app) stopFit() {
	if a.fitting != nil {
		a.fitting.cancel()
		a.fitting = nil
	}
}

// useFit schedules with fit (nil: the defaults) from now on.
func (a *app) useFit(fit *library.Fit) {
	if err := a.lib.UseFit(fit); err != nil {
		a.status = "保存参数失败：" + err.Error()
		return
	}
	a.stopFit()
	a.refresh()
	if fit != nil {
		mygo.Haptics.Success()
	}
}

// better is how much less a fit misses than the defaults, 0..1.
func better(f library.Fit) float64 {
	if f.Default.RMSE <= 0 {
		return 0
	}
	return max(0, 1-f.Fitted.RMSE/f.Default.RMSE)
}

// improves reports whether a fit predicts the history better than the
// defaults do.
func improves(f library.Fit) bool {
	return f.Fitted.LogLoss < f.Default.LogLoss && f.Fitted.RMSE <= f.Default.RMSE
}

// fitSection is the group on the 记忆算法 page.
func (a *app) fitSection(p palette) {
	group(p, "按你的记录调整", func() {
		ui.Column().Key("fit").Style(s.Padding(14, 0, 15, 0)).Children(func() {
			current, custom := a.lib.CurrentFit()
			if j := a.fitting; j != nil {
				_, done, fit, err := j.state()
				switch {
				case !done:
					a.fitRunning(p, j.shown)
				case errors.Is(err, library.ErrTooFewReviews):
					a.stopFit()
				case err != nil:
					a.fitFailed(p, err)
				default:
					a.fitResult(p, fit)
				}
				if a.fitting != nil {
					return
				}
			}
			n := a.fitReviews()
			switch {
			case custom:
				a.fitInUse(p, current)
			case n < library.MinFitReviews:
				a.fitWaiting(p, n)
			default:
				a.fitReady(p, n)
			}
		})
	})
}

// fitTitle is the section's line in bold, and a figure at its end.
func fitTitle(p palette, title, figure string) {
	ui.Row().Style(s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(600), s.Shrink(1))
		if figure != "" {
			ui.Text(figure).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.subtle), s.FontFeatures("tnum"), s.SingleLine(true))
		}
	})
}

func fitNote(p palette, text string) {
	ui.Text(text).Style(s.FontSize(12.5), s.TextColor(p.sub), s.LineHeight(1.5), s.Margin(6, 0, 0, 0))
}

// track is a thin bar filled to done (0..1), gliding when it changes.
func track(p palette, key string, done func() float64, fill s.Color) {
	w := ui.AnimateTo(func() float32 { return float32(100 * min(1, max(0, done()))) }, ui.Smooth)
	ui.Box().Key(key).Style(s.Height(6), s.Radius(3), s.Background(p.track), s.Overflow(s.Clip), s.Margin(12, 0, 2, 0)).Children(func() {
		ui.Box().Style(s.Height(6), s.Radius(3), s.Background(fill), s.Width(func() s.Length { return s.Percent(w.Get()) }))
	})
}

// actions is a row of buttons under a state.
func actions(buttons func()) {
	ui.Row().Style(s.Gap(8), s.Margin(14, 0, 0, 0)).Children(buttons)
}

func (a *app) fitWaiting(p palette, n int) {
	fitTitle(p, fmt.Sprintf("还差 %d 次复习", library.MinFitReviews-n), fmt.Sprintf("%d / %d", n, library.MinFitReviews))
	track(p, "waiting", func() float64 { return float64(n) / float64(library.MinFitReviews) }, p.accentSoft.MixOklab(p.accent, 0.35))
}

func (a *app) fitReady(p palette, n int) {
	fitTitle(p, fmt.Sprintf("可以按你的 %d 次复习调整", n), "")
	actions(func() {
		primary(nil, "开始调整", p).OnClick(a.on(func() { a.startFit() }))
	})
}

func (a *app) fitRunning(p palette, progress *ui.Signal[float64]) {
	ui.Row().Style(s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
		ui.Text("正在调整…").Style(s.FontSize(15), s.FontWeight(600), s.Shrink(1))
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", progress.Get()*100) }).
			Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.subtle), s.FontFeatures("tnum"), s.SingleLine(true))
	})
	track(p, "running", progress.Get, p.accent)
	actions(func() {
		soft(nil, "停下", "", p).OnClick(a.on(func() { a.stopFit() }))
	})
}

func (a *app) fitFailed(p palette, err error) {
	if errors.Is(err, context.Canceled) {
		a.stopFit()
		return
	}
	fitTitle(p, "没调成", "")
	fitNote(p, err.Error())
	actions(func() {
		soft(nil, "再试一次", "", p).OnClick(a.on(func() { a.startFit() }))
	})
}

// fitResult is a finished fit, not used yet: how well each set of
// parameters predicts the history, and the choice.
func (a *app) fitResult(p palette, fit library.Fit) {
	if !improves(fit) {
		fitTitle(p, "默认参数已经很合你", "")
		actions(func() {
			soft(nil, "好", "", p).OnClick(a.on(func() { a.stopFit() }))
		})
		return
	}
	fitTitle(p, "调整好了", fmt.Sprintf("准了 %.0f%%", better(fit)*100))
	misses(p, fit)
	actions(func() {
		primary(nil, "用新参数", p).OnClick(a.on(func() { a.useFit(&fit) }))
		soft(nil, "先不用", "", p).OnClick(a.on(func() { a.stopFit() }))
	})
}

// misses compares how far the defaults' and the fit's predictions are from
// what the user remembered, as bars.
func misses(p palette, fit library.Fit) {
	top := max(fit.Default.RMSE, fit.Fitted.RMSE, 1e-9)
	ui.Column().Key("misses").Style(s.Gap(9), s.Margin(14, 0, 0, 0)).Children(func() {
		for i, m := range []struct {
			name string
			v    float64
			fill s.Color
		}{
			{"默认参数", fit.Default.RMSE, p.column},
			{"你的参数", fit.Fitted.RMSE, p.accent},
		} {
			ui.Row().Key(m.name).Style(s.Height(18), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(m.name).Style(s.FontSize(12.5), s.TextColor(p.subtle), s.Width(56), s.SingleLine(true))
				// Each bar slides out of the start of its clipped lane, the
				// fit's a moment after the defaults'.
				ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(8), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Style(s.Height(8), s.Radius(4), s.Background(m.fill), s.Width(s.Percent(float32(100*m.v/top))),
						s.Enter(s.TranslatePercent(-100, 0)),
						ui.Animate(&ui.Transition{
							Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}, Delay: time.Duration(i) * 140 * time.Millisecond},
							Pose:         true,
							ExitDuration: -1,
						}))
				})
				ui.Textf("%.1f%%", m.v*100).Style(s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"), s.Width(40), s.TextAlign(s.End))
			})
		}
	})
}

// fitInUse is a fit the library schedules with.
func (a *app) fitInUse(p palette, fit library.Fit) {
	fitTitle(p, fmt.Sprintf("已按你的 %d 次复习调整", fit.Reviews), "")
	fitNote(p, fmt.Sprintf("%d月%d日调整 · 预测偏差 %.1f%% → %.1f%%", fit.At.Month(), fit.At.Day(), fit.Default.RMSE*100, fit.Fitted.RMSE*100))
	more := a.fitReviews() - fit.Reviews
	actions(func() {
		note := ""
		if more > 0 {
			note = fmt.Sprintf("+%d", more)
		}
		soft(nil, "重新调整", note, p).OnClick(a.on(func() { a.startFit() }))
		soft(nil, "恢复默认", "", p).OnClick(a.on(func() { a.useFit(nil) }))
	})
}
