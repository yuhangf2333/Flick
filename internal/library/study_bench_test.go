package library

import (
	"fmt"
	"os"
	"testing"
	"time"

	"douyin_word/internal/anki"
)

func BenchmarkAnswer20000(b *testing.B) {
	for _, snapshot := range []bool{true, false} {
		name := "Answer"
		if snapshot {
			name = "SnapshotSave"
		}
		b.Run(name, func(b *testing.B) {
			l, err := Open(b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			now := time.Date(2024, time.January, 15, 12, 0, 0, 0, time.Local)
			l.Decks = []Deck{{ID: 1, Name: "Portuguese"}}
			l.Notes = make([]anki.Note, 20000)
			l.Cards = make([]Card, len(l.Notes))
			for i := range l.Notes {
				id := int64(i + 1)
				l.Notes[i] = anki.Note{
					ID: id, GUID: fmt.Sprintf("note-%d", id), NotetypeID: 1, Modified: now,
					Fields: []string{
						"palavra", "word, term, expression", "Uma palavra em português.",
						fmt.Sprintf(`<img src="image%d.png">[sound:audio%d.mp3]`, id, id),
					},
				}
				l.Cards[i] = Card{ID: id, NoteID: id, DeckID: 1, Position: id}
			}
			if err := l.Save(); err != nil {
				b.Fatal(err)
			}

			i := 0
			for b.Loop() {
				if snapshot {
					err = l.Save()
				} else {
					err = l.Answer(l.Cards[i%len(l.Cards)].ID, Good, now, time.Second)
				}
				if err != nil {
					b.Fatal(err)
				}
				i++
			}
		})
	}
}

func BenchmarkAnswerAnkiPackage(b *testing.B) {
	path := os.Getenv("ANKI_PACKAGE")
	if path == "" {
		b.Skip("set ANKI_PACKAGE to time answers on an imported deck")
	}
	p, err := anki.OpenFile(path)
	if err != nil {
		b.Fatal(err)
	}
	defer p.Close()
	l, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	result, err := l.Import(p, path)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("imported %d cards and %d media files", result.NewCards, result.Media)
	if err := l.Save(); err != nil {
		b.Fatal(err)
	}
	var ids []int64
	for _, c := range l.Cards {
		if !c.Suspended {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		b.Fatal("no cards to answer")
	}
	now := time.Now()
	i := 0
	for b.Loop() {
		if err := l.Answer(ids[i%len(ids)], Good, now, time.Second); err != nil {
			b.Fatal(err)
		}
		i++
	}
}
