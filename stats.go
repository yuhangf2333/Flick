package main

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
)

// 统计
//------------------------------------------------------------------

// statsView is the 统计 tab.
func (a *app) statsView(c *ui.Context, p palette) {
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(0, pagePad, 32, pagePad).Children(func() {
			a.plainHeader(c, p, "统计", today())
			a.notices(c, p)
			if a.busy {
				return
			}
			if len(a.lib.Decks) == 0 {
				empty(c, p, "calendar", "还没有统计", "导入一个牌组，刷过几张之后这里会有图。")
				return
			}
			a.statsPage(c, p)
		})
	})
}

// The 统计 tab holds the Articles cards: time spent as columns over a day,
// a week or the month, the month as a calendar of dots, today's work as
// one bar in a segment per deck, the answers by rating, and the reviews
// the next days hold.
func (a *app) statsPage(c *ui.Context, p palette) {
	a.timeCard(c, p)
	a.streakCard(c, p)
	a.ratingsCard(c, p)
	a.forecastCard(c, p)
	a.queueCard(c, p)
	learned, mature, total := a.all.Learned, a.all.Mature, 0
	for _, d := range a.lib.Decks {
		if a.topLevel(d) {
			total += a.totals[d.ID]
		}
	}
	ui.Textf(c, "已学 %d · 已掌握 %d · 共 %d 词", learned, mature, total).
		FontSize(12.5).FontWeight(500).TextColor(p.faint).FontFeatures("tnum").AlignSelf(ui.Center).Margin(20, 0, 0, 0)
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
	align ui.Align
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
				t := tick{i: i, text: fmt.Sprintf("%d:00", h.Start.In(time.Local).Hour()), align: ui.Center}
				if i == 0 {
					t.align = ui.Start
				} else if i == len(a.hours)-1 {
					t.align = ui.End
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
			s.ticks = append(s.ticks, tick{i: i, text: []string{"日", "一", "二", "三", "四", "五", "六"}[wd], align: ui.Center})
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
		{0, fmt.Sprintf("%d月1日", month), ui.Start},
		{7, "8", ui.Center}, {14, "15", ui.Center}, {21, "22", ui.Center},
		{length - 1, strconv.Itoa(length), ui.End},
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

// timeCard is the Articles "Reading time" card: the range's total in the
// pixel face, its average, and a column per period; the tallest, or the
// one under the pointer, in green with its time over it.
func (a *app) timeCard(c *ui.Context, p palette) {
	now := time.Now()
	s := a.timeSeries(now)
	var total, peak, done float64
	for i, col := range s.cols {
		total += col.minutes
		peak = max(peak, col.minutes)
		if i < s.full {
			done += col.minutes
		}
	}
	avg := 0
	if s.full > 0 {
		avg = int(math.Round(done / float64(s.full)))
	}
	const chartH, barMax = float32(66), float32(43)
	height := func(m float64) float32 {
		return max(3, float32(m/peak)*barMax)
	}
	// The column the tag stands over: the one under the pointer, else the
	// tallest of those that are over.
	active := a.barHover - 1
	if active < 0 || active >= len(s.cols) || s.cols[active].minutes == 0 {
		active = -1
		best := 0.0
		for i, col := range s.cols {
			if !col.live && col.minutes > best {
				active, best = i, col.minutes
			}
		}
		if active < 0 && len(s.cols) > 0 && s.cols[len(s.cols)-1].minutes > 0 {
			active = len(s.cols) - 1
		}
	}

	card(c.Key("time-card"), p).Padding(17.5, 17, 20, 18).Margin(14, 0, 0, 0).Transition(rise(0)).Children(func() {
		ui.Row(c).Height(30).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "刷词时长").FontSize(14).FontWeight(500).TextColor(p.subtle)
			a.rangeControl(c, p)
		})
		// The total rolls to the range's when the range changes.
		big := ui.Row(c.Key("total")).Margin(8, 0, 0, 0)
		shown := counted(big, "t", total)
		big.Children(func() {
			ui.Text(c, minutesText(shown)).Font(pixel).FontSize(38).LetterSpacing(-0.4).LineHeight(1.15)
		})
		ui.Text(c, s.sub(avg)).FontSize(12.5).FontWeight(500).TextColor(p.faint).Margin(2, 0, 0, 0)

		hovered := 0
		// The columns grow up out of the baseline, one after another, as a
		// range comes in.
		ui.Box(c.Key("chart")).Height(chartH).Margin(10, 0, 0, 0).Clip().Children(func() {
			if avg > 0 && peak > 0 {
				ui.Box(c).Absolute().Left(0).Right(0).Bottom(height(float64(avg))).Height(1.3).
					Border(0.65, p.column).BorderStyle(ui.BorderDashed)
			}
			ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).AlignItems(ui.End).Children(func() {
				for i, col := range s.cols {
					cell := ui.Column(c.Key(fmt.Sprint(a.timeRange, "-", i))).Grow(1).Basis(0).Height(chartH).Justify(ui.End).AlignItems(ui.Center)
					if cell.Hovered() && col.minutes > 0 {
						hovered = i + 1
					}
					cell.Children(func() {
						if col.minutes == 0 {
							ui.Box(c).Size(3.8, 3.8).Radius(1.9).Background(p.muted)
							return
						}
						bg := p.column
						switch {
						case i == active:
							bg = p.accent
						case col.live:
							bg = p.columnLive
						}
						bar := ui.Box(c).Width(s.barW).Height(height(col.minutes)).Radius(1.6).
							Transition(ui.ElementTransition{
								Enter:     &ui.Motion{YPercent: 100},
								Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.1}, Delay: time.Duration(i) * 14 * time.Millisecond},
								Colors:    true, Height: true, Position: true,
							})
						bar.Background(bar.AnimateColor("c", bg, fade))
					})
				}
			})
			if active >= 0 {
				col := s.cols[active]
				label := minutesText(col.minutes)
				w := float32(16 + 6.4*float32(len(label)))
				ui.Row(c).Absolute().Top(chartH-height(col.minutes)-22.5).
					LeftPercent((float32(active)+0.5)/float32(len(s.cols))*100).Translate(-w/2, 0).
					Size(w, 20).Radius(6).Center().Background(p.raised).Border(1, p.line).Children(func() {
					ui.Text(c, label).FontSize(10.5).FontWeight(600).FontFeatures("tnum")
				})
			}
			// The average's name, over the columns, on a patch of the card.
			if avg > 0 && peak > 0 {
				ui.Row(c).Absolute().Right(0).Bottom(height(float64(avg)) + 3).Height(15).PaddingX(4).Radius(4).
					Background(p.card).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "平均 %dm", avg).FontSize(9.5).FontWeight(600).TextColor(p.subtle).FontFeatures("tnum")
				})
			}
			if peak == 0 {
				ui.Text(c, "这段时间还没有刷过").FontSize(12.5).TextColor(p.faint).Absolute().Top(18).Left(0).Right(0).TextAlign(ui.Center)
			}
		})
		ui.Box(c).Height(12).Margin(8, 0, 0, 0).Children(func() {
			for _, t := range s.ticks {
				const w = 60
				l := ui.Text(c.Key(fmt.Sprint(a.timeRange, "-", t.i)), t.text).FontSize(9.5).LineHeight(1.2).TextColor(p.faint).FontFeatures("tnum").
					Width(w).Absolute().Top(0).TextAlign(t.align)
				switch t.align {
				case ui.Start:
					l.Left(0)
				case ui.End:
					l.Right(0)
				default:
					l.LeftPercent((float32(t.i)+0.5)/float32(len(s.cols))*100).Translate(-w/2, 0)
				}
			}
		})
		if hovered != a.barHover {
			a.barHover = hovered
			c.Invalidate()
		}
	})
}

// rangeControl switches the time chart between 日, 周 and 月, as the
// Articles card's Day / Week / Month.
func (a *app) rangeControl(c *ui.Context, p palette) {
	names := []string{"日", "周", "月"}
	seg := ui.SegmentedBase(c.Key("range"), &a.timeRange, len(names))
	seg.Track.Height(30).Padding(3.5).Radius(999).Background(p.fill.MixOklab(p.ink, 0.035)).Label("时间范围")
	seg.Track.Children(func() {
		for i, name := range names {
			s := seg.Segment(i).Height(23).Padding(0, 13).Radius(999).Center().Label(name)
			col := p.sub
			if i == a.timeRange {
				s.Background(p.raised).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
				col = p.ink
			}
			s.Children(func() {
				ui.Text(c, name).FontSize(12).FontWeight(600).TextColor(col)
			})
		}
	})
	if seg.Track.Changed() {
		a.barHover = 0
	}
}

// streakCard is the month as two rows of dots, as the Articles "day
// streak" card: a day is greener the more of the daily goal it did,
// today is ringed, and the days to come are empty circles. Pointed at, a
// dot tells its day's count.
func (a *app) streakCard(c *ui.Context, p palette) {
	days, month, length := a.monthDays()
	goal := 20
	if n, err := strconv.Atoi(a.lib.Setting("new_per_day")); err == nil && n > 0 {
		goal = n
	}
	level := func(n int) ui.Color {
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
	note := fmt.Sprintf("%d月", month)
	if d := a.dotHover; d > 0 {
		note = fmt.Sprintf("%d月%d日", month, d)
		if d <= len(days) {
			note += fmt.Sprintf(" · %d 个", days[d-1].Answered)
		}
	}
	perRow := (length + 1) / 2
	hovered := 0
	card(c.Key("streak-card"), p).Padding(14.5, 17, 15, 17).Margin(17, 0, 0, 0).Transition(rise(1)).Children(func() {
		ui.Row(c).Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Textf(c, "连续 %d 天", a.all.StreakDays).FontSize(13.5).TextColor(p.subtle).FontFeatures("tnum")
			ui.Text(c, note).FontSize(13.5).TextColor(p.subtle).FontFeatures("tnum")
		})
		ui.Column(c).Gap(3).Margin(9, 0, 0, 0).Children(func() {
			for row := range 2 {
				ui.Row(c.Key(row)).Justify(ui.SpaceBetween).Children(func() {
					for col := range perRow {
						day := row*perRow + col + 1
						cell := ui.Box(c.Key(day)).Size(19, 19).Center()
						if day > length {
							continue
						}
						if cell.Hovered() {
							hovered = day
						}
						cell.Children(func() {
							dot := ui.Box(c).Radius(999)
							switch {
							case day > len(days):
								dot.Size(15, 15).Border(1, p.line)
							case day == len(days):
								dot.Size(19, 19).Border(2, p.accent).Background(level(days[day-1].Answered))
							default:
								dot.Size(15, 15).Background(level(days[day-1].Answered))
							}
						})
					}
				})
			}
		})
		ui.Row(c).Justify(ui.SpaceBetween).Margin(13, 0, 0, 1).Children(func() {
			ui.Textf(c, "%d月1日", month).FontSize(10).TextColor(p.faint)
			ui.Textf(c, "%d月%d日", month, length).FontSize(10).TextColor(p.faint)
		})
	})
	if hovered != a.dotHover {
		a.dotHover = hovered
		c.Invalidate()
	}
}

// queueCard is today's work as one bar, as the Articles "Today's reads"
// card: a segment per deck, as long as its day, filled green as far as
// it is done.
func (a *app) queueCard(c *ui.Context, p palette) {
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
	card(c.Key("queue-card"), p).Padding(17.5, 17.5, 18, 17).Margin(17, 0, 0, 0).Transition(rise(4)).Children(func() {
		ui.Row(c).Height(24.4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.RichText(c,
				ui.Span{Text: "今天要刷：", Color: p.subtle},
				ui.Span{Text: fmt.Sprintf(" %d 个", total), Weight: 600},
			).FontSize(14).FontFeatures("tnum")
			left := "都刷完了"
			if total > done {
				left = fmt.Sprintf("还剩 %d 个", total-done)
			}
			ui.Row(c).Height(24.4).PaddingX(9).Radius(999).AlignItems(ui.Center).Background(p.accent.Alpha(0.12)).Children(func() {
				ui.Text(c, left).FontSize(12).FontWeight(600).TextColor(p.accent).FontFeatures("tnum")
			})
		})
		ui.Row(c).Gap(3.3).Margin(12.8, 0, 0, 0).Children(func() {
			for i, pt := range parts {
				f := float32(pt.done) / float32(pt.total)
				ui.Column(c.Key(i)).Grow(float32(pt.total)).Basis(0).MinWidth(0).Children(func() {
					seg := ui.Box(c).Height(30.3).Radius(8.5).Background(p.dot).Clip()
					fill := seg.AnimateTo("f", f, ui.Snappy)
					seg.Children(func() {
						ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).WidthPercent(fill * 100).Background(p.accent)
						n := ui.Row(c).Absolute().Top(0).Bottom(0).AlignItems(ui.Center)
						col := p.subtle
						switch {
						case f >= 1:
							n.Left(8.4)
							col = p.onAccent
						case f == 0:
							n.Left(8.4)
						default:
							n.LeftPercent(f*100).Translate(6, 0)
						}
						n.Children(func() {
							ui.Textf(c, "%d", pt.total).FontSize(10.5).FontWeight(600).TextColor(col).FontFeatures("tnum")
						})
					})
					col := p.faint
					if pt.done > 0 {
						col = p.ink
					}
					ui.Text(c, leaf(pt.name)).FontSize(11).TextColor(col).SingleLine().Margin(6, 0, 0, 2)
				})
			}
		})
	})
}

// ratingsCard is the month's answers by rating, as one bar in a segment
// per answer in its swipe's colour, and how much of it was remembered:
// all but 忘了.
func (a *app) ratingsCard(c *ui.Context, p palette) {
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
	card(c.Key("ratings-card"), p).Padding(17.5, 17.5, 18, 17).Margin(17, 0, 0, 0).Transition(rise(2)).Children(func() {
		ui.Row(c).Height(24.4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.RichText(c,
				ui.Span{Text: "记住率：", Color: p.subtle},
				ui.Span{Text: fmt.Sprintf(" %.0f%%", recalled*100), Weight: 600},
			).FontSize(14).FontFeatures("tnum")
			ui.Row(c).Height(24.4).PaddingX(9).Radius(999).AlignItems(ui.Center).Background(p.fill).Children(func() {
				ui.Textf(c, "%d月 · %d 次", month, total).FontSize(12).FontWeight(600).TextColor(p.subtle).FontFeatures("tnum")
			})
		})
		ui.Row(c).Gap(3.3).Margin(12.8, 0, 0, 0).Children(func() {
			for _, r := range order {
				n := by[r-1]
				if n == 0 {
					continue
				}
				ui.Column(c.Key(int(r))).Grow(float32(n)).Basis(0).MinWidth(34).Children(func() {
					ui.Row(c).Height(30.3).Radius(8.5).Background(p.rating(r)).PaddingX(8.4).AlignItems(ui.Center).Children(func() {
						ui.Textf(c, "%d", n).FontSize(10.5).FontWeight(600).TextColor(p.onAccent).FontFeatures("tnum").SingleLine()
					})
					ui.Text(c, r.Label()).FontSize(11).TextColor(p.subtle).SingleLine().Margin(6, 0, 0, 2)
				})
			}
		})
	})
}

// forecastCard is how many cards come back on each of the next 7 days, as
// columns with their counts over them; today's, with what is overdue, in
// green.
func (a *app) forecastCard(c *ui.Context, p palette) {
	now := time.Now()
	counts := a.lib.Forecast(nil, now, 7)
	if len(counts) == 0 {
		return
	}
	total, peak := 0, 0
	for _, n := range counts {
		total += n
		peak = max(peak, n)
	}
	const barMax = float32(46)
	card(c.Key("forecast-card"), p).Padding(17.5, 17, 18, 18).Margin(17, 0, 0, 0).Transition(rise(3)).Children(func() {
		ui.Row(c).Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "接下来 7 天要复习").FontSize(14).TextColor(p.subtle)
			ui.Textf(c, "共 %d 张", total).FontSize(13).FontWeight(600).FontFeatures("tnum")
		})
		ui.Row(c).Height(barMax+18).AlignItems(ui.End).Margin(12, 0, 0, 0).Children(func() {
			for i, n := range counts {
				ui.Column(c.Key(i)).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.End).Gap(4).Children(func() {
					ui.Textf(c, "%d", n).FontSize(10.5).FontWeight(600).TextColor(p.subtle).FontFeatures("tnum")
					h := float32(3)
					if peak > 0 {
						h = max(3, float32(n)/float32(peak)*barMax)
					}
					col := p.column
					if i == 0 {
						col = p.accent
					}
					ui.Box(c).Width(22).Height(h).Radius(4).Background(col)
				})
			}
		})
		ui.Row(c).Margin(8, 0, 0, 0).Children(func() {
			for i := range counts {
				label := []string{"今天", "明天"}[min(i, 1)]
				if i >= 2 {
					label = "周" + []string{"日", "一", "二", "三", "四", "五", "六"}[now.AddDate(0, 0, i).Weekday()]
				}
				ui.Text(c.Key(i), label).FontSize(10.5).TextColor(p.faint).Grow(1).Basis(0).TextAlign(ui.Center)
			}
		})
	})
}
