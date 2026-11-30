package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
)

// 词库
//------------------------------------------------------------------

var filters = []struct {
	f     library.Filter
	label string
}{
	{library.AllCards, "全部"},
	{library.NewCards, "新词"},
	{library.LearningCards, "学习中"},
	{library.MatureCards, "已掌握"},
	{library.StarredCards, "收藏"},
	{library.SuspendedCards, "已暂停"},
}

// search is the library's answer for the 词库 tab's query, kept until the
// query or the library changes: the view runs every frame.
type search struct {
	text   string
	filter library.Filter
	deck   int64
	// entries are all the cards that match: the list builds only the rows
	// in view, so there is no need to page them.
	entries []library.Entry
	// starred is how many of the deck's cards are starred.
	starred int
}

// wordKey is what chose the rows the word list shows.
type wordKey struct {
	text   string
	filter library.Filter
	deck   int64
}

func (a *app) results(deck *library.Deck) search {
	text := strings.TrimSpace(a.query)
	var id int64
	if deck != nil {
		id = deck.ID
	}
	if s := a.found; s != nil && s.text == text && s.filter == a.filter && s.deck == id {
		return *s
	}
	s := search{text: text, filter: a.filter, deck: id}
	s.entries = a.lib.Search(library.Query{Deck: deck, Text: text, Filter: a.filter})
	if a.filter == library.StarredCards && text == "" {
		s.starred = len(s.entries)
	} else {
		s.starred = len(a.lib.Search(library.Query{Deck: deck, Filter: library.StarredCards}))
	}
	if a.wordKey != (wordKey{text, a.filter, id}) {
		// Another set of rows: start again from the top. The same query
		// read again, after a card changed, keeps its place.
		a.wordKey = wordKey{text, a.filter, id}
		a.wordList.ScrollTo(0, ui.Start)
	}
	a.found = &s
	return s
}

// changed forgets what was read from the library for the 词库 tab and the
// card pages, after the cards change.
func (a *app) changed() {
	a.found = nil
	a.starred = nil
	a.details = map[int64]library.Detail{}
	a.fitCounted = false
}

// warmSearch reads the cards' text for search on another goroutine, so
// that the first letter typed in 词库, or its first showing, does not wait
// for every card to be drawn.
func (a *app) warmSearch() {
	if a.lib == nil {
		return
	}
	lib := a.lib
	go lib.Search(library.Query{Limit: 1})
}

func (a *app) wordsView(c *ui.Context, p palette) {
	if len(a.lib.Decks) == 0 || a.busy {
		ui.Column(c).Fill().Padding(0, pagePad, 36, pagePad).Children(func() {
			a.header(c, p, "词库", today())
			a.notices(c, p)
			if !a.busy {
				empty(c, p, "book-open", "词库是空的", "导入一个 Anki 牌组，它的词都会在这里，可以搜索、收藏。")
			}
		})
		return
	}
	var deck *library.Deck
	for i := range a.lib.Decks {
		if a.lib.Decks[i].ID == a.wordDeck {
			deck = &a.lib.Decks[i]
		}
	}
	res := a.results(deck)
	shown := res.entries
	total := 0
	for _, d := range a.lib.Decks {
		if a.topLevel(d) {
			total += a.totals[d.ID]
		}
	}
	if deck != nil {
		total = a.totals[deck.ID]
	}
	ui.Column(c).Fill().Children(func() {
		// The title, the search and the chips stay at the top while the
		// words scroll under them.
		ui.Column(c).Padding(0, pagePad, 0, pagePad).Shrink(0).Children(func() {
			a.header(c, p, "词库", fmt.Sprintf("%d 个词 · 收藏 %d", total, res.starred))
			a.searchBox(c, p)
			a.filterChips(c, p)
			a.wordsBar(c, p, deck, len(shown))
			if a.filter == library.StarredCards && len(shown) > 0 {
				if primary(c.Key("cram-words"), iconArrow, fmt.Sprintf("过一遍收藏的 %d 个词", len(a.starredIDs())), p).
					AlignSelf(ui.Start).Margin(4, 0, 8, 0).Clicked() {
					a.startCram()
				}
			}
		})
		ui.Box(c).Height(1).Background(p.line).Margin(0, pagePad).Shrink(0)
		now := time.Now()
		a.wordList.Key = func(i int) any { return shown[i].Card.ID }
		ui.List(c.Key("word-list"), &a.wordList, len(shown)).Grow(1).Basis(0).Padding(0, pagePad, 32, pagePad).
			Children(func() {
				if len(shown) == 0 {
					msg := "没有符合的词"
					if a.query == "" && a.filter == library.StarredCards {
						msg = "还没有收藏的词：在卡片页或刷词时点 ☆"
					}
					ui.Text(c, msg).FontSize(14).TextColor(p.faint).AlignSelf(ui.Center).Margin(40, 0, 0, 0)
				}
			}).
			Rows(func(row ui.ListRow) {
				i := row.Index
				ui.Column(row.Context).Children(func() {
					if i > 0 {
						ui.Box(c).Height(1).Background(p.line)
					}
					a.wordRow(c, shown[i], now, p)
				})
			})
	})
}

// wordsBar is how many words match, and the deck they are chosen from.
func (a *app) wordsBar(c *ui.Context, p palette, deck *library.Deck, n int) {
	label := "全部牌组"
	if deck != nil {
		label = leaf(deck.Name)
	}
	ui.Row(c).Height(24).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(18, 0, 4, 0).Children(func() {
		ui.Text(c, fmt.Sprintf("%d 个", n)).FontSize(13.5).FontWeight(500).TextColor(p.sub).FontFeatures("tnum")
		if len(a.lib.Decks) > 1 {
			b := ui.ButtonBase(c.Key("deck-pick")).Height(28).PaddingX(10).Gap(4).Radius(14).AlignItems(ui.Center).
				TextColor(p.subtle).Label("选择牌组")
			respond(b, ui.Transparent, p.hover, 0.96)
			b.Children(func() {
				ui.Text(c, label).FontSize(13.5).FontWeight(600).SingleLine().MaxWidth(200)
				ui.Icon(c, iconUpDown).Size(12, 12)
			})
			b.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item("全部牌组").Checked(deck == nil).Chosen() {
					a.wordDeck = 0
				}
				m.Separator()
				for _, d := range a.lib.Decks {
					if m.Item(strings.ReplaceAll(d.Name, "::", " › ")).Checked(deck != nil && d.ID == deck.ID).Chosen() {
						a.wordDeck = d.ID
					}
				}
			})
		}
	})
}

// searchBox is the gray pill the query is typed into.
func (a *app) searchBox(c *ui.Context, p palette) {
	ui.Row(c).Height(42).Radius(999).Background(p.fill).Padding(0, 8, 0, 15).Gap(9).AlignItems(ui.Center).Margin(16, 0, 0, 0).
		Role(ui.RoleSearch).Children(func() {
		ui.Row(c).TextColor(p.sub).Children(func() { ui.Icon(c, iconSearch).Size(17, 17) })
		ui.TextInputBase(c.Key("query"), &a.query).Placeholder("搜索单词或释义").Label("搜索单词").Search().
			FontSize(15).Grow(1).Basis(0)
		if a.query != "" {
			x := ui.ButtonBase(c.Key("clear")).Size(28, 28).Radius(14).Center().TextColor(p.sub).Label("清空")
			respond(x, ui.Transparent, p.hover, 0.9)
			x.Children(func() { ui.Icon(c, iconClose).Size(15, 15) })
			if x.Clicked() {
				a.query = ""
			}
		}
	})
}

// filterChips choose where the listed cards are, as the Articles chips.
func (a *app) filterChips(c *ui.Context, p palette) {
	ui.ScrollHorizontal(c).Margin(12, -pagePad, 0, -pagePad).Scrollbars(false).Children(func() {
		ui.Row(c).Gap(6).Padding(0, pagePad).Children(func() {
			for _, f := range filters {
				on := a.filter == f.f
				b := ui.ButtonBase(c.Key(fmt.Sprint("chip", f.f))).Height(34).PaddingX(14).Radius(17).Center().Label(f.label)
				if on {
					respond(b, p.solid, p.solidHover, 0.96)
					b.TextColor(p.onSolid)
				} else {
					respond(b, p.bg, p.hover, 0.96)
					b.Border(1, p.line).TextColor(p.ink)
				}
				b.Children(func() { ui.Text(c, f.label).FontSize(13.5).FontWeight(500).SingleLine() })
				if b.Clicked() && a.filter != f.f {
					a.filter = f.f
					mygo.Haptics.Selection()
				}
			}
		})
	})
}

// wordRow is a card in the list: its word in the serif, its meaning in
// gray, where it is and when it comes back; a star if starred.
func (a *app) wordRow(c *ui.Context, e library.Entry, now time.Time, p palette) {
	front := e.Front
	if front == "" {
		front = "（无文字）"
	}
	row := ui.ButtonBase(c.Key(e.Card.ID)).Padding(12, 12, 12, 12).Margin(0, -12).Radius(14).Gap(12).
		AlignItems(ui.Center).FocusRing(false).Label(front)
	// The hover is painted, not built: the pointer going over the rows
	// then costs a repaint, not a new pass over the view.
	hover := p.hover
	row.Draw(func(pt *ui.Painter, r ui.Rect) {
		if row.Hovered() {
			pt.Fill(r, hover, 14)
		}
	})
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, front).Font(serif).FontSize(18).SingleLine().Shrink(1)
				if e.Card.Starred {
					ui.Row(c).TextColor(p.hard).Children(func() { ui.Icon(c, iconStarFill).Size(13, 13) })
				}
			})
			if e.Back != "" {
				ui.Text(c, e.Back).FontSize(13).TextColor(p.subtle).SingleLine()
			}
		})
		ui.Column(c).AlignItems(ui.End).Gap(3).Shrink(0).Children(func() {
			name, col := stateLabel(e.Card, p)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(col)
				ui.Text(c, name).FontSize(12).FontWeight(600).TextColor(p.subtle)
			})
			if when := dueLabel(e.Card, now); when != "" {
				ui.Text(c, when).FontSize(12).TextColor(p.faint).FontFeatures("tnum")
			}
		})
	})
	if row.Clicked() {
		a.openCard(e.Card.ID)
	}
}

// stateLabel names where a card is, with its dot's colour.
func stateLabel(card library.Card, p palette) (string, ui.Color) {
	switch {
	case card.Suspended:
		return "已暂停", p.muted
	case card.State == library.New:
		return "新词", p.column
	case card.State == library.ReviewState && card.Interval >= 21:
		return "已掌握", p.accent
	}
	return "学习中", p.accentMid
}

// dueLabel says when a card comes back: "今天", "明天", "3天后", "2个月后".
func dueLabel(card library.Card, now time.Time) string {
	if card.State == library.New || card.Due.IsZero() || card.Suspended {
		return ""
	}
	d := card.Due.Sub(now)
	switch {
	case d <= 0:
		return "该复习了"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟后", max(1, int(d.Minutes())))
	case d < 20*time.Hour && card.Due.Day() == now.Day():
		return "今天"
	}
	y1, m1, d1 := now.Date()
	y2, m2, d2 := card.Due.In(now.Location()).Date()
	days := int(math.Round(time.Date(y2, m2, d2, 12, 0, 0, 0, time.UTC).Sub(time.Date(y1, m1, d1, 12, 0, 0, 0, time.UTC)).Hours() / 24))
	switch {
	case days <= 0:
		return "今天"
	case days == 1:
		return "明天"
	case days < 31:
		return fmt.Sprintf("%d天后", days)
	case days < 365:
		return fmt.Sprintf("%.0f个月后", float64(days)/30)
	}
	return fmt.Sprintf("%.1f年后", float64(days)/365)
}

// Card page
//------------------------------------------------------------------

func (a *app) detail(id int64) (library.Detail, error) {
	if d, ok := a.details[id]; ok {
		return d, nil
	}
	d, err := a.lib.CardDetail(id, time.Now())
	if err == nil {
		a.details[id] = d
	}
	return d, err
}

// cardPage is a card: both its sides as the study card shows them, where
// it is in its learning, its answers, and what can be done to it.
func (a *app) cardPage(c *ui.Context, p palette, id int64) {
	d, err := a.detail(id)
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(16, pagePad, 0, pagePad).Gap(10).AlignItems(ui.Center).Children(func() {
			if circle(c.Key("card-back"), iconBack, "返回", 40, p.fill, p).Clicked() {
				a.nav.Back()
			}
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(1).Children(func() {
				if err == nil {
					ui.Text(c, leaf(d.Deck)).FontSize(14).FontWeight(600).SingleLine()
					name, _ := stateLabel(d.Card, p)
					ui.Text(c, name).FontSize(12.5).FontWeight(500).TextColor(p.sub)
				}
			})
			if err != nil {
				ui.Box(c).Size(40, 40)
				return
			}
			ui.Row(c).Height(40).Radius(999).Background(p.fill).Padding(0, 4).Children(func() {
				star, label := iconStar, "收藏"
				if d.Card.Starred {
					star, label = iconStarFill, "取消收藏"
				}
				s := half(c.Key("star"), star, label, p)
				if d.Card.Starred {
					s.TextColor(p.hard)
				}
				if s.Clicked() {
					a.setStarred(id, !d.Card.Starred)
				}
				half(c.Key("card-more"), iconDots, "更多", p).PopoverMenuButton(func(m *ui.Menu) {
					a.cardMenu(m, d.Card)
				})
			})
		})
		if err != nil {
			ui.Text(c, "找不到这张卡片").FontSize(15).TextColor(p.sub).AlignSelf(ui.Center).Margin(80, 0, 0, 0)
			return
		}
		ui.Scroll(c).Grow(1).Basis(0).Children(func() {
			ui.Column(c).Padding(16, pagePad, 32, pagePad).Children(func() {
				a.imgMax = 260
				card(c, p).Padding(30, 26).Gap(14).AlignItems(ui.Center).Children(func() {
					a.blocks(c, "q", d.Question.Blocks, p)
					ui.Box(c).Height(1).Width(56).Background(p.line).Margin(6, 0)
					a.blocks(c, "a", library.AnswerOnly(d.Answer.Blocks), p)
				})
				a.memoryCard(c, d, p)
				a.historyList(c, d, p)
			})
		})
	})
}

// cardMenu holds what can be done to a card besides starring it.
func (a *app) cardMenu(m *ui.Menu, card library.Card) {
	pause := "暂停学习"
	if card.Suspended {
		pause = "恢复学习"
	}
	if m.Item(pause).Chosen() {
		a.setSuspended(card.ID, !card.Suspended)
	}
	if m.Item("重新学习").Disabled(card.State == library.New).Chosen() {
		if err := a.lib.Forget(card.ID); err != nil {
			a.status = "重置失败：" + err.Error()
		}
		a.changed()
		a.refresh()
	}
}

func (a *app) setStarred(id int64, on bool) {
	if err := a.lib.SetStarred(id, on); err != nil {
		a.status = "收藏失败：" + err.Error()
	}
	mygo.Haptics.Light()
	a.changed()
}

func (a *app) setSuspended(id int64, on bool) {
	if err := a.lib.SetSuspended(id, on); err != nil {
		a.status = "暂停失败：" + err.Error()
	}
	a.changed()
	a.refresh()
}

// memoryCard is how well the card is known: the chance it is remembered
// now as a row of ticks, as the goal card's, and its figures.
func (a *app) memoryCard(c *ui.Context, d library.Detail, p palette) {
	now := time.Now()
	card(c, p).Padding(17, 18, 18, 17).Margin(14, 0, 0, 0).Children(func() {
		ui.Row(c).Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "现在还记得的可能").FontSize(14).TextColor(p.subtle)
			label := "还没学过"
			if d.Recall >= 0 {
				label = fmt.Sprintf("%.0f%%", d.Recall*100)
			}
			ui.Text(c, label).FontSize(13).FontWeight(600).FontFeatures("tnum")
		})
		const ticks = 31
		filled := 0
		if d.Recall > 0 {
			filled = int(math.Round(d.Recall * (ticks - 1)))
		}
		ui.Row(c).Height(26).AlignItems(ui.End).Margin(12, 0, 0, 0).Children(func() {
			for k := range ticks {
				h := float32(17)
				if k%5 == 0 {
					h = 26
				}
				col := p.track
				if k < filled {
					col = p.ramp(float32(k) / float32(max(filled-1, 1)))
				}
				ui.Row(c.Key(k)).Grow(1).Basis(0).Justify(ui.Center).Children(func() {
					ui.Box(c).Size(5.6, h).Radius(2.8).Background(col)
				})
			}
		})
		figure := func(label, value string) {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Text(c, value).FontSize(17).FontWeight(700).FontFeatures("tnum").SingleLine()
				ui.Text(c, label).FontSize(12).TextColor(p.sub)
			})
		}
		ui.Row(c).Margin(16, 0, 0, 0).Children(func() {
			next := dueLabel(d.Card, now)
			if next == "" {
				next = "—"
			}
			figure("下次复习", next)
			interval := "—"
			if d.Card.Interval > 0 {
				interval = fmt.Sprintf("%d 天", d.Card.Interval)
			}
			figure("间隔", interval)
			figure("复习", fmt.Sprintf("%d 次", d.Card.Reps))
			figure("忘记", fmt.Sprintf("%d 次", d.Card.Lapses))
		})
	})
}

// historyList is the card's answers, newest first: when, the answer in
// its swipe's colour, and how long it took.
func (a *app) historyList(c *ui.Context, d library.Detail, p palette) {
	ui.Row(c).Height(24).AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(24, 0, 6, 0).Children(func() {
		ui.Text(c, "复习记录").FontSize(17.5).FontWeight(600).LetterSpacing(-0.2)
		ui.Textf(c, "%d 次", len(d.Reviews)).FontSize(13.5).FontWeight(500).TextColor(p.sub).FontFeatures("tnum")
	})
	if len(d.Reviews) == 0 {
		ui.Text(c, "还没有刷过这张").FontSize(14).TextColor(p.faint).Margin(8, 0, 0, 0)
		return
	}
	for i, r := range d.Reviews {
		if i > 0 {
			ui.Box(c.Key(fmt.Sprint("hr", i))).Height(1).Background(p.line)
		}
		ui.Row(c.Key(fmt.Sprint("h", i))).Height(48).AlignItems(ui.Center).Gap(10).Children(func() {
			at := r.At.In(time.Local)
			ui.Text(c, fmt.Sprintf("%d月%d日 %02d:%02d", at.Month(), at.Day(), at.Hour(), at.Minute())).
				FontSize(14).FontFeatures("tnum").Grow(1)
			col := p.rating(r.Rating)
			ui.Row(c).Height(24).PaddingX(10).Radius(12).AlignItems(ui.Center).Background(col.Alpha(0.13)).Children(func() {
				ui.Text(c, r.Rating.Label()).FontSize(12.5).FontWeight(600).TextColor(col)
			})
			ui.Textf(c, "%d 秒", int(math.Round(r.Taken.Seconds()))).FontSize(12.5).TextColor(p.faint).
				FontFeatures("tnum").Width(44).TextAlign(ui.End)
		})
	}
}
