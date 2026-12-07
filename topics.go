package main

import (
	"fmt"
	"hash/fnv"
	"html"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"flick/internal/anki"
	"flick/internal/library"
)

// 专题
//------------------------------------------------------------------

// A topic is a small pack of words on one theme (食物, 不规则动词, 葡语的
// 变位) that comes with the app. Adding it imports it as a deck under
// 专题, which is then studied, searched and scheduled as any other.

type topic struct {
	id, title string
	icon      string
	hue       float64
	lines     string
}

// topicCard is a card of a topic: what the front asks, a hint under it,
// the answer and a note under the answer.
type topicCard struct {
	front, back, hint, note string
	// forms are the answer's lines, for a conjugation: each a person and
	// its form ("eu", "falo").
	forms [][2]string
}

func (t topic) cards() []topicCard {
	var out []topicCard
	for _, line := range strings.Split(strings.TrimSpace(t.lines), "\n") {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 2 {
			continue
		}
		c := topicCard{front: f[0], back: f[1]}
		if len(f) > 2 {
			c.hint = f[2]
		}
		if len(f) > 3 {
			c.note = f[3]
		}
		if strings.Contains(c.back, ";") {
			for _, form := range strings.Split(c.back, ";") {
				form = strings.TrimSpace(form)
				i := strings.LastIndex(form, " ")
				c.forms = append(c.forms, [2]string{strings.ReplaceAll(form[:i], ",", " /"), form[i+1:]})
			}
		}
		out = append(out, c)
	}
	return out
}

// deckName is the deck the topic is added as.
func (t topic) deckName() string { return "专题::" + t.title }

// sample is the first few words, as a card shows them before it is
// opened.
func (t topic) sample(n int) string {
	var words []string
	seen := map[string]bool{}
	for _, c := range t.cards() {
		if len(words) == n {
			break
		}
		if !seen[c.front] {
			seen[c.front] = true
			words = append(words, c.front)
		}
	}
	return strings.Join(words, " · ")
}

// key tells the cards of a topic apart: a verb comes once for each tense.
func (c topicCard) key() string { return c.front + "|" + c.hint }

func topicByID(id string) (topic, bool) {
	for _, t := range topics {
		if t.id == id {
			return t, true
		}
	}
	return topic{}, false
}

// topicNotetype is the note type of every topic's cards: the front, with
// its hint under it, and the answer, with its note.
var topicNotetype = anki.Notetype{
	ID:   1732900000001,
	Name: "Flick 专题",
	CSS:  ".card { text-align: center; }",
	Fields: []anki.Field{
		{Name: "Front", Ord: 0}, {Name: "Back", Ord: 1}, {Name: "Hint", Ord: 2}, {Name: "Note", Ord: 3},
	},
	Templates: []anki.Template{{
		Name: "Card 1",
		QFmt: `{{Front}}{{#Hint}}<div class="hint"><small>{{Hint}}</small></div>{{/Hint}}`,
		AFmt: `{{FrontSide}}<hr id=answer>{{Back}}{{#Note}}<div class="hint">{{Note}}</div>{{/Note}}`,
	}},
}

// topicID is a stable id for something of a topic, so that adding a
// topic again finds the notes it added before.
func topicID(parts ...string) int64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	// Anki's ids are milliseconds: keep to that size, past 2001.
	return 1_000_000_000_000 + int64(h.Sum64()%900_000_000_000)
}

// topicPackage is a topic as an Anki package, for the library to import.
func topicPackage(t topic) *anki.Package {
	deck := anki.Deck{ID: topicID("deck", t.id), Name: t.deckName()}
	col := &anki.Collection{
		Created:   time.Now(),
		Decks:     []anki.Deck{deck},
		Notetypes: []anki.Notetype{topicNotetype},
	}
	for i, c := range t.cards() {
		back := html.EscapeString(c.back)
		if len(c.forms) > 0 {
			var b strings.Builder
			for _, f := range c.forms {
				fmt.Fprintf(&b, `<div><span class="hint">%s</span>&nbsp;&nbsp;<b>%s</b></div>`, html.EscapeString(f[0]), html.EscapeString(f[1]))
			}
			back = b.String()
		}
		nid := topicID("note", t.id, c.key())
		col.Notes = append(col.Notes, anki.Note{
			ID:         nid,
			GUID:       "flick-" + t.id + "-" + c.key(),
			NotetypeID: topicNotetype.ID,
			Fields:     []string{html.EscapeString(c.front), back, html.EscapeString(c.hint), html.EscapeString(c.note)},
			Tags:       []string{"flick-专题"},
			Modified:   col.Created,
		})
		col.Cards = append(col.Cards, anki.Card{
			ID: topicID("card", t.id, c.key()), NoteID: nid, DeckID: deck.ID,
			Type: anki.CardNew, Queue: anki.QueueNew, Due: int64(i + 1),
		})
	}
	return &anki.Package{Collection: col}
}

// topicDeck is the deck a topic was added as, if it was.
func (a *app) topicDeck(t topic) (library.Deck, bool) {
	for _, d := range a.lib.Decks {
		if d.Name == t.deckName() {
			return d, true
		}
	}
	return library.Deck{}, false
}

// addTopic imports a topic as a deck and starts studying it; a topic
// added already is studied as it is.
func (a *app) addTopic(t topic) {
	if a.busy {
		return
	}
	if d, ok := a.topicDeck(t); ok {
		a.openDeck(d)
		return
	}
	if _, err := a.lib.Import(topicPackage(t), t.id); err != nil {
		a.status = "添加专题失败：" + err.Error()
		return
	}
	if err := a.lib.Save(); err != nil {
		a.status = "保存失败：" + err.Error()
	}
	mygo.Haptics.Success()
	a.refresh()
	if d, ok := a.topicDeck(t); ok {
		a.openDeck(d)
	}
}

// topicsView is the 专题 tab: a card for each topic.
func (a *app) topicsView() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Padding(0, pagePad, 32, pagePad)).Children(func() {
			ui.Text("专题").Style(s.FontSize(34), s.FontWeight(700), s.LetterSpacing(-0.8), s.LineHeight(1.18), s.Margin(18, 0, 6, 0))
			a.live(func(p palette) {
				for i, t := range topics {
					ui.Column().Key("t"+t.id).Style(s.Margin(12, 0, 0, 0), rise(i)).Children(func() {
						a.topicTile(p, t)
					})
				}
			})
		})
	})
}

// topicTile is a topic: its icon, title and size, a few of its words, and
// how far it is learned once added.
func (a *app) topicTile(p palette, t topic) {
	n := len(t.cards())
	deck, added := a.topicDeck(t)
	b := ui.ButtonBase().Style(s.Radius(24), s.Padding(18, 18, 18, 18), s.Gap(14), s.Align(s.Center),
		respond(p.card, p.card.MixOklab(p.ink, 0.04), 0.98)).FocusRing(false).Label(t.title)
	b.Children(func() {
		ui.Box().Style(size(52), s.Radius(16), s.Align(s.Center), s.Justify(s.Center), s.Background(p.raised), s.NoShrink(true)).Children(func() {
			tinted(t.icon, t.hue, 32)
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(t.title).Style(s.FontSize(17), s.FontWeight(650), s.LetterSpacing(-0.2), s.SingleLine(true))
			ui.Text(t.sample(4)).Style(s.Font(serif), s.FontSize(14), s.TextColor(p.subtle), s.SingleLine(true))
			if added {
				learned := a.stats[deck.ID].Learned
				progress(float64(learned)/float64(max(a.totals[deck.ID], 1)), "已学", p).Style(s.Margin(6, 0, 0, 0))
			}
		})
		label := fmt.Sprint(n)
		if added {
			label = fmt.Sprintf("%d/%d", a.stats[deck.ID].Learned, a.totals[deck.ID])
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.sub), s.FontFeatures("tnum"), s.NoShrink(true))
	})
	b.OnClick(func() { a.nav.Push("/topic/" + t.id) })
}

// topicPage is a topic opened: what it is, all its words, and the button
// that adds it and starts, or continues it.
func (a *app) topicPage(id string) {
	t, ok := topicByID(id)
	cards := t.cards()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.live(func(p palette) {
			ui.Row().Style(s.Padding(16, pagePad, 0, pagePad), s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				circle(iconBack, "返回", 40, p.fill, p).OnClick(a.nav.Back)
				ui.Box().Style(s.Grow(1))
				if d, added := a.topicDeck(t); ok && added {
					circle(iconDots, "更多", 40, p.fill, p).PopoverMenuButton(func(m *ui.Menu) {
						m.Item("移除这个专题…").OnClick(a.on(func() { a.confirmDelete(d) }))
					})
				}
			})
			if !ok {
				ui.Text("找不到这个专题").Style(s.FontSize(15), s.TextColor(p.sub), s.AlignSelf(s.Center), s.Margin(80, 0, 0, 0))
			}
		})
		if !ok {
			return
		}
		// The first row is the topic's top; the rest its cards.
		rows := make([]int, len(cards)+1)
		for i := range rows {
			rows[i] = i
		}
		ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			a.themed(func(p palette) {
				if i == 0 {
					a.topicHero(p, t, len(cards))
					return
				}
				ui.Column().Children(func() {
					if i > 1 {
						ui.Box().Style(s.Height(1), s.Background(p.line))
					}
					topicWord(p, i-1, cards[i-1])
				})
			})
		}).Style(s.Grow(1), s.Basis(0), s.Padding(0, pagePad, 24, pagePad))
		safe := ui.Current().SafeArea()
		a.live(func(p palette) { a.topicAction(p, t, safe.Get().Bottom) })
	})
}

// topicHero is the top of a topic's page: its tile, title and size.
func (a *app) topicHero(p palette, t topic, n int) {
	ui.Column().Style(s.Padding(14, 0, 10, 0)).Children(func() {
		ui.Box().Style(size(64), s.Radius(20), s.Align(s.Center), s.Justify(s.Center), s.Background(p.card)).Children(func() {
			tinted(t.icon, t.hue, 40)
		})
		ui.Text(t.title).Style(s.FontSize(28), s.FontWeight(700), s.LetterSpacing(-0.6), s.LineHeight(1.2), s.Margin(16, 0, 0, 0))
		ui.Textf("%d 张", n).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.sub), s.FontFeatures("tnum"), s.Margin(4, 0, 0, 0))
	})
}

// topicWord is a card of a topic in its page's list: its number, the
// front in the serif with its hint, and the answer in gray.
func topicWord(p palette, i int, w topicCard) {
	ui.Row().Style(s.Padding(11, 0, 11, 0), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Textf("%02d", i+1).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Width(22), s.FontFeatures("tnum"))
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(w.front).Style(s.Font(serif), s.FontSize(17), s.SingleLine(true), s.Shrink(1))
				if w.hint != "" {
					ui.Text(w.hint).Style(s.FontSize(12.5), s.TextColor(p.sub), s.SingleLine(true), s.Shrink(1))
				}
			})
			back := w.back
			if len(w.forms) > 0 {
				var forms []string
				for _, f := range w.forms {
					forms = append(forms, f[1])
				}
				back = strings.Join(forms, " · ")
			}
			ui.Text(back).Style(s.FontSize(13), s.TextColor(p.subtle), s.SingleLine(true))
		})
	})
}

// topicAction is the bar along the bottom of a topic's page: add and
// start, or how much is left and continue.
func (a *app) topicAction(p palette, t topic, bottom float32) {
	c := ui.Current()
	ui.Column().Style(s.NoShrink(true), s.Padding(12, pagePad, 14+bottom, pagePad), s.Margin(0, 0, -bottom, 0), s.Background(p.bg)).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(1), s.Background(p.line))
		label, note := "开始", ""
		d, added := a.topicDeck(t)
		if added {
			q := a.dues[d.ID]
			label = "继续"
			switch {
			case q.Total() > 0:
				note = fmt.Sprintf("今天 %d 个", q.Total())
			default:
				label = "今天刷完了"
			}
		}
		b := ui.ButtonBase().Style(s.Height(50), s.Radius(25), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.TextColor(p.onSolid),
			respond(p.solid, p.solidHover, 0.98)).Label(label)
		b.Children(func() {
			ui.Icon(iconArrow).Style(size(16))
			ui.Text(label).Style(s.FontSize(15.5), s.FontWeight(650))
			if note != "" {
				ui.Text(note).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(p.onSolid.Alpha(0.6)), s.FontFeatures("tnum"))
			}
		})
		b.OnClick(a.on(func() {
			if added && a.dues[d.ID].Total() == 0 {
				c.Toast("今天这个专题没有要刷的了")
				return
			}
			a.addTopic(t)
		}))
	})
}
