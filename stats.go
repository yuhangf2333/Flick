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

// 统计
//------------------------------------------------------------------

// statsView is the 统计 tab.
func (a *app) statsView() {
	// The range's total rolls to the new one as the range changes.
	total := ui.AnimateTo(func() float32 {
		a.ver.Get()
		if a.busy || len(a.lib.Decks) == 0 {
			return 0
		}
		return float32(a.timeFigures(time.Now()).total)
	}, counting)
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Padding(0, pagePad, 32, pagePad)).Children(func() {
			a.live(func(p palette) {
				a.plainHeader(p, "统计", today())
				a.notices(p)
				if a.busy {
					return
				}
				if len(a.lib.Decks) == 0 {
					empty(p, "calendar", "还没有统计", "导入一个牌组，刷过几张之后这里会有图。")
					return
				}
				a.statsPage(p, total)
			})
		})
	})
}

// The 统计 tab holds the Articles cards: time spent as columns over a day,
// a week or the month, the month as a calendar of dots, today's work as
// one bar in a segment per deck, the answers by rating, and the reviews
// the next days hold.
func (a *app) statsPage(p palette, shown *ui.Animated) {
	a.timeCard(p, shown)
	a.streakCard(p)
	a.ratingsCard(p)
	a.forecastCard(p)
	a.queueCard(p)
	learned, mature, total := a.all.Learned, a.all.Mature, 0
	for _, d := range a.lib.Decks {
		if a.topLevel(d) {
			total += a.totals[d.ID]
		}
	}
	ui.Textf("已学 %d · 已掌握 %d · 共 %d 词", learned, mature, total).
		Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.faint), style.FontFeatures("tnum"), style.AlignSelf(style.Center), style.Margin(20, 0, 0, 0))
}

// column is one of the time chart's: a day, or an hour of today.
type column struct {
	minutes  float64
	answered int
	// future periods show as a dot; live is the one now is in, still
	// filling, drawn paler.
	future, live bool
}

// tick is a label under column i.
type tick struct {
	i     int
	text  string
	align style.Alignment
}

// series is what the time chart shows for its range.
type series struct {
	cols  []column
	ticks []tick
	// full counts the periods the average is over: those already over.
	full int
	// barW is the columns' width.
	barW float32
	sub  func(avg int) string
}

func activityColumn(act library.Activity) column {
	return column{minutes: act.Taken.Minutes(), answered: act.Answered}
}

// monthDays is the days of the current month up to today, from the
// study history, and the length of the month.
func (a *app) monthDays() (days []library.Activity, month time.Month, length int) {
	if len(a.days) == 0 {
		return nil, time.Now().Month(), 30
	}
	today := a.days[len(a.days)-1].Start.In(time.Local)
	y, m, _ := today.Date()
	for _, act := range a.days {
		if ay, am, _ := act.Start.In(time.Local).Date(); ay == y && am == m {
			days = append(days, act)
		}
	}
	return days, m, time.Date(y, m+1, 0, 12, 0, 0, 0, time.Local).Day()
}

func (a *app) timeSeries(now time.Time) series {
	switch a.timeRange {
	case rangeDay:
		s := series{barW: 7.4, sub: func(int) string {
			n := 0
			for _, h := range a.hours {
				n += h.Answered
			}
			return fmt.Sprintf("今天 · 刷了 %d 个", n)
		}}
		for i, h := range a.hours {
			col := activityColumn(h)
			col.future = h.Start.After(now)
			col.live = !col.future && !now.After(h.Start.Add(time.Hour))
			s.cols = append(s.cols, col)
			if i%6 == 0 || i == len(a.hours)-1 {
				t := tick{i: i, text: fmt.Sprintf("%d:00", h.Start.In(time.Local).Hour()), align: style.Center}
				if i == 0 {
					t.align = style.Start
				} else if i == len(a.hours)-1 {
					t.align = style.End
				}
				s.ticks = append(s.ticks, t)
			}
		}
		return s
	case rangeWeek:
		week := a.days[max(len(a.days)-7, 0):]
		s := series{barW: 22, full: len(week) - 1, sub: func(avg int) string {
			return fmt.Sprintf("近 7 天 · 平均 %d 分钟/天", avg)
		}}
		for i, act := range week {
			col := activityColumn(act)
			col.live = i == len(week)-1
			s.cols = append(s.cols, col)
			wd := act.Start.In(time.Local).Weekday()
			s.ticks = append(s.ticks, tick{i: i, text: []string{"日", "一", "二", "三", "四", "五", "六"}[wd], align: style.Center})
		}
		return s
	}
	days, month, length := a.monthDays()
	s := series{barW: 6.4, full: len(days) - 1, sub: func(avg int) string {
		return fmt.Sprintf("%d月 · 平均 %d 分钟/天", month, avg)
	}}
	for d := 1; d <= length; d++ {
		var col column
		if d <= len(days) {
			col = activityColumn(days[d-1])
			col.live = d == len(days)
		} else {
			col.future = true
		}
		s.cols = append(s.cols, col)
	}
	s.ticks = []tick{
		{0, fmt.Sprintf("%d月1日", month), style.Start},
		{7, "8", style.Center}, {14, "15", style.Center}, {21, "22", style.Center},
		{length - 1, strconv.Itoa(length), style.End},
	}
	return s
}

// minutesText writes a time as the pixel figure does: "8h 19m", "12m".
func minutesText(m float64) string {
	n := int(math.Round(m))
	if n >= 60 {
		return fmt.Sprintf("%dh %dm", n/60, n%60)
	}
	if n == 0 && m > 0 {
		return "<1m"
	}
	return fmt.Sprintf("%dm", n)
}

// timeFigures is the time chart's range: its series, the total, the
// tallest column and the average of the periods over.
type timeFigures struct {
	s           series
	total, peak float64
	avg         int
}

func (a *app) timeFigures(now time.Time) timeFigures {
	f := timeFigures{s: a.timeSeries(now)}
	var done float64
	for i, col := range f.s.cols {
		f.total += col.minutes
		f.peak = max(f.peak, col.minutes)
		if i < f.s.full {
			done += col.minutes
		}
	}
	if f.s.full > 0 {
		f.avg = int(math.Round(done / float64(f.s.full)))
	}
	return f
}

// timeCard is the Articles "Reading time" card: the range's total in the
// pixel face, its average, and a column per period; the tallest, or the
// one under the pointer, in green with its time over it.
func (a *app) timeCard(p palette, shown *ui.Animated) {
	f := a.timeFigures(time.Now())
	s, peak, avg := f.s, f.peak, f.avg
	const chartH, barMax = float32(66), float32(43)
	height := func(m float64) float32 {
		return max(3, float32(m/peak)*barMax)
	}
	// The column the tag stands over: the one under the pointer, else the
	// tallest of those that are over.
	tallest := -1
	best := 0.0
	for i, col := range s.cols {
		if !col.live && col.minutes > best {
			tallest, best = i, col.minutes
		}
	}
	if tallest < 0 && len(s.cols) > 0 && s.cols[len(s.cols)-1].minutes > 0 {
		tallest = len(s.cols) - 1
	}
	active := func() int {
		if h := a.barHover.Get() - 1; h >= 0 && h < len(s.cols) && s.cols[h].minutes > 0 {
			return h
		}
		return tallest
	}

	card(p).Style(style.Padding(17.5, 17, 20, 18), style.Margin(14, 0, 0, 0), rise(0)).Children(func() {
		ui.Row().Style(style.Height(30), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("刷词时长").Style(style.FontSize(14), style.FontWeight(500), style.TextColor(p.subtle))
			a.rangeControl(p)
		})
		ui.Text(func() string { return minutesText(float64(shown.Get())) }).
			Style(style.Font(pixel), style.FontSize(38), style.LetterSpacing(-0.4), style.LineHeight(1.15), style.Margin(8, 0, 0, 0))
		ui.Text(s.sub(avg)).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.faint), style.Margin(2, 0, 0, 0))

		// The columns grow up out of the baseline, one after another, as a
		// range comes in.
		ui.Box().Style(style.Height(chartH), style.Margin(10, 0, 0, 0), style.Overflow(style.Clip)).Children(func() {
			if avg > 0 && peak > 0 {
				ui.Box().Style(absolute, style.Left(0), style.Right(0), style.Bottom(height(float64(avg))), style.Height(1.3), style.BorderWidth(0.65), style.BorderColor(p.column), style.BorderStyle(style.Dashed))
			}
			ui.Row().Style(absolute, style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Align(style.End)).Children(func() {
				for i, col := range s.cols {
					cell := ui.Column().Style(style.Grow(1), style.Basis(0), style.Height(chartH), style.Justify(style.End), style.Align(style.Center))
					if col.minutes > 0 {
						cell.OnHover(func(in bool) {
							switch {
							case in:
								a.barHover.Set(i + 1)
							case a.barHover.Peek() == i+1:
								a.barHover.Set(0)
							}
						})
					}
					cell.Children(func() {
						if col.minutes == 0 {
							ui.Box().Style(size(3.8), style.Radius(1.9), style.Background(p.muted))
							return
						}
						h := height(col.minutes)
						ui.Box().Style(style.Width(s.barW), style.Height(h), style.Radius(1.6),
							style.Background(func() style.Color {
								switch {
								case i == active():
									return p.accent
								case col.live:
									return p.columnLive
								}
								return p.column
							}),
							entering(style.Enter(style.Y(h))),
							ui.Animate(&ui.Transition{
								Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.1}, Delay: time.Duration(i) * 14 * time.Millisecond},
								Pose:      true,
							}),
							ui.Animate(&ui.Transition{Animation: fade, Colors: true}))
					})
				}
			})
			ui.Show(func() bool { return active() >= 0 }, func() {
				label := func() string {
					if i := active(); i >= 0 {
						return minutesText(s.cols[i].minutes)
					}
					return ""
				}
				w := func() float32 { return 16 + 6.4*float32(len(label())) }
				ui.Row().Style(absolute,
					style.Top(func() float32 {
						if i := active(); i >= 0 {
							return chartH - height(s.cols[i].minutes) - 22.5
						}
						return 0
					}),
					style.Left(func() style.Length {
						return style.Percent((float32(max(active(), 0)) + 0.5) / float32(len(s.cols)) * 100)
					}),
					style.X(func() float32 { return -w() / 2 }), style.Width(w), style.Height(20),
					style.Radius(6), centered, style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.line)).
					Children(func() {
						ui.Text(label).Style(style.FontSize(10.5), style.FontWeight(600), style.FontFeatures("tnum"))
					})
			})
			// The average's name, over the columns, on a patch of the card.
			if avg > 0 && peak > 0 {
				ui.Row().Style(absolute, style.Right(0), style.Bottom(height(float64(avg))+3), style.Height(15), style.Padding(0, 4, 0, 4), style.Radius(4), style.Background(p.card), style.Align(style.Center)).Children(func() {
					ui.Textf("平均 %dm", avg).Style(style.FontSize(9.5), style.FontWeight(600), style.TextColor(p.subtle), style.FontFeatures("tnum"))
				})
			}
			if peak == 0 {
				ui.Text("这段时间还没有刷过").Style(style.FontSize(12.5), style.TextColor(p.faint), absolute, style.Top(18), style.Left(0), style.Right(0), style.TextAlign(style.Center))
			}
		})
		ui.Box().Style(style.Height(12), style.Margin(8, 0, 0, 0)).Children(func() {
			for _, t := range s.ticks {
				const w = 60
				l := ui.Text(t.text).Style(style.FontSize(9.5), style.LineHeight(1.2), style.TextColor(p.faint), style.FontFeatures("tnum"), style.Width(w), absolute, style.Top(0), style.TextAlign(t.align))
				switch t.align {
				case style.Start:
					l.Style(style.Left(0))
				case style.End:
					l.Style(style.Right(0))
				default:
					l.Style(style.Left(style.Percent((float32(t.i)+0.5)/float32(len(s.cols))*100)), style.Translate(-w/2, 0))
				}
			}
		})
	})
}

// rangeControl switches the time chart between 日, 周 and 月, as the
// Articles card's Day / Week / Month.
func (a *app) rangeControl(p palette) {
	names := []string{"日", "周", "月"}
	ui.Row().Style(style.Height(30), style.Padding(3.5), style.Radius(999), style.Background(p.fill.MixOklab(p.ink, 0.035))).
		Role(ui.RoleRadioGroup).Label("时间范围").Children(func() {
		for i, name := range names {
			on := i == a.timeRange
			col := p.sub
			b := ui.ButtonBase().Role(ui.RoleRadio).Label(name).Style(style.Height(23), style.PaddingX(13), style.Radius(999), centered)
			if on {
				b.Style(style.Background(p.raised), style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: style.RGBA(0, 0, 0, 0.08)}))
				col = p.ink
			}
			b.Children(func() {
				ui.Text(name).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(col))
			})
			b.OnClick(a.on(func() {
				if a.timeRange != i {
					a.timeRange = i
					a.barHover.Set(0)
				}
			}))
		}
	})
}

// streakCard is the month as two rows of dots, as the Articles "day
// streak" card: a day is greener the more of the daily goal it did,
// today is ringed, and the days to come are empty circles. Pointed at, a
// dot tells its day's count.
func (a *app) streakCard(p palette) {
	days, month, length := a.monthDays()
	goal := 20
	if n, err := strconv.Atoi(a.lib.Setting("new_per_day")); err == nil && n > 0 {
		goal = n
	}
	level := func(n int) style.Color {
		switch {
		case n == 0:
			return p.dot
		case n*2 < goal:
			return p.accentSoft
		case n < goal:
			return p.accentMid
		}
		return p.accent
	}
	note := func() string {
		d := a.dotHover.Get()
		if d <= 0 {
			return fmt.Sprintf("%d月", month)
		}
		s := fmt.Sprintf("%d月%d日", month, d)
		if d <= len(days) {
			s += fmt.Sprintf(" · %d 个", days[d-1].Answered)
		}
		return s
	}
	perRow := (length + 1) / 2
	card(p).Style(style.Padding(14.5, 17, 15, 17), style.Margin(17, 0, 0, 0), rise(1)).Children(func() {
		ui.Row().Style(style.Height(20), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Textf("连续 %d 天", a.all.StreakDays).Style(style.FontSize(13.5), style.TextColor(p.subtle), style.FontFeatures("tnum"))
			ui.Text(note).Style(style.FontSize(13.5), style.TextColor(p.subtle), style.FontFeatures("tnum"))
		})
		ui.Column().Style(style.Gap(3), style.Margin(9, 0, 0, 0)).Children(func() {
			for row := range 2 {
				ui.Row().Key(row).Style(style.Justify(style.SpaceBetween)).Children(func() {
					for col := range perRow {
						day := row*perRow + col + 1
						cell := ui.Box().Style(size(19), centered)
						if day > length {
							continue
						}
						cell.OnHover(func(in bool) {
							switch {
							case in:
								a.dotHover.Set(day)
							case a.dotHover.Peek() == day:
								a.dotHover.Set(0)
							}
						})
						cell.Children(func() {
							dot := ui.Box().Style(style.Radius(999))
							switch {
							case day > len(days):
								dot.Style(size(15), style.BorderWidth(1), style.BorderColor(p.line))
							case day == len(days):
								dot.Style(size(19), style.BorderWidth(2), style.BorderColor(p.accent), style.Background(level(days[day-1].Answered)))
							default:
								dot.Style(size(15), style.Background(level(days[day-1].Answered)))
							}
						})
					}
				})
			}
		})
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Margin(13, 0, 0, 1)).Children(func() {
			ui.Textf("%d月1日", month).Style(style.FontSize(10), style.TextColor(p.faint))
			ui.Textf("%d月%d日", month, length).Style(style.FontSize(10), style.TextColor(p.faint))
		})
	})
}

// queueCard is today's work as one bar, as the Articles "Today's reads"
// card: a segment per deck, as long as its day, filled green as far as
// it is done.
func (a *app) queueCard(p palette) {
	type part struct {
		name        string
		done, total int
	}
	var parts []part
	done, total := 0, 0
	for _, d := range a.lib.Decks {
		if !a.topLevel(d) {
			continue
		}
		n := a.stats[d.ID].StudiedToday
		t := n + a.dues[d.ID].Total()
		if t == 0 {
			continue
		}
		parts = append(parts, part{d.Name, n, t})
		done += n
		total += t
	}
	if total == 0 {
		return
	}
	card(p).Style(style.Padding(17.5, 17.5, 18, 17), style.Margin(17, 0, 0, 0), rise(4)).Children(func() {
		ui.Row().Style(style.Height(24.4), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.RichText(func() {
				ui.Text("今天要刷：").Style(style.TextColor(p.subtle))
				ui.Text(fmt.Sprintf(" %d 个", total)).Style(style.FontWeight(600))
			}).Style(style.FontSize(14), style.FontFeatures("tnum"))
			left := "都刷完了"
			if total > done {
				left = fmt.Sprintf("还剩 %d 个", total-done)
			}
			ui.Row().Style(style.Height(24.4), style.Padding(0, 9, 0, 9), style.Radius(999), style.Align(style.Center), style.Background(p.accent.Alpha(0.12))).Children(func() {
				ui.Text(left).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent), style.FontFeatures("tnum"))
			})
		})
		ui.Row().Style(style.Gap(3.3), style.Margin(12.8, 0, 0, 0)).Children(func() {
			for i, pt := range parts {
				f := float32(pt.done) / float32(pt.total)
				ui.Column().Key(i).Style(style.Grow(float32(pt.total)), style.Basis(0), style.MinWidth(0)).Children(func() {
					seg := ui.Box().Style(style.Height(30.3), style.Radius(8.5), style.Background(p.dot), style.Overflow(style.Clip))
					seg.Children(func() {
						ui.Box().Style(absolute, style.Left(0), style.Top(0), style.Bottom(0), style.Width(style.Percent(f*100)), style.Background(p.accent))
						n := ui.Row().Style(absolute, style.Top(0), style.Bottom(0), style.Align(style.Center))
						col := p.subtle
						switch {
						case f >= 1:
							n.Style(style.Left(8.4))
							col = p.onAccent
						case f == 0:
							n.Style(style.Left(8.4))
						default:
							n.Style(style.Left(style.Percent(f*100)), style.Translate(6, 0))
						}
						n.Children(func() {
							ui.Textf("%d", pt.total).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(col), style.FontFeatures("tnum"))
						})
					})
					col := p.faint
					if pt.done > 0 {
						col = p.ink
					}
					ui.Text(leaf(pt.name)).Style(style.FontSize(11), style.TextColor(col), style.SingleLine(true), style.Margin(6, 0, 0, 2))
				})
			}
		})
	})
}

// ratingsCard is the month's answers by rating, as one bar in a segment
// per answer in its swipe's colour, and how much of it was remembered:
// all but 忘了.
func (a *app) ratingsCard(p palette) {
	days, month, _ := a.monthDays()
	var by [4]int
	total := 0
	for _, d := range days {
		for i, n := range d.Ratings {
			by[i] += n
			total += n
		}
	}
	if total == 0 {
		return
	}
	order := []library.Rating{library.Good, library.Easy, library.Hard, library.Again}
	recalled := float64(total-by[library.Again-1]) / float64(total)
	card(p).Style(style.Padding(17.5, 17.5, 18, 17), style.Margin(17, 0, 0, 0), rise(2)).Children(func() {
		ui.Row().Style(style.Height(24.4), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.RichText(func() {
				ui.Text("记住率：").Style(style.TextColor(p.subtle))
				ui.Text(fmt.Sprintf(" %.0f%%", recalled*100)).Style(style.FontWeight(600))
			}).Style(style.FontSize(14), style.FontFeatures("tnum"))
			ui.Row().Style(style.Height(24.4), style.Padding(0, 9, 0, 9), style.Radius(999), style.Align(style.Center), style.Background(p.fill)).Children(func() {
				ui.Textf("%d月 · %d 次", month, total).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.subtle), style.FontFeatures("tnum"))
			})
		})
		ui.Row().Style(style.Gap(3.3), style.Margin(12.8, 0, 0, 0)).Children(func() {
			for _, r := range order {
				n := by[r-1]
				if n == 0 {
					continue
				}
				ui.Column().Key(int(r)).Style(style.Grow(float32(n)), style.Basis(0), style.MinWidth(34)).Children(func() {
					ui.Row().Style(style.Height(30.3), style.Radius(8.5), style.Background(p.rating(r)), style.Padding(0, 8.4, 0, 8.4), style.Align(style.Center)).Children(func() {
						ui.Textf("%d", n).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.onAccent), style.FontFeatures("tnum"), style.SingleLine(true))
					})
					ui.Text(r.Label()).Style(style.FontSize(11), style.TextColor(p.subtle), style.SingleLine(true), style.Margin(6, 0, 0, 2))
				})
			}
		})
	})
}

// forecastCard is how many cards come back on each of the next 7 days, as
// columns with their counts over them; today's, with what is overdue, in
// green.
func (a *app) forecastCard(p palette) {
	now := time.Now()
	counts := a.forecast
	if len(counts) == 0 {
		return
	}
	total, peak := 0, 0
	for _, n := range counts {
		total += n
		peak = max(peak, n)
	}
	const barMax = float32(46)
	card(p).Style(style.Padding(17.5, 17, 18, 18), style.Margin(17, 0, 0, 0), rise(3)).Children(func() {
		ui.Row().Style(style.Height(20), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("接下来 7 天要复习").Style(style.FontSize(14), style.TextColor(p.subtle))
			ui.Textf("共 %d 张", total).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"))
		})
		ui.Row().Style(style.Height(barMax+18), style.Align(style.End), style.Margin(12, 0, 0, 0)).Children(func() {
			for i, n := range counts {
				ui.Column().Key(i).Style(style.Grow(1), style.Basis(0), style.Align(style.Center), style.Justify(style.End), style.Gap(4)).Children(func() {
					ui.Textf("%d", n).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.subtle), style.FontFeatures("tnum"))
					h := float32(3)
					if peak > 0 {
						h = max(3, float32(n)/float32(peak)*barMax)
					}
					col := p.column
					if i == 0 {
						col = p.accent
					}
					ui.Box().Style(style.Width(22), style.Height(h), style.Radius(4), style.Background(col))
				})
			}
		})
		ui.Row().Style(style.Margin(8, 0, 0, 0)).Children(func() {
			for i := range counts {
				label := []string{"今天", "明天"}[min(i, 1)]
				if i >= 2 {
					label = "周" + []string{"日", "一", "二", "三", "四", "五", "六"}[now.AddDate(0, 0, i).Weekday()]
				}
				ui.Text(label).Key(i).Style(style.FontSize(10.5), style.TextColor(p.faint), style.Grow(1), style.Basis(0), style.TextAlign(style.Center))
			}
		})
	})
}
