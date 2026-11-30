// Package library keeps the words the user studies: the decks, notes and
// cards imported from Anki's packages, with their progress, and their
// media. It saves them as JSON in a directory, or keeps them in memory
// where there is no disk to write to, as in browsers.
package library

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"flick/internal/anki"
	"flick/internal/cardview"
)

// State is where a card is in its learning.
type State int

const (
	New State = iota
	Learning
	ReviewState
	Relearning
)

// Deck is a deck of cards.
type Deck struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"` // subdecks' names join their parents' with "::"
	Source   string    `json:"source,omitempty"`
	Imported time.Time `json:"imported"`
}

// Card is a card and its progress.
type Card struct {
	ID     int64 `json:"id"`
	NoteID int64 `json:"nid"`
	DeckID int64 `json:"did"`
	Ord    int   `json:"ord"`

	State     State     `json:"state"`
	Due       time.Time `json:"due,omitzero"`  // next due; zero for new cards
	Position  int64     `json:"pos,omitempty"` // the order of new cards
	Interval  int       `json:"ivl,omitempty"` // days
	Ease      float64   `json:"ease,omitempty"`
	Reps      int       `json:"reps,omitempty"`
	Lapses    int       `json:"lapses,omitempty"`
	Suspended bool      `json:"suspended,omitempty"`
	// Starred marks a card the user wants to find again (生词本).
	Starred bool `json:"starred,omitempty"`
	// Anki's FSRS memory state, for cards that had one.
	Stability  float64 `json:"s,omitempty"`
	Difficulty float64 `json:"d,omitempty"`
	// Step is the zero-based learning or relearning step.
	Step       int       `json:"step,omitempty"`
	LastReview time.Time `json:"last_review,omitzero"`
}

// Library is the user's collection.
type Library struct {
	Version   int             `json:"version"`
	Decks     []Deck          `json:"decks"`
	Notetypes []anki.Notetype `json:"notetypes"`
	Notes     []anki.Note     `json:"notes"`
	Cards     []Card          `json:"cards"`

	dir           string // "" when in memory only
	media         MediaStore
	studyMu       sync.RWMutex // guards library state during study, import and persistence
	settings      map[string]string
	reviews       []reviewEntry
	fit           *Fit
	revision      uint64
	journalSize   int64
	journalTail   int64
	needsSnapshot bool

	mu    sync.Mutex // guards the indexes, built when first needed
	notes map[int64]int
	col   *anki.Collection

	searchMu sync.Mutex
	search   *searchIndex

	// importMu keeps PruneMedia from running while an import copies media.
	importMu sync.Mutex
}

// Persistent reports whether the library is saved to disk.
func (l *Library) Persistent() bool { return l.dir != "" }

// Media returns the store of the library's media files.
func (l *Library) Media() MediaStore { return l.media }

func (l *Library) invalidate() {
	l.mu.Lock()
	l.notes, l.col = nil, nil
	l.mu.Unlock()
	l.searchMu.Lock()
	l.search = nil
	l.searchMu.Unlock()
}

func (l *Library) index() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.notes != nil {
		return
	}
	l.notes = make(map[int64]int, len(l.Notes))
	for i, n := range l.Notes {
		l.notes[n.ID] = i
	}
	col := &anki.Collection{Notetypes: l.Notetypes}
	for _, d := range l.Decks {
		col.Decks = append(col.Decks, anki.Deck{ID: d.ID, Name: d.Name})
	}
	l.col = col
}

// Note returns the note of that id.
func (l *Library) Note(id int64) (anki.Note, bool) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return l.note(id)
}

func (l *Library) note(id int64) (anki.Note, bool) {
	l.index()
	i, ok := l.notes[id]
	if !ok {
		return anki.Note{}, false
	}
	return l.Notes[i], true
}

// DeckStats counts a deck's cards.
type DeckStats struct {
	Total, New, Due, Suspended int
}

// Stats counts the cards of a deck and its subdecks, as of now.
func (l *Library) Stats(deck Deck, now time.Time) DeckStats {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	ids := l.deckAndChildren(deck)
	var s DeckStats
	for _, c := range l.Cards {
		if !ids[c.DeckID] {
			continue
		}
		s.Total++
		switch {
		case c.Suspended:
			s.Suspended++
		case c.State == New:
			s.New++
		case !c.Due.After(now):
			s.Due++
		}
	}
	return s
}

func (l *Library) deckAndChildren(deck Deck) map[int64]bool {
	ids := map[int64]bool{deck.ID: true}
	for _, d := range l.Decks {
		if strings.HasPrefix(d.Name, deck.Name+"::") {
			ids[d.ID] = true
		}
	}
	return ids
}

// CardsOf returns the cards of a deck and its subdecks: those due first,
// by when they were due, then the new ones in their order.
func (l *Library) CardsOf(deck Deck) []Card {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	ids := l.deckAndChildren(deck)
	var out []Card
	for _, c := range l.Cards {
		if ids[c.DeckID] && !c.Suspended {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.State == New) != (b.State == New) {
			return a.State != New
		}
		if a.State == New {
			return a.Position < b.Position
		}
		return a.Due.Before(b.Due)
	})
	return out
}

// Side is one side of a card, ready to draw.
type Side struct {
	Blocks []cardview.Block
	HTML   string
}

// Render renders both sides of a card.
func (l *Library) Render(c Card) (question, answer Side, err error) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return l.render(c)
}

func (l *Library) render(c Card) (question, answer Side, err error) {
	note, ok := l.note(c.NoteID)
	if !ok {
		return Side{}, Side{}, fmt.Errorf("library: card %d has no note", c.ID)
	}
	q, a, _, err := l.col.ReviewSides(note, anki.Card{ID: c.ID, NoteID: c.NoteID, DeckID: c.DeckID, Ord: c.Ord})
	if err != nil {
		return Side{}, Side{}, err
	}
	return Side{Blocks: cardview.Parse(q), HTML: q}, Side{Blocks: cardview.Parse(a), HTML: a}, nil
}

// AnswerOnly drops what an answer repeats of its question: the blocks
// before the rule that templates put after {{FrontSide}}.
func AnswerOnly(blocks []cardview.Block) []cardview.Block {
	for i, b := range blocks {
		if b.Kind == cardview.Rule {
			return blocks[i+1:]
		}
	}
	return blocks
}
