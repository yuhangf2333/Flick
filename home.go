package main

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"flick/internal/library"
)

// Home
//------------------------------------------------------------------

// pagePad is the page's side margin, as the Articles screens keep it.
const pagePad = 22

func (a *app) homeView() {
	// The day's count rolls to its new value, and its tag glides along
	// the ticks, as cards are done.
	g := goal{
		done: ui.AnimateTo(func() float32 {
			a.ver.Get()
			return float32(a.all.StudiedToday)
		}, counting),
		at: ui.AnimateTo(func() float32 {
			a.ver.Get()
			return a.goalTicks().at
		}, ui.Snappy),
	}
	ui.DynamicOn(func() bool {
		a.ver.Get()
		return !a.busy && len(a.lib.Decks) == 0
	}, func(empty bool) {
		if empty {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, pagePad, 36, pagePad)).Children(func() {
				a.live(func(p palette) {
					a.header(p, "刷词", today())
					a.notices(p)
				})
				a.live(a.welcome)
			})
			return
		}
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Padding(0, pagePad, 32, pagePad)).Children(func() {
				a.live(func(p palette) {
					a.header(p, "刷词", today())
					a.notices(p)
					if a.busy {
						return
					}
					a.goalCard(g, p)
					a.featuredCard(p)
					a.deckFeed(p)
				})
			})
		})
	})
}

// goal is the goal card's figures as they move.
type goal struct {
	done, at *ui.Animated
}

// today is the day, as the header writes it under a title.
func today() string {
	now := time.Now()
	weekday := []string{"日", "一", "二", "三", "四", "五", "六"}[now.Weekday()]
	return fmt.Sprintf("%d月%d日 · 周%s", now.Month(), now.Day(), weekday)
}

// header is a tab's large title over a gray line, and a round button that
// adds an Anki deck.
func (a *app) header(p palette, title, sub string) {
	a.titled(p, title, sub, true)
}

// plainHeader is a tab's title alone, for the tabs that need no buttons.
func (a *app) plainHeader(p palette, title, sub string) {
	a.titled(p, title, sub, false)
}

func (a *app) titled(p palette, title, sub string, tools bool) {
	ui.Row().Style(style.Align(style.Start), style.Padding(18, 0, 0, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(title).Style(style.FontSize(34), style.FontWeight(700), style.LetterSpacing(-0.8), style.LineHeight(1.18), style.SingleLine(true))
			ui.Text(sub).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(p.sub), style.FontFeatures("tnum"), style.SingleLine(true), style.Margin(2, 0, 0, 0))
		})
		if !tools {
			return
		}
		circle(iconPlus, "添加 Anki 牌组", 42, p.fill, p).Style(style.Margin(8, 0, 0, 0)).OnClick(a.on(func() {
			if !a.busy {
				a.pickPackage()
			}
		}))
	})
}

// half is one of the two buttons the header's pill holds.
func half(s *ui.SVG, label string, p palette) ui.Element {
	b := ui.ButtonBase().Style(size(41, 40), style.Radius(20), centered, style.TextColor(p.ink), respond(style.Transparent, p.hover, 0.9)).Label(label).Tooltip(label)
	b.Children(func() { ui.Icon(s).Style(size(18)) })
	return b
}

// notices are what an import is doing, and that a browser forgets.
func (a *app) notices(p palette) {
	if a.status != "" {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(14, 0, 0, 0)).Children(func() {
			if a.busy {
				ui.Spinner()
			}
			ui.Text(a.status).Style(style.FontSize(13), style.TextColor(p.sub), style.Grow(1), style.Basis(0))
		})
	}
	if !a.lib.Persistent() {
		ui.Text("浏览器里的词库只在内存中，刷新页面就会清空。").Style(style.FontSize(12), style.TextColor(p.hard), style.Margin(10, 0, 0, 0))
	}
}

// topLevel reports whether no deck in the library holds d: its figures
// count on their own, not with a parent's. A subdeck exported from Anki
// alone, without its parent, is top level here.
func (a *app) topLevel(d library.Deck) bool {
	for _, o := range a.lib.Decks {
		if strings.HasPrefix(d.Name, o.Name+"::") {
			return false
		}
	}
	return true
}

// featured is the deck "开始刷" studies: the top-level deck with the most
// left today.
func (a *app) featured() (library.Deck, library.QueueCounts, bool) {
	var best library.Deck
	var bestQ library.QueueCounts
	found := false
	for _, d := range a.lib.Decks {
		if !a.topLevel(d) {
			continue
		}
		if q := a.dues[d.ID]; !found || q.Total() > bestQ.Total() {
			best, bestQ, found = d, q, true
		}
	}
	return best, bestQ, found
}

// due is what is left today in all the decks; subdecks count with their
// parents.
func (a *app) due() library.QueueCounts {
	var due library.QueueCounts
	for _, d := range a.lib.Decks {
		if !a.topLevel(d) {
			continue
		}
		q := a.dues[d.ID]
		due.New += q.New
		due.Learning += q.Learning
		due.Review += q.Review
	}
	return due
}

// goalCard is today as the Articles "min read today" card: a tick for
// every card of the day's work, the ones done filled in green, a tag over
// how far it has come, and the count under every fifth tick.
// ticks is how the goal card draws the day: total cards, ticks of step
// cards each, filled of them done, and at, where the tag sits along them.
type ticks struct {
	done, total, ticks, filled int
	step, at                   float32
}

func (a *app) goalTicks() ticks {
	done := a.all.StudiedToday
	total := done + a.due().Total()
	// One tick per card; a day of more than 40 gets 31 ticks, each a
	// thirtieth of it, as the Articles card ticks every 2 of 60 minutes.
	step := float32(1)
	n := max(total, 10) + 1
	if total > 40 {
		step = float32(total) / 30
		n = 31
	}
	filled := 0
	for k := range n {
		if float32(k)*step < float32(done) {
			filled++
		}
	}
	// The tag sits over the place `done` reaches along the ticks, each
	// tick centered in an equal share of the width.
	at := (float32(done)/step + 0.5) / float32(n)
	return ticks{done: done, total: total, ticks: n, filled: filled, step: step, at: at}
}

func (a *app) goalCard(g goal, p palette) {
	tk := a.goalTicks()
	done, total, ticks, filled, step := tk.done, tk.total, tk.ticks, tk.filled, tk.step
	card(p).Style(style.Padding(17, 18, 20, 17), style.Margin(14, 0, 0, 0), rise(0)).Children(func() {
		ui.Row().Style(style.Height(20), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("今天刷了 %d 个", int(math.Round(float64(g.done.Get()))))
			}).Style(style.FontSize(14.5), style.TextColor(p.subtle), style.FontFeatures("tnum"))
			ui.Textf("今天共 %d 个", total).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"))
		})
		ui.Box().Style(style.Height(18), style.Margin(10, 0, 0, 0)).Children(func() {
			label := fmt.Sprint(done)
			w := float32(14 + 7*len(label))
			ui.Row().Style(absolute, style.Top(0), style.Left(func() style.Length { return style.Percent(g.at.Get() * 100) }),
				style.Radius(6), centered, style.Background(p.accent), style.Translate(-w/2, 0), size(w, 18)).
				Children(func() {
					ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.onAccent), style.FontFeatures("tnum"))
				})
		})
		ui.Row().Style(style.Height(32), style.Align(style.End), style.Margin(6, 0, 0, 0)).Children(func() {
			for k := range ticks {
				h := float32(21.5)
				if k%5 == 0 {
					h = 32
				}
				col := p.track
				if k < filled {
					t := float32(1)
					if filled > 1 {
						t = float32(k) / float32(filled-1)
					}
					col = p.ramp(t)
				}
				ui.Row().Key(k).Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
					ui.Box().Style(size(6.6, h), style.Radius(3.3), style.Background(col))
				})
			}
		})
		// The counts under every fifth tick, and under the last.
		ui.Box().Style(style.Height(12), style.Margin(8, 0, 0, 0)).Children(func() {
			for k := 0; k < ticks; k += 5 {
				if ticks-1-k < 3 && k != 0 {
					continue // the last tick's count takes its place
				}
				tickLabel(k, ticks, step, p.faint, p)
			}
			tickLabel(ticks-1, ticks, step, p.faint, p)
		})
	})
}

// tickLabel is the count under tick k: the first starts at its tick, the
// last ends at it, the rest are centered under theirs.
func tickLabel(k, ticks int, step float32, col style.Color, p palette) {
	const w = 32
	t := ui.Text(fmt.Sprint(int(math.Round(float64(float32(k)*step))))).Key(k).Style(style.FontSize(10), style.LineHeight(1.2), style.FontFeatures("tnum"), style.Width(w), absolute, style.Top(0))
	switch {
	case k == 0:
		t.Style(style.TextColor(p.ink), style.Left(0), style.TextAlign(style.Start))
	case k == ticks-1:
		t.Style(style.TextColor(col), style.Right(0), style.TextAlign(style.End))
	default:
		t.Style(style.TextColor(col), style.Left(style.Percent((float32(k)+0.5)/float32(ticks)*100)), style.Translate(-w/2, 0), style.TextAlign(style.Center))
	}
}

// featuredCard is the deck to study now, as the Articles card of the
// article that keeps the streak: its cover and name, what is left in a
// large line, and the black button that starts it.
func (a *app) featuredCard(p palette) {
	deck, q, ok := a.featured()
	if !ok {
		return
	}
	due := a.due()
	card(p).Style(style.Padding(14, 17, 17, 17), style.Margin(17, 0, 0, 0), rise(1)).Children(func() {
		ui.Row().Style(style.Height(24), style.Align(style.Center)).Children(func() {
			a.thumb(deck.ID, leaf(deck.Name), 24, 6, p)
			ui.Text(leaf(deck.Name)).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Shrink(1), style.Margin(0, 0, 0, 7))
			note := "今天刷一点，开始连续"
			if a.all.StreakDays > 0 {
				note = fmt.Sprintf("连续 %d 天", a.all.StreakDays)
			}
			ui.Text(note).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.faint), style.SingleLine(true), style.Margin(0, 0, 0, 9))
		})
		if due.Total() == 0 {
			ui.Text("今天的都刷完了，明天见").Style(style.FontSize(19), style.FontWeight(600), style.LetterSpacing(-0.3), style.LineHeight(1.3), style.Margin(10, 0, 0, 0))
			if n := len(a.starredIDs()); n > 0 {
				primary(iconStar, fmt.Sprintf("复习收藏的 %d 个词", n), p).Style(style.AlignSelf(style.Start), style.Margin(11, 0, 0, 0)).OnClick(a.on(a.startCram))
			}
			return
		}
		minutes := int(math.Ceil(float64(due.Total()) * 12 / 60))
		ui.Textf("今天还剩 %d 个词，大约 %d 分钟", due.Total(), minutes).
			Style(style.FontSize(19), style.FontWeight(600), style.LetterSpacing(-0.3), style.LineHeight(1.3), style.Margin(10, 0, 0, 0))
		ui.Row().Style(style.Align(style.Center), style.Margin(11, 0, 0, 0)).Children(func() {
			primary(iconArrow, "开始刷", p).OnClick(a.on(func() {
				if q.Total() > 0 {
					a.openDeck(deck)
				}
			}))
			ui.Textf("新词 %d · 复习 %d", due.New, due.Learning+due.Review).
				Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.faint), style.FontFeatures("tnum"), style.Margin(0, 0, 0, 12))
		})
	})
}

// deckFeed lists the decks as the Articles feed lists articles.
func (a *app) deckFeed(p palette) {
	ui.Row().Style(style.Height(24), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Margin(26, 0, 4, 0)).Children(func() {
		ui.Text("牌组").Style(style.FontSize(17.5), style.FontWeight(600), style.LetterSpacing(-0.2))
		ui.Textf("%d 个", len(a.lib.Decks)).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.sub))
	})
	for i, d := range a.lib.Decks {
		ui.Column().Key(fmt.Sprint("deck", d.ID)).Style(rise(2 + i)).Children(func() {
			if i > 0 {
				ui.Box().Style(style.Height(1), style.Background(p.line))
			}
			a.deckItem(d, p)
		})
	}
}

// leaf is the last part of a deck's name; parent what comes before it.
func leaf(name string) string {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return name[i+2:]
	}
	return name
}

func parent(name string) string {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return strings.ReplaceAll(name[:i], "::", " › ")
	}
	return ""
}

// deckItem is a deck in the feed: its cover, how much is learned and its
// size over its name in large type, and what is left in a gray pill. A
// tap studies it; a swipe left, or its menu, deletes it.
func (a *app) deckItem(d library.Deck, p palette) {
	s := a.swipes[d.ID]
	if s == nil {
		s = &mobile.SwipeState{}
		a.swipes[d.ID] = s
	}
	q := a.dues[d.ID]
	total := a.totals[d.ID]
	pct := 0
	if total > 0 {
		pct = int(math.Round(float64(a.stats[d.ID].Learned) * 100 / float64(total)))
	}
	name := leaf(d.Name)
	menu := func(m *ui.Menu) {
		m.Item("开始刷").OnClick(a.on(func() { a.openDeck(d) }))
		m.Separator()
		m.Item("删除牌组…").OnClick(a.on(func() { a.confirmDelete(d) }))
	}
	mobile.SwipeRow(s, mobile.SwipeOptions{
		Trailing: []mobile.SwipeAction{{Label: "删除", Destructive: true, OnTap: a.on(func() { a.confirmDelete(d) })}},
	}, func() {
		// Its shading reaches past the page's edge, so that what it holds
		// lines up with the cards.
		item := ui.ButtonBase().Style(style.Padding(16, 12, 15, 12), style.Margin(0, -12), style.Radius(16), style.Align(style.Stretch),
			respond(style.Transparent, p.hover, 1)).
			FocusRing(false).Label(d.Name).PopoverMenu(menu)
		item.Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Height(24), style.Align(style.Center)).Children(func() {
					a.thumb(d.ID, name, 24, 6, p)
					ui.Textf("已学 %d%%", pct).Style(style.FontSize(12.5), style.FontWeight(600), style.FontFeatures("tnum"), style.Margin(0, 0, 0, 7))
					meta := fmt.Sprintf("%d 词", total)
					if up := parent(d.Name); up != "" {
						meta = up + " · " + meta
					}
					ui.Text(meta).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.faint), style.FontFeatures("tnum"), style.SingleLine(true), style.Shrink(1), style.Margin(0, 0, 0, 9))
				})
				ui.Text(name).Style(style.FontSize(18.6), style.FontWeight(600), style.LetterSpacing(-0.2), style.LineHeight(1.29), style.Margin(10, 24, 0, 0))
				ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Margin(10, 0, 0, 0)).Children(func() {
					look := ui.Row().Style(style.Height(33), style.Padding(0, 15, 0, 11), style.Gap(5), style.Radius(999), style.Align(style.Center), style.Background(p.fill))
					look.Children(func() {
						if n := q.Total(); n > 0 {
							ui.Row().Style(style.TextColor(p.ink)).Children(func() { ui.Icon(iconArrow).Style(size(15)) })
							ui.Text("刷").Style(style.FontSize(13), style.FontWeight(600))
							ui.Textf("%d 个", n).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.faint), style.FontFeatures("tnum"), style.Margin(0, 0, 0, 2))
						} else {
							ui.Row().Style(style.TextColor(p.accent)).Children(func() { ui.Icon(iconCheck).Style(size(15)) })
							ui.Text("今天刷完了").Style(style.FontSize(13), style.FontWeight(600))
						}
					})
					circle(iconDots, "更多", 31, style.Transparent, p).PopoverMenuButton(menu)
				})
			})
		})
		item.OnClick(a.on(func() { a.openDeck(d) }))
	})
}

// thumb is a deck's cover, which fades in over a gray square with the
// deck's first letter once it has loaded.
func (a *app) thumb(id int64, name string, side, radius float32, p palette) {
	var bm *ui.Bitmap
	if cover := a.covers[id]; cover != "" {
		bm = a.bitmap(cover)
	}
	ui.Box().Style(size(side), style.Radius(radius), centered, style.Background(p.fill), style.Overflow(style.Clip)).Children(func() {
		if bm == nil {
			ui.Text(string([]rune(name)[:1])).Style(style.FontSize(side*0.42), style.FontWeight(600), style.TextColor(p.sub))
			return
		}
		ui.Image(bm).Fit(ui.Cover).Style(absolute, style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	})
}

// tile is a rounded gray square holding a kubai icon, over an empty
// screen's title.
func tile(name string, p palette) {
	ui.Box().Style(size(72), style.Radius(22), style.Align(style.Center), style.Justify(style.Center), style.Background(p.card), style.Margin(0, 0, 8, 0)).Children(func() {
		tinted(name, hueGreen, 38)
	})
}

// empty is a tab with nothing to show yet: a tile, a title and a line.
func empty(p palette, icon, title, text string) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(60, 0, 48, 0)).Children(func() {
		tile(icon, p)
		ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.LetterSpacing(-0.3))
		ui.Text(text).Style(style.FontSize(13.5), style.TextColor(p.sub), style.TextAlign(style.Center), style.LineHeight(1.45), style.MaxWidth(300))
	})
}

// welcome is the home page of an empty library.
func (a *app) welcome(p palette) {
	ui.Column().Key("welcome").Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(0, 0, 48, 0)).Children(func() {
		tile("book-stack", p)
		ui.Text("从一个 Anki 牌组开始").Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3))
		hint := "在 Anki 里导出 .apkg，拖进窗口，或点下面选择。"
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			hint = "在 Anki 里导出 .apkg，再点下面选择，或在别的应用里用“Flick”打开它。"
		}
		ui.Text(hint).Style(style.FontSize(13.5), style.TextColor(p.sub), style.TextAlign(style.Center), style.LineHeight(1.45), style.MaxWidth(300))
		primary(iconPlus, "选择文件", p).Style(style.Margin(10, 0, 0, 0)).OnClick(a.on(a.pickPackage))
	})
}
