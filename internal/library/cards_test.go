package library

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestCardFlagsPersistAndControlStudy(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	now := studyTime(15, 12, 0)
	deck := studyDeck(t, l, "日语")
	id := requireStudyCard(t, l, deck, now).Card.ID
	if entries := l.Search(Query{Filter: StarredCards}); len(entries) != 0 {
		t.Fatalf("newly imported cards have stars: %v", entries)
	}
	if err := l.SetStarred(id, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSuspended(id, true); err != nil {
		t.Fatal(err)
	}
	check := func(l *Library) {
		t.Helper()
		if got := l.Counts(deck, now); got.Total() != 0 {
			t.Fatalf("counts for suspended card = %+v, want zero", got)
		}
		if got := nextStudyCard(t, l, deck, now); got != nil {
			t.Fatalf("NextCard returned suspended card %d", got.Card.ID)
		}
		for _, filter := range []Filter{StarredCards, SuspendedCards} {
			got := l.Search(Query{Deck: &deck, Filter: filter})
			if len(got) != 1 || got[0].Card.ID != id || !got[0].Card.Starred || !got[0].Card.Suspended {
				t.Fatalf("Search with filter %v = %+v, want starred and suspended card %d", filter, got, id)
			}
		}
	}
	check(l)
	l = openStudyLibrary(t, dir)
	check(l)
	importSample(t, l, studyFixture)
	check(l)

	if err := l.SetStarred(id, false); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSuspended(id, false); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if got := requireStudyCard(t, l, deck, now).Card; got.ID != id || got.Starred || got.Suspended {
		t.Fatalf("study card after clearing both flags = %+v", got)
	}
}

func TestForgetMovesCardToEndAndKeepsHistory(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	now := studyTime(15, 12, 0)
	deck := studyDeck(t, l, "英语::四级")
	card := studyFixtureCard(t, l, "word000", 0)
	id := card.ID
	card.Lapses = 3
	answerStudyCard(t, l, id, Good, now)
	before := *card
	var lastPosition int64
	for _, other := range l.Cards {
		if other.DeckID == deck.ID && other.State == New {
			lastPosition = max(lastPosition, other.Position)
		}
	}
	if err := l.Forget(id); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	cards := l.CardsOf(deck)
	got := cards[len(cards)-1]
	if got.ID != id || got.State != New || got.Position != lastPosition+1 ||
		!got.Due.IsZero() || !got.LastReview.IsZero() || got.Interval != 0 ||
		got.Stability != 0 || got.Difficulty != 0 || got.Step != 0 ||
		got.Reps != before.Reps || got.Lapses != before.Lapses {
		t.Fatalf("last card after Forget = %+v, want reset card %d at %d", got, id, lastPosition+1)
	}
	detail, err := l.CardDetail(id, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Reviews) != 1 || detail.Reviews[0].Rating != Good || detail.Recall != -1 {
		t.Fatalf("forgotten card has reviews %+v and recall %v", detail.Reviews, detail.Recall)
	}
}

func TestCardEditsSurviveAnswerUndoAndReplay(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	now := studyTime(15, 12, 0)
	id := studyFixtureCard(t, l, "word000", 0).ID
	original := l.Cards[l.cardIndex(id)]
	answerStudyCard(t, l, id, Easy, now)
	answerStudyCard(t, l, id, Again, now.AddDate(0, 0, 1))
	if err := l.SetStarred(id, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSuspended(id, true); err != nil {
		t.Fatal(err)
	}
	undoStudyCard(t, l, id, true)
	l = openStudyLibrary(t, dir)
	if got := l.Cards[l.cardIndex(id)]; !got.Starred || !got.Suspended || got.State != ReviewState || got.Reps != original.Reps+1 {
		t.Fatalf("card after undoing the answer before flag changes = %+v", got)
	}

	if err := l.Forget(id); err != nil {
		t.Fatal(err)
	}
	want := l.Cards[l.cardIndex(id)]
	want.Reps, want.Lapses = original.Reps, original.Lapses
	undoStudyCard(t, l, id, true)
	l = openStudyLibrary(t, dir)
	if got := l.Cards[l.cardIndex(id)]; got != want {
		t.Fatalf("card after undoing the answer before Forget = %+v, want %+v", got, want)
	}
	undoStudyCard(t, l, 0, false)
}

func TestCardEditsRollBackOnSaveFailure(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	before := *studyFixtureCard(t, l, "apple", 0)
	i := l.cardIndex(before.ID)
	if err := l.Save(); err != nil { // no pending journal
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, journalName), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct {
		name string
		run  func(int64) error
	}{
		{"SetStarred", func(id int64) error { return l.SetStarred(id, true) }},
		{"SetSuspended", func(id int64) error { return l.SetSuspended(id, true) }},
		{"Forget", l.Forget},
	} {
		if err := edit.run(before.ID); err == nil || l.Cards[i] != before {
			t.Errorf("%s with blocked journal = %v, card = %+v, want error and original %+v", edit.name, err, l.Cards[i], before)
		}
		if err := edit.run(-1); err == nil || err.Error() != missingCard(-1).Error() {
			t.Errorf("%s(-1) = %v, want %v", edit.name, err, missingCard(-1))
		}
	}
}

func TestCardEditsGoToTheJournal(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	id := studyFixtureCard(t, l, "apple", 0).ID
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	snap, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStarred(id, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSuspended(id, true); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStarred(id, false); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(snap.ModTime()) || after.Size() != snap.Size() {
		t.Fatal("editing a card rewrote the snapshot")
	}
	l = openStudyLibrary(t, dir)
	if got := l.Cards[l.cardIndex(id)]; got.Starred || !got.Suspended {
		t.Fatalf("card after replaying edits = %+v, want suspended and not starred", got)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if got := l.Cards[l.cardIndex(id)]; got.Starred || !got.Suspended {
		t.Fatalf("card after folding the journal = %+v", got)
	}
}

func TestCardDetailHistoryAndRecall(t *testing.T) {
	l := importStudyFixture(t, "")
	now := studyTime(15, 12, 0)
	id := studyFixtureCard(t, l, "word000", 0).ID
	get := func(id int64, now time.Time) Detail {
		t.Helper()
		detail, err := l.CardDetail(id, now)
		if err != nil {
			t.Fatal(err)
		}
		return detail
	}
	if detail := get(id, now); detail.Recall != -1 || len(detail.Reviews) != 0 {
		t.Fatalf("new card has reviews %+v and recall %v", detail.Reviews, detail.Recall)
	}
	first, second := now, now.AddDate(0, 0, 1)
	if err := l.Answer(id, Easy, first, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	interval := l.Cards[l.cardIndex(id)].Interval
	answerStudyCard(t, l, id, Hard, second)
	detail := get(id, second.AddDate(0, 0, 1))
	want := []Review{
		{At: second, Rating: Hard, Taken: 1234 * time.Millisecond, State: ReviewState, Interval: interval},
		{At: first, Rating: Easy, Taken: time.Minute, State: New},
	}
	if !slices.Equal(detail.Reviews, want) {
		t.Fatalf("reviews = %+v, want %+v", detail.Reviews, want)
	}
	if !(detail.Recall > 0 && detail.Recall < 1) || get(id, second).Recall != 1 {
		t.Fatalf("reviewed card has recall %v one study day after answering, want a value in (0, 1)", detail.Recall)
	}
	if detail.Front != "word000" || detail.Deck != "英语::四级" || detail.Question.HTML == "" || detail.Answer.HTML == "" {
		t.Fatalf("card detail is missing its rendered sides or deck: %+v", detail)
	}
	if entries := l.Search(Query{Text: "word000", Limit: 1}); len(entries) != 1 || entries[0] != detail.Entry {
		t.Fatalf("search entries = %+v, want the detail's entry %+v", entries, detail.Entry)
	}

	legacy := studyFixtureCard(t, l, "apple", 0)
	last := studyTime(14, 12, 0)
	legacy.State, legacy.Interval, legacy.Due = ReviewState, 3, last.AddDate(0, 0, 3)
	legacy.Stability, legacy.Difficulty, legacy.LastReview = 0, 0, time.Time{}
	if got := get(legacy.ID, legacy.Due).Recall; math.Abs(got-0.9) > 1e-12 {
		t.Fatalf("SM-2 card at its due date has recall %v, want 0.9", got)
	}
	if _, err := l.CardDetail(-1, now); err == nil || err.Error() != missingCard(-1).Error() {
		t.Fatalf("CardDetail(-1) = %v, want %v", err, missingCard(-1))
	}
}
