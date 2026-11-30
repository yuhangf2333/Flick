package library

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParamsValid(t *testing.T) {
	for _, params := range []Params{DefaultParams(), paramsMin, paramsMax} {
		if !params.Valid() {
			t.Errorf("valid params rejected: %v", params)
		}
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0.09, 0.81} {
		params := DefaultParams()
		params[20] = bad
		if params.Valid() {
			t.Errorf("accepted invalid decay parameter %v", bad)
		}
	}
}

func TestUseFitReplaysMemoryAndPersists(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	deck := studyDeck(t, l, "日语")
	first := studyTime(15, 12, 0).UTC()
	id := studyFixtureCard(t, l, "食べる", 0).ID
	card := func() Card { return l.Cards[l.cardIndex(id)] }
	if _, ok := l.CurrentFit(); ok || l.Params() != DefaultParams() {
		t.Fatal("new library did not use default parameters")
	}
	answerStudyCard(t, l, id, Easy, first.AddDate(0, 0, -1))
	if err := l.Forget(id); err != nil {
		t.Fatal(err)
	}
	answerStudyCard(t, l, id, Again, first)
	answerStudyCard(t, l, id, Good, first.Add(firstLearn))
	answerStudyCard(t, l, id, Good, first.Add(firstLearn+secondLearn))
	answerStudyCard(t, l, id, Good, first.AddDate(0, 0, 1))

	importedID := studyFixtureCard(t, l, "apple", 0).ID
	answerStudyCard(t, l, importedID, Good, first)
	imported := l.Cards[l.cardIndex(importedID)]
	before := card()
	beforePreviews := requireStudyCard(t, l, deck, before.Due).Previews
	log := slices.Clone(l.reviews)
	fit := Fit{Params: DefaultParams(), At: first, Reviews: 1, Cards: 1}
	fit.Params[0], fit.Params[3], fit.Params[20] = 15, 40, 0.6
	if err := l.UseFit(&fit); err != nil {
		t.Fatal(err)
	}
	want := before
	var memory memoryState
	for _, rating := range []Rating{Again, Good, Good} {
		memory = updateMemory(memory, rating, 0, &fit.Params)
	}
	memory = updateMemory(memory, Good, 1, &fit.Params)
	want.Stability, want.Difficulty = memory.stability, memory.difficulty
	if got := card(); got != want || got.Stability == before.Stability {
		t.Fatalf("card after installing fit = %+v, want %+v", got, want)
	}
	if got := l.Cards[l.cardIndex(importedID)]; got != imported {
		t.Fatalf("imported card after installing fit = %+v, want %+v", got, imported)
	}
	if !slices.Equal(log, l.reviews) {
		t.Fatal("installing the fit changed the review log")
	}
	preview := requireStudyCard(t, l, deck, before.Due).Previews[Easy-1]
	answered, interval := scheduleCard(want, Easy, before.Due, 0.9, 4, &fit.Params)
	if preview.Interval != interval || preview == beforePreviews[Easy-1] {
		t.Fatalf("Easy preview after installing fit = %+v, old preview %+v, want interval %v", preview, beforePreviews[Easy-1], interval)
	}
	detail, err := l.CardDetail(id, before.Due)
	elapsed := elapsedStudyDays(before.LastReview, studyDate(before.Due, 4), 4)
	if recall := retrievability(want.Stability, elapsed, &fit.Params); err != nil || detail.Recall != recall {
		t.Fatalf("CardDetail recall = %v (%v), want %v", detail.Recall, err, recall)
	}
	active := fit
	fit.Params[0] = 0
	if got, ok := l.CurrentFit(); !ok || got != active || l.Params() != active.Params {
		t.Fatalf("CurrentFit() = (%+v, %t), want the stored value %+v", got, ok, active)
	}
	if err := l.UseFit(&fit); err == nil {
		t.Fatal("installed an invalid fit")
	}
	if got, ok := l.CurrentFit(); !ok || got != active || card() != want || !slices.Equal(log, l.reviews) {
		t.Fatal("rejecting an invalid fit changed the fit, card or review log")
	}

	answerStudyCard(t, l, id, Easy, before.Due)
	for _, reopen := range []bool{false, true} {
		if reopen {
			l = openStudyLibrary(t, dir)
		}
		if got, ok := l.CurrentFit(); !ok || got != active || l.Params() != active.Params || card() != answered {
			t.Fatalf("after answer (reopened %t), fit = (%+v, %t), card = %+v, want fit %+v and card %+v", reopen, got, ok, card(), active, answered)
		}
	}
	undoStudyCard(t, l, id, true)
	l = openStudyLibrary(t, dir)
	if got := card(); got != want {
		t.Fatalf("reopened undone card = %+v, want %+v", got, want)
	}
	if err := l.DeleteDeck(studyDeck(t, l, "英语::四级").ID); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if got, ok := l.CurrentFit(); !ok || got != active {
		t.Fatalf("fit after deleting a deck = (%+v, %t), want %+v", got, ok, active)
	}
	if err := l.UseFit(nil); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if got, ok := l.CurrentFit(); ok || l.Params() != DefaultParams() || card() != before {
		t.Fatalf("after clearing fit, fit = (%+v, %t), card = %+v, want original %+v", got, ok, card(), before)
	}
}

func TestUseFitRollsBackOnSaveFailure(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	id := studyFixtureCard(t, l, "食べる", 0).ID
	answerStudyCard(t, l, id, Good, studyTime(15, 12, 0))
	fit := Fit{Params: DefaultParams()}
	fit.Params[Good-1] *= 2
	if err := l.UseFit(&fit); err != nil {
		t.Fatal(err)
	}
	cards, log := slices.Clone(l.Cards), slices.Clone(l.reviews)
	snapshot, backup := filepath.Join(dir, fileName), filepath.Join(dir, "backup.json")
	if err := os.Rename(snapshot, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(snapshot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := l.UseFit(nil); err == nil {
		t.Fatal("cleared fit with a directory at the snapshot path")
	}
	if got, ok := l.CurrentFit(); !ok || got != fit || !slices.Equal(cards, l.Cards) || !slices.Equal(log, l.reviews) {
		t.Fatal("failed save changed the fit, cards or review log")
	}
}
