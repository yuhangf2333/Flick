package library

import (
	"slices"
	"testing"
	"time"
)

func TestForecast(t *testing.T) {
	l := importStudyFixture(t, "")
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	setStudySetting(t, l, "day_rollover_hour", "6")
	setStudySetting(t, l, "reviews_per_day", "0")
	now := studyTime(16, 5, 30)

	for _, check := range []struct {
		front     string
		state     State
		due       time.Time
		suspended bool
	}{
		{"apple", ReviewState, studyTime(14, 6, 0), false},
		{"word000", Learning, studyTime(16, 5, 59), false},
		{"word001", Relearning, studyTime(16, 6, 0), false},
		{"word002", ReviewState, studyTime(17, 6, 0), false},
		{"word003", New, studyTime(16, 6, 0), false},
		{"word004", ReviewState, studyTime(16, 6, 0), true},
		{"word005", ReviewState, studyTime(18, 6, 0), false},
		{"食べる", ReviewState, studyTime(17, 6, 0), false},
	} {
		card := studyFixtureCard(t, l, check.front, 0)
		card.State, card.Due, card.Suspended = check.state, check.due, check.suspended
	}

	if got, want := l.Forecast(&parent, now, 3), []int{2, 1, 1}; !slices.Equal(got, want) {
		t.Errorf("Forecast for %q = %v, want %v", parent.Name, got, want)
	}
	if got, want := l.Forecast(nil, now, 3), []int{2, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("Forecast for the whole library = %v, want %v", got, want)
	}
	if got := l.Forecast(nil, now, 0); len(got) != 0 {
		t.Errorf("Forecast for zero days = %v, want zero entries", got)
	}
}
