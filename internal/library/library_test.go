package library

import (
	"strings"
	"testing"
	"time"

	"douyin_word/internal/anki"
	"douyin_word/internal/cardview"
)

func importSample(t *testing.T, l *Library, file string) ImportResult {
	t.Helper()
	p, err := anki.OpenFile(file)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	res, err := l.Import(p, file)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestImportSaveReload(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	res := importSample(t, l, "../anki/testdata/sample.apkg")
	if res.NewNotes != 306 || res.NewCards != 308 || res.Media != 2 || res.KeptCards != 0 {
		t.Fatalf("first import: %+v", res)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}

	l2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(l2.Cards) != 308 || len(l2.Notes) != 306 || len(l2.Decks) != 2 {
		t.Fatalf("reloaded %d cards, %d notes, %d decks", len(l2.Cards), len(l2.Notes), len(l2.Decks))
	}
	// The legacy package holds the same notes: nothing new, progress kept.
	res = importSample(t, l2, "../anki/testdata/sample-legacy.apkg")
	if res.NewNotes != 0 || res.UpdatedNotes != 306 || res.NewCards != 0 || res.KeptCards != 308 || res.Media != 0 {
		t.Fatalf("second import: %+v", res)
	}
	if len(l2.Cards) != 308 {
		t.Fatalf("%d cards after importing again", len(l2.Cards))
	}

	var en Deck
	for _, d := range l2.Decks {
		if d.Name == "英语::四级" {
			en = d
		}
	}
	cards := l2.CardsOf(en)
	if cards[0].State != ReviewState {
		t.Errorf("the card studied should come first, got %+v", cards[0])
	}
	// The package stores an absolute due date for the review card.
	due := cards[0].Due
	st := l2.Stats(en, due.Add(-time.Second))
	if st.Total != 307 || st.Suspended != 1 || st.Due != 0 || st.New != 305 {
		t.Errorf("stats %+v", st)
	}
	if st := l2.Stats(en, due); st.Due != 1 {
		t.Errorf("stats when the card is due %+v", st)
	}

	q, a, err := l2.Render(cards[0])
	if err != nil {
		t.Fatal(err)
	}
	if cardview.PlainText(q.Blocks) != "apple" {
		t.Errorf("question %q", cardview.PlainText(q.Blocks))
	}
	ans := AnswerOnly(a.Blocks)
	if !strings.Contains(cardview.PlainText(ans), "苹果") || ans[len(ans)-1].Kind != cardview.Sound {
		t.Errorf("answer %+v", ans)
	}
	if data, err := l2.Media().Get("apple.png"); err != nil || !strings.HasPrefix(string(data), "\x89PNG") {
		t.Errorf("media: %v", err)
	}
}

func TestTypedAnswer(t *testing.T) {
	l, _ := Open("")
	importSample(t, l, "../anki/testdata/sample.apkg")
	for _, c := range l.Cards {
		n, _ := l.Note(c.NoteID)
		if n.Fields[0] != "capital of France" {
			continue
		}
		q, a, err := l.Render(c)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(q.HTML, "[[type:") || cardview.PlainText(q.Blocks) != "capital of France" {
			t.Errorf("question %q", q.HTML)
		}
		if got := cardview.PlainText(AnswerOnly(a.Blocks)); got != "Paris" {
			t.Errorf("answer %q", got)
		}
		return
	}
	t.Fatal("no typing card")
}

func TestConvertCardStudyProgress(t *testing.T) {
	created := time.Date(2024, time.January, 1, 4, 0, 0, 0, time.UTC)
	col := &anki.Collection{Created: created}
	last := time.Unix(1704110400, 0)
	review := convertCard(col, anki.Card{
		Type: anki.CardReview, Queue: anki.QueueReview, Due: 5, Interval: 3, Factor: 2300,
		Data: `{"s":3.2,"d":4.1,"lrt":1704110400}`,
	})
	if review.State != ReviewState || !review.Due.Equal(created.AddDate(0, 0, 5)) ||
		review.Interval != 3 || review.Ease != 2.3 || review.Stability != 3.2 ||
		review.Difficulty != 4.1 || !review.LastReview.Equal(last) {
		t.Fatalf("imported review progress = %+v", review)
	}
	learning := convertCard(col, anki.Card{
		Type: anki.CardLearning, Queue: anki.QueueLearning, Left: 1001,
		Due: last.Add(10 * time.Minute).Unix(), Modified: last,
	})
	if learning.State != Learning || learning.Step != 1 ||
		!learning.Due.Equal(last.Add(10*time.Minute)) || !learning.LastReview.Equal(last) {
		t.Fatalf("imported learning progress = %+v", learning)
	}
}

func TestAnswerSavesNewImportToExistingLibrary(t *testing.T) {
	dir := t.TempDir()
	l := openStudyLibrary(t, dir)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	importSample(t, l, studyFixture)
	deck := studyDeck(t, l, "日语")
	now := studyTime(15, 12, 0)
	card := requireStudyCard(t, l, deck, now).Card
	answerStudyCard(t, l, card.ID, Good, now)

	l = openStudyLibrary(t, dir)
	learn := requireStudyCard(t, l, deck, now).Card
	if learn.ID != card.ID || learn.State != Learning || !learn.Due.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("after reopening: %+v", learn)
	}
	undoStudyCard(t, l, card.ID, true)
}
