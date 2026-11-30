package anki

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"douyin_word/internal/sqlitefile"
)

// Collection is what an Anki collection holds that a reviewer needs: its
// decks, note types, notes and cards with their scheduling.
type Collection struct {
	// Created is the collection's creation, at the start of its day: the
	// due dates of review cards count days from it.
	Created       time.Time
	SchemaVersion int

	Decks     []Deck
	Notetypes []Notetype
	Notes     []Note
	Cards     []Card
}

// Deck is a deck. Names of subdecks join their parents' with "::".
type Deck struct {
	ID       int64
	Name     string
	Filtered bool
}

// NotetypeKind tells normal note types from cloze ones.
type NotetypeKind int

const (
	KindNormal NotetypeKind = 0
	KindCloze  NotetypeKind = 1
)

// Notetype is a note type: its fields and the templates of its cards.
type Notetype struct {
	ID        int64
	Name      string
	Kind      NotetypeKind
	CSS       string
	SortField int
	Fields    []Field
	Templates []Template
}

// Field is a field of a note type.
type Field struct {
	Name string
	Ord  int
}

// Template is the template of one kind of card of a note type.
type Template struct {
	Name string
	Ord  int
	QFmt string // the question side
	AFmt string // the answer side
}

// Note is a note: the values of its note type's fields, in their order.
type Note struct {
	ID         int64
	GUID       string
	NotetypeID int64
	Fields     []string
	Tags       []string
	Modified   time.Time
}

// CardType is what a card is in its learning.
type CardType int

const (
	CardNew        CardType = 0
	CardLearning   CardType = 1
	CardReview     CardType = 2
	CardRelearning CardType = 3
)

// Queue is where a card waits to be shown.
type Queue int

const (
	QueueUserBuried  Queue = -3
	QueueSchedBuried Queue = -2
	QueueSuspended   Queue = -1
	QueueNew         Queue = 0
	QueueLearning    Queue = 1 // due is a Unix time in seconds
	QueueReview      Queue = 2 // due counts days from the collection's creation
	QueueDayLearning Queue = 3 // due counts days, as reviews
	QueuePreview     Queue = 4
)

// Card is a card of a note, with Anki's scheduling as it was exported.
type Card struct {
	ID       int64
	NoteID   int64
	DeckID   int64 // the home deck, also for cards that were in a filtered deck
	Ord      int   // the template, or the cloze number less one
	Modified time.Time

	Type     CardType
	Queue    Queue
	Due      int64 // see Queue
	Interval int   // days, for review cards; negative seconds in learning (v1 scheduler)
	Factor   int   // ease, in permille
	Reps     int
	Lapses   int
	Left     int
	Flags    int
	// Data is the card's JSON data: the FSRS memory state ("s", "d") and
	// the last review ("lrt") in newer versions.
	Data string
}

// DueAt returns when a card that has been studied is next due, or false
// for new cards.
func (c *Collection) DueAt(card Card) (time.Time, bool) {
	q := card.Queue
	if q < 0 { // suspended or buried: what it was before
		switch card.Type {
		case CardReview, CardRelearning:
			q = QueueReview
		case CardLearning:
			q = QueueLearning
		default:
			q = QueueNew
		}
	}
	switch q {
	case QueueLearning, QueuePreview:
		if card.Due > 1e9 { // a timestamp
			return time.Unix(card.Due, 0), true
		}
		return c.Created.AddDate(0, 0, int(card.Due)), true
	case QueueReview, QueueDayLearning:
		return c.Created.AddDate(0, 0, int(card.Due)), true
	}
	return time.Time{}, false
}

// readCollection reads a collection of schema 11 (models and decks as JSON
// in the col table) or of schema 15 and later (their own tables).
func readCollection(db *sqlitefile.DB) (*Collection, error) {
	col := &Collection{}
	colTbl, err := db.Table("col")
	if err != nil {
		return nil, err
	}
	var modelsJSON, decksJSON string
	err = colTbl.Scan(func(r sqlitefile.Row) error {
		col.Created = time.Unix(r.Int("crt"), 0)
		col.SchemaVersion = int(r.Int("ver"))
		modelsJSON = r.String("models")
		decksJSON = r.String("decks")
		return nil
	})
	if err != nil {
		return nil, err
	}

	if db.HasTable("notetypes") {
		if err := readNotetypes(db, col); err != nil {
			return nil, err
		}
		if err := readDecks(db, col); err != nil {
			return nil, err
		}
	} else {
		if err := parseLegacyModels(modelsJSON, col); err != nil {
			return nil, err
		}
		if err := parseLegacyDecks(decksJSON, col); err != nil {
			return nil, err
		}
	}
	if err := readNotes(db, col); err != nil {
		return nil, err
	}
	if err := readCards(db, col); err != nil {
		return nil, err
	}
	return col, nil
}

func readNotetypes(db *sqlitefile.DB, col *Collection) error {
	byID := map[int64]*Notetype{}
	var order []int64
	tbl, err := db.Table("notetypes")
	if err != nil {
		return err
	}
	err = tbl.Scan(func(r sqlitefile.Row) error {
		nt := &Notetype{ID: r.Int("id"), Name: r.String("name")}
		// Notetype.Config: kind = 1, sort_field_idx = 2, css = 3.
		err := protoFields(r.Bytes("config"), func(f protoField) error {
			switch f.num {
			case 1:
				nt.Kind = NotetypeKind(f.value)
			case 2:
				nt.SortField = int(f.value)
			case 3:
				nt.CSS = string(f.bytes)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("anki: notetype %d: %w", nt.ID, err)
		}
		byID[nt.ID] = nt
		order = append(order, nt.ID)
		return nil
	})
	if err != nil {
		return err
	}

	fields, err := db.Table("fields")
	if err != nil {
		return err
	}
	err = fields.Scan(func(r sqlitefile.Row) error {
		if nt := byID[r.Int("ntid")]; nt != nil {
			nt.Fields = append(nt.Fields, Field{Name: r.String("name"), Ord: int(r.Int("ord"))})
		}
		return nil
	})
	if err != nil {
		return err
	}

	templates, err := db.Table("templates")
	if err != nil {
		return err
	}
	err = templates.Scan(func(r sqlitefile.Row) error {
		nt := byID[r.Int("ntid")]
		if nt == nil {
			return nil
		}
		t := Template{Name: r.String("name"), Ord: int(r.Int("ord"))}
		// CardTemplate.Config: q_format = 1, a_format = 2.
		err := protoFields(r.Bytes("config"), func(f protoField) error {
			switch f.num {
			case 1:
				t.QFmt = string(f.bytes)
			case 2:
				t.AFmt = string(f.bytes)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("anki: template %q of notetype %d: %w", t.Name, nt.ID, err)
		}
		nt.Templates = append(nt.Templates, t)
		return nil
	})
	if err != nil {
		return err
	}

	for _, id := range order {
		nt := byID[id]
		sort.Slice(nt.Fields, func(i, j int) bool { return nt.Fields[i].Ord < nt.Fields[j].Ord })
		sort.Slice(nt.Templates, func(i, j int) bool { return nt.Templates[i].Ord < nt.Templates[j].Ord })
		col.Notetypes = append(col.Notetypes, *nt)
	}
	return nil
}

func readDecks(db *sqlitefile.DB, col *Collection) error {
	tbl, err := db.Table("decks")
	if err != nil {
		return err
	}
	return tbl.Scan(func(r sqlitefile.Row) error {
		d := Deck{ID: r.Int("id"), Name: strings.ReplaceAll(r.String("name"), "\x1f", "::")}
		// DeckKindContainer: normal = 1, filtered = 2.
		_ = protoFields(r.Bytes("kind"), func(f protoField) error {
			if f.num == 2 {
				d.Filtered = true
			}
			return nil
		})
		col.Decks = append(col.Decks, d)
		return nil
	})
}

// flexInt decodes a JSON number or a string holding one: legacy
// collections wrote ids both ways.
type flexInt int64

func (n *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*n = flexInt(v)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*n = flexInt(f)
	return nil
}

func parseLegacyModels(s string, col *Collection) error {
	var models map[string]struct {
		ID    flexInt `json:"id"`
		Name  string  `json:"name"`
		Type  flexInt `json:"type"`
		CSS   string  `json:"css"`
		Sortf flexInt `json:"sortf"`
		Flds  []struct {
			Name string  `json:"name"`
			Ord  flexInt `json:"ord"`
		} `json:"flds"`
		Tmpls []struct {
			Name string  `json:"name"`
			Ord  flexInt `json:"ord"`
			Qfmt string  `json:"qfmt"`
			Afmt string  `json:"afmt"`
		} `json:"tmpls"`
	}
	if err := json.Unmarshal([]byte(s), &models); err != nil {
		return fmt.Errorf("anki: reading note types: %w", err)
	}
	for key, m := range models {
		nt := Notetype{ID: int64(m.ID), Name: m.Name, Kind: NotetypeKind(m.Type), CSS: m.CSS, SortField: int(m.Sortf)}
		if nt.ID == 0 {
			nt.ID, _ = strconv.ParseInt(key, 10, 64)
		}
		for i, f := range m.Flds {
			nt.Fields = append(nt.Fields, Field{Name: f.Name, Ord: i})
		}
		for i, t := range m.Tmpls {
			nt.Templates = append(nt.Templates, Template{Name: t.Name, Ord: i, QFmt: t.Qfmt, AFmt: t.Afmt})
		}
		col.Notetypes = append(col.Notetypes, nt)
	}
	sort.Slice(col.Notetypes, func(i, j int) bool { return col.Notetypes[i].ID < col.Notetypes[j].ID })
	return nil
}

func parseLegacyDecks(s string, col *Collection) error {
	var decks map[string]struct {
		ID   flexInt `json:"id"`
		Name string  `json:"name"`
		Dyn  flexInt `json:"dyn"`
	}
	if err := json.Unmarshal([]byte(s), &decks); err != nil {
		return fmt.Errorf("anki: reading decks: %w", err)
	}
	for key, d := range decks {
		id := int64(d.ID)
		if id == 0 {
			id, _ = strconv.ParseInt(key, 10, 64)
		}
		col.Decks = append(col.Decks, Deck{ID: id, Name: d.Name, Filtered: d.Dyn != 0})
	}
	sort.Slice(col.Decks, func(i, j int) bool { return col.Decks[i].ID < col.Decks[j].ID })
	return nil
}

func readNotes(db *sqlitefile.DB, col *Collection) error {
	tbl, err := db.Table("notes")
	if err != nil {
		return err
	}
	return tbl.Scan(func(r sqlitefile.Row) error {
		col.Notes = append(col.Notes, Note{
			ID:         r.Int("id"),
			GUID:       r.String("guid"),
			NotetypeID: r.Int("mid"),
			Fields:     strings.Split(r.String("flds"), "\x1f"),
			Tags:       strings.Fields(r.String("tags")),
			Modified:   time.Unix(r.Int("mod"), 0),
		})
		return nil
	})
}

func readCards(db *sqlitefile.DB, col *Collection) error {
	tbl, err := db.Table("cards")
	if err != nil {
		return err
	}
	return tbl.Scan(func(r sqlitefile.Row) error {
		c := Card{
			ID:       r.Int("id"),
			NoteID:   r.Int("nid"),
			DeckID:   r.Int("did"),
			Ord:      int(r.Int("ord")),
			Modified: time.Unix(r.Int("mod"), 0),
			Type:     CardType(r.Int("type")),
			Queue:    Queue(r.Int("queue")),
			Due:      r.Int("due"),
			Interval: int(r.Int("ivl")),
			Factor:   int(r.Int("factor")),
			Reps:     int(r.Int("reps")),
			Lapses:   int(r.Int("lapses")),
			Left:     int(r.Int("left")),
			Flags:    int(r.Int("flags")),
			Data:     r.String("data"),
		}
		// A card in a filtered deck goes back to its home deck, and to
		// when it was due there.
		if odid := r.Int("odid"); odid != 0 {
			c.DeckID = odid
			if odue := r.Int("odue"); odue != 0 {
				c.Due = odue
			}
		}
		col.Cards = append(col.Cards, c)
		return nil
	})
}

// Notetype returns the note type of that id, or nil.
func (c *Collection) Notetype(id int64) *Notetype {
	for i := range c.Notetypes {
		if c.Notetypes[i].ID == id {
			return &c.Notetypes[i]
		}
	}
	return nil
}

// Deck returns the deck of that id, or nil.
func (c *Collection) Deck(id int64) *Deck {
	for i := range c.Decks {
		if c.Decks[i].ID == id {
			return &c.Decks[i]
		}
	}
	return nil
}
