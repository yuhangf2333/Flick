package main

import (
	"fmt"
	"hash/fnv"
	"html"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin_word/internal/anki"
	"douyin_word/internal/library"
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
func (a *app) topicsView(c *ui.Context, p palette) {
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(0, pagePad, 32, pagePad).Children(func() {
			ui.Text(c, "专题").FontSize(34).FontWeight(700).LetterSpacing(-0.8).LineHeight(1.18).Margin(18, 0, 6, 0)
			for i, t := range topics {
				ui.Column(c.Key("t"+t.id)).Margin(12, 0, 0, 0).Transition(rise(i)).Children(func() {
					a.topicTile(c, p, t)
				})
			}
		})
	})
}

// topicTile is a topic: its icon, title and size, a few of its words, and
// how far it is learned once added.
func (a *app) topicTile(c *ui.Context, p palette, t topic) {
	n := len(t.cards())
	deck, added := a.topicDeck(t)
	b := ui.ButtonBase(c.Key("topic-"+t.id)).Radius(24).Padding(18, 18, 18, 18).Gap(14).
		AlignItems(ui.Center).FocusRing(false).Label(t.title)
	respond(b, p.card, p.card.MixOklab(p.ink, 0.04), 0.98)
	b.Children(func() {
		ui.Box(c).Size(52, 52).Radius(16).Center().Background(p.raised).Shrink(0).Children(func() {
			tinted(c, t.icon, t.hue, 32)
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, t.title).FontSize(17).FontWeight(650).LetterSpacing(-0.2).SingleLine()
			ui.Text(c, t.sample(4)).Font(serif).FontSize(14).TextColor(p.subtle).SingleLine()
			if added {
				learned := a.stats[deck.ID].Learned
				progress(c, float64(learned)/float64(max(a.totals[deck.ID], 1)), "已学", p).Margin(6, 0, 0, 0)
			}
		})
		label := fmt.Sprint(n)
		if added {
			label = fmt.Sprintf("%d/%d", a.stats[deck.ID].Learned, a.totals[deck.ID])
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(p.sub).FontFeatures("tnum").Shrink(0)
	})
	if b.Clicked() {
		a.nav.Push("/topic/" + t.id)
	}
}

// topicPage is a topic opened: what it is, all its words, and the button
// that adds it and starts, or continues it.
func (a *app) topicPage(c *ui.Context, p palette, id string) {
	t, ok := topicByID(id)
	cards := t.cards()
	if a.topicOpen != id {
		// Another topic: start at its top, not where the last one was.
		a.topicOpen, a.topicList = id, ui.ListState{}
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(16, pagePad, 0, pagePad).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			if circle(c.Key("topic-back"), iconBack, "返回", 40, p.fill, p).Clicked() {
				a.nav.Back()
			}
			ui.Box(c).Grow(1)
			if d, added := a.topicDeck(t); ok && added {
				circle(c.Key("topic-more"), iconDots, "更多", 40, p.fill, p).PopoverMenuButton(func(m *ui.Menu) {
					if m.Item("移除这个专题…").Chosen() {
						a.confirmDelete(d)
					}
				})
			}
		})
		if !ok {
			ui.Text(c, "找不到这个专题").FontSize(15).TextColor(p.sub).AlignSelf(ui.Center).Margin(80, 0, 0, 0)
			return
		}
		ui.List(c.Key("topic-words"), &a.topicList, len(cards)+1).Grow(1).Basis(0).Padding(0, pagePad, 24, pagePad).
			Rows(func(row ui.ListRow) {
				if row.Index == 0 {
					a.topicHero(c, p, t, len(cards))
					return
				}
				i := row.Index - 1
				ui.Column(c).Children(func() {
					if i > 0 {
						ui.Box(c).Height(1).Background(p.line)
					}
					topicWord(c, p, i, cards[i])
				})
			})
		a.topicAction(c, p, t)
	})
}

// topicHero is the top of a topic's page: its tile, title and size.
func (a *app) topicHero(c *ui.Context, p palette, t topic, n int) {
	ui.Column(c).Padding(14, 0, 10, 0).Children(func() {
		ui.Box(c).Size(64, 64).Radius(20).Center().Background(p.card).Children(func() {
			tinted(c, t.icon, t.hue, 40)
		})
		ui.Text(c, t.title).FontSize(28).FontWeight(700).LetterSpacing(-0.6).LineHeight(1.2).Wrap().Margin(16, 0, 0, 0)
		ui.Textf(c, "%d 张", n).FontSize(13.5).FontWeight(500).TextColor(p.sub).FontFeatures("tnum").Margin(4, 0, 0, 0)
	})
}

// topicWord is a card of a topic in its page's list: its number, the
// front in the serif with its hint, and the answer in gray.
func topicWord(c *ui.Context, p palette, i int, w topicCard) {
	ui.Row(c).Padding(11, 0, 11, 0).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "%02d", i+1).FontSize(12).FontWeight(600).TextColor(p.muted).Width(22).FontFeatures("tnum")
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, w.front).Font(serif).FontSize(17).SingleLine().Shrink(1)
				if w.hint != "" {
					ui.Text(c, w.hint).FontSize(12.5).TextColor(p.sub).SingleLine().Shrink(1)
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
			ui.Text(c, back).FontSize(13).TextColor(p.subtle).SingleLine()
		})
	})
}

// topicAction is the bar along the bottom of a topic's page: add and
// start, or how much is left and continue.
func (a *app) topicAction(c *ui.Context, p palette, t topic) {
	_, _, bottom, _ := c.SafeArea()
	ui.Column(c).Shrink(0).Padding(12, pagePad, 14+bottom, pagePad).Margin(0, 0, -bottom, 0).Background(p.bg).Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(1).Background(p.line)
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
		b := ui.ButtonBase(c.Key("topic-go")).Height(50).Radius(25).Center().Gap(8).TextColor(p.onSolid).Label(label)
		respond(b, p.solid, p.solidHover, 0.98)
		b.Children(func() {
			ui.Icon(c, iconArrow).Size(16, 16)
			ui.Text(c, label).FontSize(15.5).FontWeight(650)
			if note != "" {
				ui.Text(c, note).FontSize(14).FontWeight(500).TextColor(p.onSolid.Alpha(0.6)).FontFeatures("tnum")
			}
		})
		if b.Clicked() {
			if added && a.dues[d.ID].Total() == 0 {
				c.Toast("今天这个专题没有要刷的了")
				return
			}
			a.addTopic(t)
		}
	})
}
