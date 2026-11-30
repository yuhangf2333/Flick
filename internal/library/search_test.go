package library

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"douyin_word/internal/anki"
)

func searchNotetype() anki.Notetype {
	return anki.Notetype{
		ID:     1,
		Fields: []anki.Field{{Name: "Front"}, {Name: "Back", Ord: 1}},
		Templates: []anki.Template{
			{QFmt: "{{Front}}", AFmt: "{{FrontSide}}<hr>{{Back}}"},
			{Ord: 1, QFmt: "{{Front}}", AFmt: "{{FrontSide}}<hr>{{Back}}"},
		},
	}
}

func TestSearchMatchesAndFilters(t *testing.T) {
	l := openStudyLibrary(t, "")
	l.Decks = []Deck{{ID: 2, Name: "Words::Subdeck"}, {ID: 1, Name: "Words"}, {ID: 3, Name: "Other"}}
	l.Notetypes = []anki.Notetype{searchNotetype()}
	l.Notes = []anki.Note{
		{ID: 11, NotetypeID: 1, Fields: []string{"<b>cabe</b>ça alta<br>Português<img src=picture.png>", "Head<br>Noun[sound:voice.mp3]"}},
		{ID: 8, NotetypeID: 1, Fields: []string{"Cabeça baixa", "Head"}},
		{ID: 6, NotetypeID: 1, Fields: []string{"Uma cabeça", "A head"}},
		{ID: 2, NotetypeID: 1, Fields: []string{"Head", "Cabec\u0327a"}},
		{ID: 3, NotetypeID: 1, Fields: []string{"Nose", "Cabeça"}},
		{ID: 12, NotetypeID: 1, Fields: []string{"Finger", strings.Repeat("é", 120) + "fingertip"}},
	}
	l.Cards = []Card{
		{ID: 30, NoteID: 11, DeckID: 2, Ord: 1, State: Learning},
		{ID: 20, NoteID: 8, DeckID: 1},
		{ID: 40, NoteID: 2, DeckID: 3, State: ReviewState, Interval: 21},
		{ID: 31, NoteID: 11, DeckID: 2, State: Relearning},
		{ID: 60, NoteID: 3, DeckID: 1, State: ReviewState, Interval: 21, Starred: true, Suspended: true},
		{ID: 50, NoteID: 12, DeckID: 3, Starred: true},
		{ID: 10, NoteID: 6, DeckID: 2, State: ReviewState, Interval: 20},
	}
	deck := studyDeck(t, l, "Words")
	tests := []struct {
		name string
		q    Query
		ids  []int64
	}{
		{"all", Query{}, []int64{10, 31, 30, 60, 20, 40, 50}},
		{"text", Query{Text: "  CABECA  "}, []int64{31, 30, 20, 10, 60, 40}},
		{"limit", Query{Text: "cabeça", Limit: 4}, []int64{31, 30, 20, 10}},
		{"deck", Query{Deck: &deck}, []int64{10, 31, 30, 60, 20}},
		{"new", Query{Filter: NewCards}, []int64{20, 50}},
		{"learning", Query{Filter: LearningCards}, []int64{10, 31, 30}},
		{"mature", Query{Filter: MatureCards}, []int64{40}},
		{"starred", Query{Filter: StarredCards}, []int64{60, 50}},
		{"suspended", Query{Filter: SuspendedCards}, []int64{60}},
		{"media omitted", Query{Text: "picture.png"}, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var ids []int64
			for _, entry := range l.Search(test.q) {
				ids = append(ids, entry.Card.ID)
			}
			if !slices.Equal(ids, test.ids) {
				t.Fatalf("search card IDs = %v, want %v", ids, test.ids)
			}
		})
	}
	got := l.Search(Query{Text: "cabeça", Limit: 1})
	if len(got) != 1 || got[0].Deck != "Words::Subdeck" || got[0].Front != "cabeça alta · Português" || got[0].Back != "Head · Noun" {
		t.Fatalf("search entry = %+v", got)
	}
	got = l.Search(Query{Text: "fingertip"})
	if len(got) != 1 || got[0].Card.ID != 50 || utf8.RuneCountInString(got[0].Back) != 120 || !utf8.ValidString(got[0].Back) {
		t.Fatalf("search entry for a term after the excerpt = %+v", got)
	}
}

func TestSearchRefreshesAfterImportAndDeletion(t *testing.T) {
	l := importStudyFixture(t, "")
	deck := studyDeck(t, l, "英语::四级")
	apple := *studyFixtureCard(t, l, "apple", 0)
	find := func(text string) []Entry {
		return l.Search(Query{Text: text, Deck: &deck})
	}
	got := find("APPLE")
	if len(got) == 0 || got[0].Card.ID != apple.ID {
		t.Fatalf("search for original card = %+v", got)
	}
	p, err := anki.OpenFile(studyFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for i := range p.Notes {
		if p.Notes[i].ID == apple.NoteID {
			p.Notes[i].Fields[0] = "Maçã"
			break
		}
	}
	if _, err := l.Import(p, studyFixture); err != nil {
		t.Fatal(err)
	}
	got = find(" MACA ")
	if len(got) == 0 || got[0].Card.ID != apple.ID || got[0].Front != "Maçã" {
		t.Fatalf("search after updating a note = %+v", got)
	}
	if err := l.DeleteDeck(deck.ID); err != nil {
		t.Fatal(err)
	}
	if got := find("maca"); len(got) != 0 {
		t.Fatalf("search after deleting a deck = %+v", got)
	}
}

func BenchmarkSearch10000(b *testing.B) {
	l := &Library{Decks: []Deck{{ID: 1}}, Notetypes: []anki.Notetype{searchNotetype()}}
	for i := int64(1); i <= 10_000; i++ {
		l.Notes = append(l.Notes, anki.Note{ID: i, NotetypeID: 1, Fields: []string{fmt.Sprintf("word %d", i), "definition"}})
		l.Cards = append(l.Cards, Card{ID: i, NoteID: i, DeckID: 1})
	}
	q := Query{Text: "definition"}
	l.Search(q)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := l.Search(q); len(got) != len(l.Cards) {
			b.Fatalf("search returned %d cards, want %d", len(got), len(l.Cards))
		}
	}
}
