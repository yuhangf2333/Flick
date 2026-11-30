package library

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"flick/internal/anki"
)

// ImportResult says what an import changed.
type ImportResult struct {
	Decks        []string // the decks that received cards
	NewNotes     int
	UpdatedNotes int // notes already in the library, whose fields the package updated
	NewCards     int
	KeptCards    int // cards already in the library, whose progress stays
	Media        int // media files written
	MediaErrors  int
}

// Import adds a package's notes and cards to the library, with their
// progress in Anki, and copies its media. A note already imported (the
// same GUID, as Anki matches them) takes the package's fields, but its
// cards keep their stars and the progress made here. Save writes the result.
func (l *Library) Import(p *anki.Package, source string) (ImportResult, error) {
	return l.ImportProgress(p, source, nil)
}

// ImportProgress is Import, calling progress (when not nil) from the
// importing goroutine as it goes, with done of total steps; never while
// holding the library's lock.
func (l *Library) ImportProgress(p *anki.Package, source string, progress func(done, total int)) (ImportResult, error) {
	l.importMu.Lock()
	defer l.importMu.Unlock()
	var res ImportResult
	now := time.Now()
	mediaCount := len(p.Media)
	total := mediaCount + 1
	const mediaUpdates = 199 // Reserve one callback for the completed merge.
	stride := (mediaCount + mediaUpdates - 1) / mediaUpdates

	// Copy media before making the imported cards available for study.
	for i, m := range p.Media {
		if !l.media.Has(m.Name, m.Size) {
			data, err := p.ReadMedia(m)
			if err == nil {
				err = l.media.Put(m.Name, data)
			}
			if err != nil {
				res.MediaErrors++
			} else {
				res.Media++
			}
		}
		done := i + 1
		if progress != nil && (done == mediaCount || done%stride == 0) {
			progress(done, total)
		}
	}

	l.mergeImport(p, source, now, &res)
	if progress != nil {
		progress(total, total)
	}
	if res.MediaErrors > 0 && res.Media == 0 && mediaCount > 0 {
		return res, fmt.Errorf("library: no media could be copied")
	}
	return res, nil
}

func (l *Library) mergeImport(p *anki.Package, source string, now time.Time, res *ImportResult) {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	l.needsSnapshot = true
	defer l.invalidate()

	// Note types: the package's replace those of the same id.
	for _, nt := range p.Notetypes {
		replaced := false
		for i := range l.Notetypes {
			if l.Notetypes[i].ID == nt.ID {
				l.Notetypes[i], replaced = nt, true
			}
		}
		if !replaced {
			l.Notetypes = append(l.Notetypes, nt)
		}
	}

	// Decks: only those with cards, matched by name.
	used := map[int64]bool{}
	for _, c := range p.Cards {
		used[c.DeckID] = true
	}
	deckIDs := map[int64]int64{}
	for _, d := range p.Decks {
		if !used[d.ID] {
			continue
		}
		id := l.deckID(d)
		if id == 0 {
			id = d.ID
			if l.hasDeckID(id) {
				id = newID(func(id int64) bool { return l.hasDeckID(id) })
			}
			l.Decks = append(l.Decks, Deck{ID: id, Name: d.Name, Source: filepath.Base(source), Imported: now})
		}
		deckIDs[d.ID] = id
		res.Decks = append(res.Decks, d.Name)
	}

	// Notes: matched by GUID.
	byGUID := map[string]int{}
	noteIDs := map[int64]bool{}
	for i, n := range l.Notes {
		byGUID[n.GUID] = i
		noteIDs[n.ID] = true
	}
	noteMap := map[int64]int64{}
	for _, n := range p.Notes {
		if i, ok := byGUID[n.GUID]; ok {
			existing := l.Notes[i]
			noteMap[n.ID] = existing.ID
			n.ID = existing.ID
			l.Notes[i] = n
			res.UpdatedNotes++
			continue
		}
		old := n.ID
		if noteIDs[n.ID] {
			n.ID = newID(func(id int64) bool { return noteIDs[id] })
		}
		noteIDs[n.ID] = true
		noteMap[old] = n.ID
		byGUID[n.GUID] = len(l.Notes)
		l.Notes = append(l.Notes, n)
		res.NewNotes++
	}

	// Cards: matched by note and template.
	type key struct {
		note int64
		ord  int
	}
	have := map[key]bool{}
	cardIDs := map[int64]bool{}
	for _, c := range l.Cards {
		have[key{c.NoteID, c.Ord}] = true
		cardIDs[c.ID] = true
	}
	for _, c := range p.Cards {
		nid, ok := noteMap[c.NoteID]
		if !ok {
			continue
		}
		if have[key{nid, c.Ord}] {
			res.KeptCards++
			continue
		}
		card := convertCard(p.Collection, c)
		card.NoteID = nid
		card.DeckID = deckIDs[c.DeckID]
		if cardIDs[card.ID] {
			card.ID = newID(func(id int64) bool { return cardIDs[id] })
		}
		cardIDs[card.ID] = true
		have[key{nid, c.Ord}] = true
		l.Cards = append(l.Cards, card)
		res.NewCards++
	}
}

func (l *Library) deckID(d anki.Deck) int64 {
	for _, have := range l.Decks {
		if have.Name == d.Name {
			return have.ID
		}
	}
	return 0
}

func (l *Library) hasDeckID(id int64) bool {
	for _, d := range l.Decks {
		if d.ID == id {
			return true
		}
	}
	return false
}

// newID returns an id in Anki's manner, the time in milliseconds, that
// taken does not report taken.
func newID(taken func(int64) bool) int64 {
	id := time.Now().UnixMilli()
	for taken(id) {
		id++
	}
	return id
}

// convertCard turns Anki's scheduling, whose dates count days from the
// collection's creation, into dates of the calendar.
func convertCard(col *anki.Collection, c anki.Card) Card {
	card := Card{
		ID:        c.ID,
		Ord:       c.Ord,
		Reps:      c.Reps,
		Lapses:    c.Lapses,
		Suspended: c.Queue == anki.QueueSuspended,
	}
	switch c.Type {
	case anki.CardLearning:
		card.State = Learning
		if c.Left%1000 == 1 {
			card.Step = 1
		}
	case anki.CardReview:
		card.State = ReviewState
	case anki.CardRelearning:
		card.State = Relearning
	default:
		card.State = New
	}
	if card.State == New {
		card.Position = c.Due
	} else {
		if due, ok := col.DueAt(c); ok {
			card.Due = due
		}
		if c.Interval > 0 {
			card.Interval = c.Interval
		}
		if c.Factor > 0 {
			card.Ease = float64(c.Factor) / 1000
		}
	}
	if c.Data != "" {
		var data struct {
			S    float64         `json:"s"`
			D    float64         `json:"d"`
			Last json.RawMessage `json:"lrt"`
		}
		if json.Unmarshal([]byte(c.Data), &data) == nil {
			card.Stability, card.Difficulty = data.S, data.D
			var timestamp int64
			if json.Unmarshal(data.Last, &timestamp) == nil && timestamp > 0 {
				card.LastReview = time.Unix(timestamp, 0)
			}
		}
	}
	if card.LastReview.IsZero() && (card.State == Learning || card.State == Relearning) {
		card.LastReview = c.Modified
	}
	return card
}
