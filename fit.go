package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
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

// startFit fits the parameters to the review history on a goroutine; c
// asks for frames as it goes.
func (a *app) startFit(c *ui.Context) {
	h := a.lib.History()
	ctx, cancel := context.WithCancel(context.Background())
	j := &fitJob{cancel: cancel}
	a.fitting = j
	go func() {
		fit, err := h.Fit(ctx, time.Now(), func(done float64) {
			j.mu.Lock()
			j.progress = done
			j.mu.Unlock()
			c.Invalidate()
		})
		j.mu.Lock()
		j.done, j.fit, j.err, j.progress = true, fit, err, 1
		j.mu.Unlock()
		c.Invalidate()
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
func (a *app) fitSection(c *ui.Context, p palette) {
	group(c, p, "按你的记录调整", func() {
		ui.Column(c.Key("fit")).Padding(14, 0, 15, 0).Children(func() {
			current, custom := a.lib.CurrentFit()
			if j := a.fitting; j != nil {
				progress, done, fit, err := j.state()
				switch {
				case !done:
					a.fitRunning(c, p, progress)
				case errors.Is(err, library.ErrTooFewReviews):
					a.stopFit()
				case err != nil:
					a.fitFailed(c, p, err)
				default:
					a.fitResult(c, p, fit)
				}
				if a.fitting != nil {
					return
				}
			}
			n := a.fitReviews()
			switch {
			case custom:
				a.fitInUse(c, p, current)
			case n < library.MinFitReviews:
				a.fitWaiting(c, p, n)
			default:
				a.fitReady(c, p, n)
			}
		})
	})
}

// fitTitle is the section's line in bold, and a figure at its end.
func fitTitle(c *ui.Context, p palette, title, figure string) {
	ui.Row(c).AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(15).FontWeight(600).Shrink(1)
		if figure != "" {
			ui.Text(c, figure).FontSize(13).FontWeight(600).TextColor(p.subtle).FontFeatures("tnum").SingleLine()
		}
	})
}

func fitNote(c *ui.Context, p palette, text string) {
	ui.Text(c, text).FontSize(12.5).TextColor(p.sub).LineHeight(1.5).Wrap().Margin(6, 0, 0, 0)
}

// track is a thin bar filled to done (0..1), gliding when it changes.
func track(c *ui.Context, p palette, key string, done float64, fill ui.Color) {
	ui.Box(c.Key(key)).Height(6).Radius(3).Background(p.track).Clip().Margin(12, 0, 2, 0).Children(func() {
		bar := ui.Box(c).Height(6).Radius(3).Background(fill)
		bar.WidthPercent(bar.AnimateTo("w", float32(100*min(1, max(0, done))), ui.Smooth))
	})
}

// actions is a row of buttons under a state.
func actions(c *ui.Context, buttons func()) {
	ui.Row(c).Gap(8).Margin(14, 0, 0, 0).Children(buttons)
}

func (a *app) fitWaiting(c *ui.Context, p palette, n int) {
	fitTitle(c, p, fmt.Sprintf("还差 %d 次复习", library.MinFitReviews-n), fmt.Sprintf("%d / %d", n, library.MinFitReviews))
	track(c, p, "waiting", float64(n)/float64(library.MinFitReviews), p.accentSoft.MixOklab(p.accent, 0.35))
}

func (a *app) fitReady(c *ui.Context, p palette, n int) {
	fitTitle(c, p, fmt.Sprintf("可以按你的 %d 次复习调整", n), "")
	actions(c, func() {
		if primary(c.Key("start"), nil, "开始调整", p).Clicked() {
			a.startFit(c)
		}
	})
}

func (a *app) fitRunning(c *ui.Context, p palette, progress float64) {
	fitTitle(c, p, "正在调整…", fmt.Sprintf("%.0f%%", progress*100))
	track(c, p, "running", progress, p.accent)
	actions(c, func() {
		if soft(c.Key("stop"), nil, "停下", "", p).Clicked() {
			a.stopFit()
		}
	})
}

func (a *app) fitFailed(c *ui.Context, p palette, err error) {
	if errors.Is(err, context.Canceled) {
		a.stopFit()
		return
	}
	fitTitle(c, p, "没调成", "")
	fitNote(c, p, err.Error())
	actions(c, func() {
		if soft(c.Key("retry"), nil, "再试一次", "", p).Clicked() {
			a.startFit(c)
		}
	})
}

// fitResult is a finished fit, not used yet: how well each set of
// parameters predicts the history, and the choice.
func (a *app) fitResult(c *ui.Context, p palette, fit library.Fit) {
	if !improves(fit) {
		fitTitle(c, p, "默认参数已经很合你", "")
		actions(c, func() {
			if soft(c.Key("ok"), nil, "好", "", p).Clicked() {
				a.stopFit()
			}
		})
		return
	}
	fitTitle(c, p, "调整好了", fmt.Sprintf("准了 %.0f%%", better(fit)*100))
	misses(c, p, fit)
	actions(c, func() {
		if primary(c.Key("use"), nil, "用新参数", p).Clicked() {
			a.useFit(&fit)
		}
		if soft(c.Key("skip"), nil, "先不用", "", p).Clicked() {
			a.stopFit()
		}
	})
}

// misses compares how far the defaults' and the fit's predictions are from
// what the user remembered, as bars.
func misses(c *ui.Context, p palette, fit library.Fit) {
	top := max(fit.Default.RMSE, fit.Fitted.RMSE, 1e-9)
	ui.Column(c.Key("misses")).Gap(9).Margin(14, 0, 0, 0).Children(func() {
		for i, m := range []struct {
			name string
			v    float64
			fill ui.Color
		}{
			{"默认参数", fit.Default.RMSE, p.column},
			{"你的参数", fit.Fitted.RMSE, p.accent},
		} {
			ui.Row(c.Key(m.name)).Height(18).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m.name).FontSize(12.5).TextColor(p.subtle).Width(56).SingleLine()
				// Each bar slides out of the start of its clipped lane, the
				// fit's a moment after the defaults'.
				ui.Box(c).Grow(1).Basis(0).Height(8).Radius(4).Clip().Children(func() {
					ui.Box(c).Height(8).Radius(4).Background(m.fill).WidthPercent(float32(100 * m.v / top)).
						Transition(ui.ElementTransition{
							Enter:        &ui.Motion{XPercent: -100, Opacity: 1},
							Animation:    &ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}, Delay: time.Duration(i) * 140 * time.Millisecond},
							ExitDuration: -1,
						})
				})
				ui.Textf(c, "%.1f%%", m.v*100).FontSize(12.5).FontWeight(600).FontFeatures("tnum").Width(40).TextAlign(ui.End)
			})
		}
	})
}

// fitInUse is a fit the library schedules with.
func (a *app) fitInUse(c *ui.Context, p palette, fit library.Fit) {
	fitTitle(c, p, fmt.Sprintf("已按你的 %d 次复习调整", fit.Reviews), "")
	fitNote(c, p, fmt.Sprintf("%d月%d日调整 · 预测偏差 %.1f%% → %.1f%%", fit.At.Month(), fit.At.Day(), fit.Default.RMSE*100, fit.Fitted.RMSE*100))
	more := a.fitReviews() - fit.Reviews
	actions(c, func() {
		note := ""
		if more > 0 {
			note = fmt.Sprintf("+%d", more)
		}
		if soft(c.Key("refit"), nil, "重新调整", note, p).Clicked() {
			a.startFit(c)
		}
		if soft(c.Key("reset"), nil, "恢复默认", "", p).Clicked() {
			a.useFit(nil)
		}
	})
}
