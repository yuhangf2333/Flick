package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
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
	text := strings.TrimSpace(a.query.Peek())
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
		if a.wordList != nil {
			a.wordList.ScrollTo(0, style.Start)
		}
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

func (a *app) wordsView() {
	ui.DynamicOn(func() bool {
		a.ver.Get()
		return len(a.lib.Decks) == 0 || a.busy
	}, func(none bool) {
		if none {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, pagePad, 36, pagePad)).Children(func() {
				a.live(func(p palette) {
					a.header(p, "词库", today())
					a.notices(p)
					if !a.busy {
						empty(p, "book-open", "词库是空的", "导入一个 Anki 牌组，它的词都会在这里，可以搜索、收藏。")
					}
				})
			})
			return
		}
		a.wordsPage()
	})
}

// wordDeckOf is the deck 词库 lists the cards of, nil for all.
func (a *app) wordDeckOf() *library.Deck {
	for i := range a.lib.Decks {
		if a.lib.Decks[i].ID == a.wordDeck {
			return &a.lib.Decks[i]
		}
	}
	return nil
}

// found is what 词库 shows, read again as the query or the state changes.
func (a *app) shownWords() search {
	a.ver.Get()
	a.query.Get()
	return a.results(a.wordDeckOf())
}

// liveWords is live, also made again as the query changes.
func (a *app) liveWords(fn func(p palette, res search)) {
	first := true
	ui.Dynamic(func() {
		res := a.shownWords()
		was := stale
		stale = was || !first
		first = false
		fn(a.pal(), res)
		stale = was
	})
}

func (a *app) wordsPage() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// The title, the search and the chips stay at the top while the
		// words scroll under them.
		ui.Column().Style(style.Padding(0, pagePad, 0, pagePad), style.NoShrink(true)).Children(func() {
			a.liveWords(func(p palette, res search) {
				deck := a.wordDeckOf()
				total := 0
				for _, d := range a.lib.Decks {
					if a.topLevel(d) {
						total += a.totals[d.ID]
					}
				}
				if deck != nil {
					total = a.totals[deck.ID]
				}
				a.header(p, "词库", fmt.Sprintf("%d 个词 · 收藏 %d", total, res.starred))
			})
			a.themed(a.searchBox)
			a.liveWords(func(p palette, res search) {
				a.filterChips(p)
				a.wordsBar(p, a.wordDeckOf(), len(res.entries))
				if a.filter == library.StarredCards && len(res.entries) > 0 {
					primary(iconArrow, fmt.Sprintf("过一遍收藏的 %d 个词", len(a.starredIDs())), p).
						Style(style.AlignSelf(style.Start), style.Margin(4, 0, 8, 0)).OnClick(a.on(a.startCram))
				}
			})
		})
		a.live(func(p palette) {
			ui.Box().Style(style.Height(1), style.Background(p.line), style.Margin(0, pagePad), style.NoShrink(true))
		})
		a.liveWords(func(p palette, res search) {
			if len(res.entries) > 0 {
				return
			}
			msg := "没有符合的词"
			if a.query.Peek() == "" && a.filter == library.StarredCards {
				msg = "还没有收藏的词：在卡片页或刷词时点 ☆"
			}
			ui.Text(msg).Style(style.FontSize(14), style.TextColor(p.faint), style.AlignSelf(style.Center), style.Margin(40, 0, 0, 0))
		})
		a.wordList = ui.List(func() []library.Entry { return a.shownWords().entries },
			func(e library.Entry) int64 { return e.Card.ID },
			func(e library.Entry, r ui.ListRow) {
				a.themed(func(p palette) {
					ui.Column().Children(func() {
						if r.Index() > 0 {
							ui.Box().Style(style.Height(1), style.Background(p.line))
						}
						a.wordRow(e, time.Now(), p)
					})
				})
			}).Style(style.Grow(1), style.Basis(0), style.Padding(0, pagePad, 32, pagePad))
	})
}

// wordsBar is how many words match, and the deck they are chosen from.
func (a *app) wordsBar(p palette, deck *library.Deck, n int) {
	label := "全部牌组"
	if deck != nil {
		label = leaf(deck.Name)
	}
	ui.Row().Style(style.Height(24), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Margin(18, 0, 4, 0)).Children(func() {
		ui.Textf("%d 个", n).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.sub), style.FontFeatures("tnum"))
		if len(a.lib.Decks) > 1 {
			b := ui.ButtonBase().Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Gap(4), style.Radius(14), style.Align(style.Center), style.TextColor(p.subtle),
				respond(style.Transparent, p.hover, 0.96)).Label("选择牌组")
			b.Children(func() {
				ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true), style.MaxWidth(200))
				ui.Icon(iconUpDown).Style(size(12))
			})
			b.PopoverMenuButton(func(m *ui.Menu) {
				m.Item("全部牌组").Checked(deck == nil).OnClick(a.on(func() { a.wordDeck = 0 }))
				m.Separator()
				for _, d := range a.lib.Decks {
					m.Item(strings.ReplaceAll(d.Name, "::", " › ")).Checked(deck != nil && d.ID == deck.ID).OnClick(a.on(func() { a.wordDeck = d.ID }))
				}
			})
		}
	})
}

// searchBox is the gray pill the query is typed into.
func (a *app) searchBox(p palette) {
	ui.Row().Style(style.Height(42), style.Radius(999), style.Background(p.fill), style.Padding(0, 8, 0, 15), style.Gap(9), style.Align(style.Center), style.Margin(16, 0, 0, 0)).
		Role(ui.RoleSearch).Children(func() {
		ui.Row().Style(style.TextColor(p.sub)).Children(func() { ui.Icon(iconSearch).Style(size(17)) })
		ui.TextInputBase(a.query).Placeholder("搜索单词或释义").Search().Label("搜索单词").
			Style(style.FontSize(15), style.Grow(1), style.Basis(0))
		ui.Show(func() bool { return a.query.Get() != "" }, func() {
			ui.ButtonBase().Style(size(28), style.Radius(14), centered, style.TextColor(p.sub), respond(style.Transparent, p.hover, 0.9)).Label("清空").
				Children(func() { ui.Icon(iconClose).Style(size(15)) }).
				OnClick(func() { a.query.Set("") })
		})
	})
}

// filterChips choose where the listed cards are, as the Articles chips.
func (a *app) filterChips(p palette) {
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Margin(12, -pagePad, 0, -pagePad)).Scrollbars(false).Children(func() {
		ui.Row().Style(style.Gap(6), style.Padding(0, pagePad)).Children(func() {
			for _, f := range filters {
				on := a.filter == f.f
				b := ui.ButtonBase().Style(style.Height(34), style.Padding(0, 14, 0, 14), style.Radius(17), centered).Label(f.label)
				if on {
					b.Style(respond(p.solid, p.solidHover, 0.96), style.TextColor(p.onSolid))
				} else {
					b.Style(respond(p.bg, p.hover, 0.96), style.BorderWidth(1), style.BorderColor(p.line), style.TextColor(p.ink))
				}
				b.Children(func() { ui.Text(f.label).Style(style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true)) })
				b.OnClick(a.on(func() {
					if a.filter != f.f {
						a.filter = f.f
						mygo.Haptics.Selection()
					}
				}))
			}
		})
	})
}

// wordRow is a card in the list: its word in the serif, its meaning in
// gray, where it is and when it comes back; a star if starred.
func (a *app) wordRow(e library.Entry, now time.Time, p palette) {
	front := e.Front
	if front == "" {
		front = "（无文字）"
	}
	row := ui.ButtonBase().Style(style.Padding(12, 12, 12, 12), style.Margin(0, -12), style.Radius(14), style.Gap(12), style.Align(style.Center),
		style.Hover(style.Background(p.hover))).FocusRing(false).Label(front)
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(front).Style(style.Font(serif), style.FontSize(18), style.SingleLine(true), style.Shrink(1))
				if e.Card.Starred {
					ui.Row().Style(style.TextColor(p.hard)).Children(func() { ui.Icon(iconStarFill).Style(size(13)) })
				}
			})
			if e.Back != "" {
				ui.Text(e.Back).Style(style.FontSize(13), style.TextColor(p.subtle), style.SingleLine(true))
			}
		})
		ui.Column().Style(style.Align(style.End), style.Gap(3), style.NoShrink(true)).Children(func() {
			name, col := stateLabel(e.Card, p)
			ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				ui.Box().Style(size(6), style.Radius(3), style.Background(col))
				ui.Text(name).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.subtle))
			})
			if when := dueLabel(e.Card, now); when != "" {
				ui.Text(when).Style(style.FontSize(12), style.TextColor(p.faint), style.FontFeatures("tnum"))
			}
		})
	})
	row.OnClick(a.on(func() { a.openCard(e.Card.ID) }))
}

// stateLabel names where a card is, with its dot's colour.
func stateLabel(card library.Card, p palette) (string, style.Color) {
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
func (a *app) cardPage(id int64) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.live(func(p palette) {
			d, err := a.detail(id)
			ui.Row().Style(style.Padding(16, pagePad, 0, pagePad), style.Gap(10), style.Align(style.Center)).Children(func() {
				circle(iconBack, "返回", 40, p.fill, p).OnClick(a.nav.Back)
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center), style.Gap(1)).Children(func() {
					if err == nil {
						ui.Text(leaf(d.Deck)).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
						name, _ := stateLabel(d.Card, p)
						ui.Text(name).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.sub))
					}
				})
				if err != nil {
					ui.Box().Style(size(40))
					return
				}
				ui.Row().Style(style.Height(40), style.Radius(999), style.Background(p.fill), style.Padding(0, 4)).Children(func() {
					star, label := iconStar, "收藏"
					if d.Card.Starred {
						star, label = iconStarFill, "取消收藏"
					}
					s := half(star, label, p)
					if d.Card.Starred {
						s.Style(style.TextColor(p.hard))
					}
					s.OnClick(a.on(func() { a.setStarred(id, !d.Card.Starred) }))
					half(iconDots, "更多", p).PopoverMenuButton(func(m *ui.Menu) {
						a.cardMenu(m, d.Card)
					})
				})
			})
			if err != nil {
				ui.Text("找不到这张卡片").Style(style.FontSize(15), style.TextColor(p.sub), style.AlignSelf(style.Center), style.Margin(80, 0, 0, 0))
			}
		})
		ui.ScrollView().Style(style.Grow(1), style.Basis(0)).Children(func() {
			ui.Column().Style(style.Padding(16, pagePad, 32, pagePad)).Children(func() {
				a.live(func(p palette) {
					d, err := a.detail(id)
					if err != nil {
						return
					}
					imgMax := func() float32 { return 260 }
					card(p).Style(style.Padding(30, 26), style.Gap(14), style.Align(style.Center)).Children(func() {
						a.blocks("q", d.Question.Blocks, imgMax, p)
						ui.Box().Style(style.Height(1), style.Width(56), style.Background(p.line), style.Margin(6, 0))
						a.blocks("a", library.AnswerOnly(d.Answer.Blocks), imgMax, p)
					})
					a.memoryCard(d, p)
					a.historyList(d, p)
				})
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
	m.Item(pause).OnClick(a.on(func() { a.setSuspended(card.ID, !card.Suspended) }))
	m.Item("重新学习").Disabled(card.State == library.New).OnClick(a.on(func() {
		if err := a.lib.Forget(card.ID); err != nil {
			a.status = "重置失败：" + err.Error()
		}
		a.changed()
		a.refresh()
	}))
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
func (a *app) memoryCard(d library.Detail, p palette) {
	now := time.Now()
	card(p).Style(style.Padding(17, 18, 18, 17), style.Margin(14, 0, 0, 0)).Children(func() {
		ui.Row().Style(style.Height(20), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text("现在还记得的可能").Style(style.FontSize(14), style.TextColor(p.subtle))
			label := "还没学过"
			if d.Recall >= 0 {
				label = fmt.Sprintf("%.0f%%", d.Recall*100)
			}
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"))
		})
		const ticks = 31
		filled := 0
		if d.Recall > 0 {
			filled = int(math.Round(d.Recall * (ticks - 1)))
		}
		ui.Row().Style(style.Height(26), style.Align(style.End), style.Margin(12, 0, 0, 0)).Children(func() {
			for k := range ticks {
				h := float32(17)
				if k%5 == 0 {
					h = 26
				}
				col := p.track
				if k < filled {
					col = p.ramp(float32(k) / float32(max(filled-1, 1)))
				}
				ui.Row().Key(k).Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
					ui.Box().Style(size(5.6, h), style.Radius(2.8), style.Background(col))
				})
			}
		})
		figure := func(label, value string) {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.Gap(3)).Children(func() {
				ui.Text(value).Style(style.FontSize(17), style.FontWeight(700), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Text(label).Style(style.FontSize(12), style.TextColor(p.sub))
			})
		}
		ui.Row().Style(style.Margin(16, 0, 0, 0)).Children(func() {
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
func (a *app) historyList(d library.Detail, p palette) {
	ui.Row().Style(style.Height(24), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Margin(24, 0, 6, 0)).Children(func() {
		ui.Text("复习记录").Style(style.FontSize(17.5), style.FontWeight(600), style.LetterSpacing(-0.2))
		ui.Textf("%d 次", len(d.Reviews)).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.sub), style.FontFeatures("tnum"))
	})
	if len(d.Reviews) == 0 {
		ui.Text("还没有刷过这张").Style(style.FontSize(14), style.TextColor(p.faint), style.Margin(8, 0, 0, 0))
		return
	}
	for i, r := range d.Reviews {
		if i > 0 {
			ui.Box().Key(fmt.Sprint("hr", i)).Style(style.Height(1), style.Background(p.line))
		}
		ui.Row().Key(fmt.Sprint("h", i)).Style(style.Height(48), style.Align(style.Center), style.Gap(10)).Children(func() {
			at := r.At.In(time.Local)
			ui.Textf("%d月%d日 %02d:%02d", at.Month(), at.Day(), at.Hour(), at.Minute()).
				Style(style.FontSize(14), style.FontFeatures("tnum"), style.Grow(1))
			col := p.rating(r.Rating)
			ui.Row().Style(style.Height(24), style.Padding(0, 10, 0, 10), style.Radius(12), style.Align(style.Center), style.Background(col.Alpha(0.13))).Children(func() {
				ui.Text(r.Rating.Label()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(col))
			})
			ui.Textf("%d 秒", int(math.Round(r.Taken.Seconds()))).Style(style.FontSize(12.5), style.TextColor(p.faint), style.FontFeatures("tnum"), style.Width(44), style.TextAlign(style.End))
		})
	}
}
