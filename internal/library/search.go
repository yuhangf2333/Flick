package library

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"douyin_word/internal/cardview"
	"golang.org/x/text/unicode/norm"
)

// Filter chooses cards by where they are.
type Filter int

const (
	AllCards       Filter = iota
	NewCards              // NewCards includes new cards that are not suspended.
	LearningCards         // LearningCards includes active learning, relearning, and reviews under 21 days.
	MatureCards           // MatureCards includes active reviews with intervals of at least 21 days.
	StarredCards          // StarredCards includes starred cards in any state.
	SuspendedCards        // SuspendedCards includes suspended cards.
)

// Query is what Search looks for.
type Query struct {
	// Deck limits the search to a deck and its subdecks. A nil deck searches all.
	Deck *Deck
	// Text matches the front or back, ignoring case, accents and surrounding spaces.
	Text   string
	Filter Filter
	// Limit caps the results. Zero means no limit.
	Limit int
}

// Entry is a card as the word list shows it.
type Entry struct {
	Card Card
	// Deck is the full name of the card's deck.
	Deck string
	// Front and Back join the paragraphs from the question and AnswerOnly,
	// respectively, with " · " and are capped at 120 runes each.
	Front, Back string
}

type searchText struct {
	front, back             string
	foldedFront, foldedBack string
}

type searchIndex struct {
	order []int
	text  map[int64]searchText
	decks map[int64]string
}

// Search returns cards whose front or back contains the query, with front
// prefixes first. Each group follows deck order, then note and template order.
func (l *Library) Search(q Query) []Entry {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()

	var ids map[int64]bool
	if q.Deck != nil {
		ids = l.deckAndChildren(*q.Deck)
	}
	text := foldSearchText(q.Text)
	index := l.textIndex()
	var entries []Entry
	for _, prefixes := range [...]bool{true, false} {
		for _, i := range index.order {
			c := &l.Cards[i]
			if (ids != nil && !ids[c.DeckID]) || !q.Filter.matches(c) {
				continue
			}
			side := index.text[c.ID]
			prefix := strings.HasPrefix(side.foldedFront, text)
			if prefix != prefixes || (!prefix && !strings.Contains(side.foldedFront, text) && !strings.Contains(side.foldedBack, text)) {
				continue
			}
			entries = append(entries, Entry{Card: *c, Deck: index.decks[c.DeckID], Front: side.front, Back: side.back})
			if len(entries) == q.Limit {
				return entries
			}
		}
		if text == "" {
			break
		}
	}
	return entries
}

func (f Filter) matches(c *Card) bool {
	switch f {
	case AllCards:
		return true
	case NewCards:
		return !c.Suspended && c.State == New
	case LearningCards:
		return !c.Suspended && (c.State == Learning || c.State == Relearning || (c.State == ReviewState && c.Interval < 21))
	case MatureCards:
		return !c.Suspended && c.State == ReviewState && c.Interval >= 21
	case StarredCards:
		return c.Starred
	case SuspendedCards:
		return c.Suspended
	}
	return false
}

func (l *Library) textIndex() *searchIndex {
	l.searchMu.Lock()
	defer l.searchMu.Unlock()
	if l.search != nil {
		return l.search
	}

	index := &searchIndex{
		order: make([]int, len(l.Cards)),
		text:  make(map[int64]searchText, len(l.Cards)),
		decks: make(map[int64]string, len(l.Decks)),
	}
	deckOrder := make(map[int64]int, len(l.Decks))
	// Unknown deck IDs sort after the listed decks.
	for i, d := range l.Decks {
		deckOrder[d.ID] = i - len(l.Decks)
		index.decks[d.ID] = d.Name
	}
	for i, c := range l.Cards {
		index.order[i] = i
		question, answer, err := l.render(c)
		if err != nil {
			continue
		}
		front, back := cardText(question.Blocks), cardText(AnswerOnly(answer.Blocks))
		index.text[c.ID] = searchText{
			front:       cardExcerpt(front),
			back:        cardExcerpt(back),
			foldedFront: foldSearchText(front),
			foldedBack:  foldSearchText(back),
		}
	}
	slices.SortStableFunc(index.order, func(i, j int) int {
		a, b := &l.Cards[i], &l.Cards[j]
		if order := cmp.Compare(deckOrder[a.DeckID], deckOrder[b.DeckID]); order != 0 {
			return order
		}
		if order := cmp.Compare(a.NoteID, b.NoteID); order != 0 {
			return order
		}
		return cmp.Compare(a.Ord, b.Ord)
	})
	l.search = index
	return index
}

func (l *Library) deckName(id int64) string {
	for _, deck := range l.Decks {
		if deck.ID == id {
			return deck.Name
		}
	}
	return ""
}

func entryText(question, answer Side) (front, back string) {
	return cardExcerpt(cardText(question.Blocks)), cardExcerpt(cardText(AnswerOnly(answer.Blocks)))
}

func cardText(blocks []cardview.Block) string {
	return strings.TrimSpace(strings.ReplaceAll(cardview.PlainText(blocks), "\n", " · "))
}

func cardExcerpt(text string) string {
	const maxRunes = 120
	count := 0
	for i := range text {
		if count == maxRunes {
			return text[:i]
		}
		count++
	}
	return text
}

func foldSearchText(text string) string {
	text = norm.NFD.String(strings.TrimSpace(text))
	text = strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		return r
	}, text)
	return strings.ToLower(text)
}
