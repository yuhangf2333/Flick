package main

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"douyin_word/internal/library"
)

// Home
//------------------------------------------------------------------

// pagePad is the page's side margin, as the Articles screens keep it.
const pagePad = 22

func (a *app) homeView(c *ui.Context, p palette) {
	if !a.busy && len(a.lib.Decks) == 0 {
		ui.Column(c).Fill().Padding(0, pagePad, 36, pagePad).Children(func() {
			a.header(c, p, "刷词", today())
			a.notices(c, p)
			a.welcome(c, p)
		})
		return
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(0, pagePad, 32, pagePad).Children(func() {
			a.header(c, p, "刷词", today())
			a.notices(c, p)
			if a.busy {
				return
			}
			a.goalCard(c, p)
			a.featuredCard(c, p)
			a.deckFeed(c, p)
		})
	})
}

// today is the day, as the header writes it under a title.
func today() string {
	now := time.Now()
	weekday := []string{"日", "一", "二", "三", "四", "五", "六"}[now.Weekday()]
	return fmt.Sprintf("%d月%d日 · 周%s", now.Month(), now.Day(), weekday)
}

// header is a tab's large title over a gray line, and a round button that
// adds an Anki deck.
func (a *app) header(c *ui.Context, p palette, title, sub string) {
	a.titled(c, p, title, sub, true)
}

// plainHeader is a tab's title alone, for the tabs that need no buttons.
func (a *app) plainHeader(c *ui.Context, p palette, title, sub string) {
	a.titled(c, p, title, sub, false)
}

func (a *app) titled(c *ui.Context, p palette, title, sub string, tools bool) {
	ui.Row(c).AlignItems(ui.Start).Padding(18, 0, 0, 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, title).FontSize(34).FontWeight(700).LetterSpacing(-0.8).LineHeight(1.18).SingleLine()
			ui.Text(c, sub).FontSize(14).FontWeight(500).TextColor(p.sub).FontFeatures("tnum").SingleLine().Margin(2, 0, 0, 0)
		})
		if !tools {
			return
		}
		add := circle(c.Key("import-top"), iconPlus, "添加 Anki 牌组", 42, p.fill, p).Margin(8, 0, 0, 0)
		if add.Clicked() && !a.busy {
			a.pickPackage()
		}
	})
}

// half is one of the two buttons the header's pill holds.
func half(c *ui.Context, s *ui.SVG, label string, p palette) ui.Element {
	b := ui.ButtonBase(c).Size(41, 40).Radius(20).Center().TextColor(p.ink).Label(label).Tooltip(label)
	respond(b, ui.Transparent, p.hover, 0.9)
	b.Children(func() { ui.Icon(c, s).Size(18, 18) })
	return b
}

// notices are what an import is doing, and that a browser forgets.
func (a *app) notices(c *ui.Context, p palette) {
	if a.status != "" {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(14, 0, 0, 0).Children(func() {
			if a.busy {
				ui.Spinner(c)
			}
			ui.Text(c, a.status).FontSize(13).TextColor(p.sub).Wrap().Grow(1).Basis(0)
		})
	}
	if !a.lib.Persistent() {
		ui.Text(c, "浏览器里的词库只在内存中，刷新页面就会清空。").FontSize(12).TextColor(p.hard).Wrap().Margin(10, 0, 0, 0)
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
func (a *app) goalCard(c *ui.Context, p palette) {
	done := a.all.StudiedToday
	total := done + a.due().Total()
	// One tick per card; a day of more than 40 gets 31 ticks, each a
	// thirtieth of it, as the Articles card ticks every 2 of 60 minutes.
	step := float32(1)
	ticks := max(total, 10) + 1
	if total > 40 {
		step = float32(total) / 30
		ticks = 31
	}
	filled := 0
	for k := range ticks {
		if float32(k)*step < float32(done) {
			filled++
		}
	}
	card(c.Key("goal"), p).Padding(17, 18, 20, 17).Margin(14, 0, 0, 0).Transition(rise(0)).Children(func() {
		ui.Row(c).Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			n := ui.Row(c)
			v := counted(n, "done", float64(done))
			n.Children(func() {
				ui.Textf(c, "今天刷了 %d 个", int(math.Round(v))).FontSize(14.5).TextColor(p.subtle).FontFeatures("tnum")
			})
			ui.Textf(c, "今天共 %d 个", total).FontSize(13).FontWeight(600).FontFeatures("tnum")
		})
		// The tag sits over the place `done` reaches along the ticks, each
		// tick centered in an equal share of the width.
		at := (float32(done)/step + 0.5) / float32(ticks)
		tag := ui.Box(c).Height(18).Margin(10, 0, 0, 0)
		pos := tag.AnimateTo("at", at, ui.Snappy)
		tag.Children(func() {
			label := fmt.Sprint(done)
			w := float32(14 + 7*len(label))
			ui.Row(c).Absolute().Top(0).LeftPercent(pos*100).Translate(-w/2, 0).Size(w, 18).Radius(6).
				Center().Background(p.accent).Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.onAccent).FontFeatures("tnum")
			})
		})
		ui.Row(c).Height(32).AlignItems(ui.End).Margin(6, 0, 0, 0).Children(func() {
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
				ui.Row(c.Key(k)).Grow(1).Basis(0).Justify(ui.Center).Children(func() {
					bar := ui.Box(c).Size(6.6, h).Radius(3.3)
					bar.Background(bar.AnimateColor("c", col, ui.Animation{Duration: 300 * time.Millisecond}))
				})
			}
		})
		// The counts under every fifth tick, and under the last.
		ui.Box(c).Height(12).Margin(8, 0, 0, 0).Children(func() {
			for k := 0; k < ticks; k += 5 {
				if ticks-1-k < 3 && k != 0 {
					continue // the last tick's count takes its place
				}
				tickLabel(c, k, ticks, step, p.faint, p)
			}
			tickLabel(c, ticks-1, ticks, step, p.faint, p)
		})
	})
}

// tickLabel is the count under tick k: the first starts at its tick, the
// last ends at it, the rest are centered under theirs.
func tickLabel(c *ui.Context, k, ticks int, step float32, col ui.Color, p palette) {
	const w = 32
	t := ui.Text(c.Key(k), fmt.Sprint(int(math.Round(float64(float32(k)*step))))).FontSize(10).LineHeight(1.2).FontFeatures("tnum").Width(w).Absolute().Top(0)
	switch {
	case k == 0:
		t.TextColor(p.ink).Left(0).TextAlign(ui.Start)
	case k == ticks-1:
		t.TextColor(col).Right(0).TextAlign(ui.End)
	default:
		t.TextColor(col).LeftPercent((float32(k)+0.5)/float32(ticks)*100).Translate(-w/2, 0).TextAlign(ui.Center)
	}
}

// featuredCard is the deck to study now, as the Articles card of the
// article that keeps the streak: its cover and name, what is left in a
// large line, and the black button that starts it.
func (a *app) featuredCard(c *ui.Context, p palette) {
	deck, q, ok := a.featured()
	if !ok {
		return
	}
	due := a.due()
	card(c.Key("featured"), p).Padding(14, 17, 17, 17).Margin(17, 0, 0, 0).Transition(rise(1)).Children(func() {
		ui.Row(c).Height(24).AlignItems(ui.Center).Children(func() {
			a.thumb(c, deck.ID, leaf(deck.Name), 24, 6, p)
			ui.Text(c, leaf(deck.Name)).FontSize(13).FontWeight(600).SingleLine().Shrink(1).Margin(0, 0, 0, 7)
			note := "今天刷一点，开始连续"
			if a.all.StreakDays > 0 {
				note = fmt.Sprintf("连续 %d 天", a.all.StreakDays)
			}
			ui.Text(c, note).FontSize(13).FontWeight(500).TextColor(p.faint).SingleLine().Margin(0, 0, 0, 9)
		})
		if due.Total() == 0 {
			ui.Text(c, "今天的都刷完了，明天见").FontSize(19).FontWeight(600).LetterSpacing(-0.3).LineHeight(1.3).Wrap().Margin(10, 0, 0, 0)
			if n := len(a.starredIDs()); n > 0 {
				if primary(c.Key("cram-home"), iconStar, fmt.Sprintf("复习收藏的 %d 个词", n), p).AlignSelf(ui.Start).Margin(11, 0, 0, 0).Clicked() {
					a.startCram()
				}
			}
			return
		}
		minutes := int(math.Ceil(float64(due.Total()) * 12 / 60))
		ui.Textf(c, "今天还剩 %d 个词，大约 %d 分钟", due.Total(), minutes).
			FontSize(19).FontWeight(600).LetterSpacing(-0.3).LineHeight(1.3).Wrap().Margin(10, 0, 0, 0)
		ui.Row(c).AlignItems(ui.Center).Margin(11, 0, 0, 0).Children(func() {
			if primary(c.Key("start"), iconArrow, "开始刷", p).Clicked() && q.Total() > 0 {
				a.openDeck(deck)
			}
			ui.Textf(c, "新词 %d · 复习 %d", due.New, due.Learning+due.Review).
				FontSize(12.5).FontWeight(500).TextColor(p.faint).FontFeatures("tnum").Margin(0, 0, 0, 12)
		})
	})
}

// deckFeed lists the decks as the Articles feed lists articles.
func (a *app) deckFeed(c *ui.Context, p palette) {
	ui.Row(c).Height(24).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(26, 0, 4, 0).Children(func() {
		ui.Text(c, "牌组").FontSize(17.5).FontWeight(600).LetterSpacing(-0.2)
		ui.Textf(c, "%d 个", len(a.lib.Decks)).FontSize(13.5).FontWeight(500).TextColor(p.sub)
	})
	for i, d := range a.lib.Decks {
		ui.Column(c.Key(fmt.Sprint("deck", d.ID))).Transition(rise(2 + i)).Children(func() {
			if i > 0 {
				ui.Box(c).Height(1).Background(p.line)
			}
			a.deckItem(c, d, p)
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
func (a *app) deckItem(c *ui.Context, d library.Deck, p palette) {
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
		if m.Item("开始刷").Chosen() {
			a.openDeck(d)
		}
		m.Separator()
		if m.Item("删除牌组…").Chosen() {
			a.confirmDelete(d)
		}
	}
	k := c.Key(d.ID)
	mobile.SwipeRow(k, s, mobile.SwipeOptions{
		Trailing: []mobile.SwipeAction{{Label: "删除", Destructive: true, OnTap: func() { a.confirmDelete(d) }}},
	}, func() {
		// Its shading reaches past the page's edge, so that what it holds
		// lines up with the cards.
		item := ui.ButtonBase(k).Padding(16, 12, 15, 12).Margin(0, -12).Radius(16).AlignItems(ui.Stretch).
			FocusRing(false).Label(d.Name).PopoverMenu(menu)
		bg := ui.Transparent
		if item.Hovered() {
			bg = p.hover
		}
		item.Background(item.AnimateColor("bg", bg, fade))
		item.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Height(24).AlignItems(ui.Center).Children(func() {
					a.thumb(c, d.ID, name, 24, 6, p)
					ui.Textf(c, "已学 %d%%", pct).FontSize(12.5).FontWeight(600).FontFeatures("tnum").Margin(0, 0, 0, 7)
					meta := fmt.Sprintf("%d 词", total)
					if up := parent(d.Name); up != "" {
						meta = up + " · " + meta
					}
					ui.Text(c, meta).FontSize(12.5).FontWeight(500).TextColor(p.faint).FontFeatures("tnum").
						SingleLine().Shrink(1).Margin(0, 0, 0, 9)
				})
				ui.Text(c, name).FontSize(18.6).FontWeight(600).LetterSpacing(-0.2).LineHeight(1.29).Wrap().Margin(10, 24, 0, 0)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Margin(10, 0, 0, 0).Children(func() {
					look := ui.Row(c).Height(33).Padding(0, 15, 0, 11).Gap(5).Radius(999).AlignItems(ui.Center).Background(p.fill)
					look.Children(func() {
						if n := q.Total(); n > 0 {
							ui.Row(c).TextColor(p.ink).Children(func() { ui.Icon(c, iconArrow).Size(15, 15) })
							ui.Text(c, "刷").FontSize(13).FontWeight(600)
							ui.Textf(c, "%d 个", n).FontSize(13).FontWeight(500).TextColor(p.faint).FontFeatures("tnum").Margin(0, 0, 0, 2)
						} else {
							ui.Row(c).TextColor(p.accent).Children(func() { ui.Icon(c, iconCheck).Size(15, 15) })
							ui.Text(c, "今天刷完了").FontSize(13).FontWeight(600)
						}
					})
					circle(c.Key(fmt.Sprint("more", d.ID)), iconDots, "更多", 31, ui.Transparent, p).PopoverMenuButton(menu)
				})
			})
		})
		if item.Clicked() {
			a.openDeck(d)
		}
	})
}

// thumb is a deck's cover, which fades in over a gray square with the
// deck's first letter once it has loaded.
func (a *app) thumb(c *ui.Context, id int64, name string, size, radius float32, p palette) {
	var bm *ui.Bitmap
	if cover := a.covers[id]; cover != "" {
		bm = a.bitmap(cover)
	}
	box := ui.Box(c).Size(size, size).Radius(radius).Center().Background(p.fill).Clip()
	// At once if it was ready as the row first showed.
	var in float32
	if bm == nil {
		in = box.Jump("in", 0)
	} else {
		in = box.AnimateTo("in", 1, ui.Animation{Duration: 320 * time.Millisecond})
	}
	box.Children(func() {
		if in < 1 {
			ui.Text(c, string([]rune(name)[:1])).FontSize(size * 0.42).FontWeight(600).TextColor(p.sub).Opacity(1 - in)
		}
		if bm != nil {
			ui.Image(c, bm).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius).Opacity(in)
		}
	})
}

// tile is a rounded gray square holding a kubai icon, over an empty
// screen's title.
func tile(c *ui.Context, name string, p palette) {
	ui.Box(c).Size(72, 72).Radius(22).Center().Background(p.card).Margin(0, 0, 8, 0).Children(func() {
		tinted(c, name, hueGreen, 38)
	})
}

// empty is a tab with nothing to show yet: a tile, a title and a line.
func empty(c *ui.Context, p palette, icon, title, text string) {
	ui.Column(c).Grow(1).Center().Gap(10).Padding(60, 0, 48, 0).Children(func() {
		tile(c, icon, p)
		ui.Text(c, title).FontSize(20).FontWeight(700).LetterSpacing(-0.3)
		ui.Text(c, text).FontSize(13.5).TextColor(p.sub).TextAlign(ui.Center).LineHeight(1.45).Wrap().MaxWidth(300)
	})
}

// welcome is the home page of an empty library.
func (a *app) welcome(c *ui.Context, p palette) {
	ui.Column(c.Key("welcome")).Grow(1).Center().Gap(10).Padding(0, 0, 48, 0).Children(func() {
		tile(c, "book-stack", p)
		ui.Text(c, "从一个 Anki 牌组开始").FontSize(22).FontWeight(700).LetterSpacing(-0.3)
		hint := "在 Anki 里导出 .apkg，拖进窗口，或点下面选择。"
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			hint = "在 Anki 里导出 .apkg，再点下面选择，或在别的应用里用“刷词”打开它。"
		}
		ui.Text(c, hint).FontSize(13.5).TextColor(p.sub).
			TextAlign(ui.Center).LineHeight(1.45).Wrap().MaxWidth(300)
		if primary(c.Key("import-empty"), iconPlus, "选择文件", p).Margin(10, 0, 0, 0).Clicked() {
			a.pickPackage()
		}
	})
}
