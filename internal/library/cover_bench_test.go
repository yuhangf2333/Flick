package library

import (
	"testing"
	"time"

	"douyin_word/internal/anki"
)

func BenchmarkCover10000(b *testing.B) {
	for _, scenario := range []struct {
		name         string
		field        string
		qfmt         string
		includeMedia bool
	}{
		{"text", "word", "{{Front}}", true},
		{"missing-field-image", `word<img src="missing.png">`, "{{Front}}", true},
		{"missing-template-image", "word", `{{Front}}<img src="missing.png">`, false},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			l, err := Open("")
			if err != nil {
				b.Fatal(err)
			}
			if scenario.includeMedia {
				if err := l.Media().Put("word.ogg", []byte{1}); err != nil {
					b.Fatal(err)
				}
			}
			deck := Deck{ID: 1, Name: "Dictionary"}
			l.Decks = []Deck{deck}
			l.Notetypes = []anki.Notetype{{
				ID:        1,
				Fields:    []anki.Field{{Name: "Front"}},
				Templates: []anki.Template{{QFmt: scenario.qfmt, AFmt: "{{FrontSide}}"}},
			}}
			for i := int64(1); i <= 10000; i++ {
				l.Notes = append(l.Notes, anki.Note{ID: i, NotetypeID: 1, Fields: []string{scenario.field}})
				l.Cards = append(l.Cards, Card{ID: i, NoteID: i, DeckID: deck.ID, Position: i})
			}
			now := time.Now()
			for b.Loop() {
				if got := l.Cover(deck, now); got != "" {
					b.Fatalf("cover = %q, want empty", got)
				}
			}
		})
	}
}
