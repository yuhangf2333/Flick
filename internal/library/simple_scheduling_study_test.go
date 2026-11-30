package library

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestSamplePreviewsForAlgorithms(t *testing.T) {
	l := openStudyLibrary(t, "")
	for _, setting := range [][2]string{
		{"algorithm", "fixed"},
		{"learn_steps", "2m 8m"},
		{"relearn_steps", "6m"},
		{"easy_interval", "1"},
		{"max_interval", "2"},
		{"ebbinghaus_steps", "5m 30m 12h 1d 2d"},
		{"leitner_boxes", "10m 12h 1d 2d"},
		{"fixed_again", "15m"},
		{"fixed_hard", "2h"},
		{"fixed_good", "1d"},
		{"fixed_easy", "2d"},
	} {
		setStudySetting(t, l, setting[0], setting[1])
	}
	// Just before rollover, a one-day sample gap is still exactly one day.
	now := studyTime(15, 3, 59)
	m, h, d := time.Minute, time.Hour, intervalDay
	for _, tc := range []struct {
		algorithm string
		newCard   [4]time.Duration
		review    [4]time.Duration
	}{
		{"fsrs", [4]time.Duration{2 * m, 5 * m, 8 * m, 2 * d}, [4]time.Duration{6 * m, 2 * d, 2 * d, 2 * d}},
		{"sm2", [4]time.Duration{2 * m, 5 * m, 8 * m, d}, [4]time.Duration{6 * m, 2 * d, 2 * d, 2 * d}},
		{"ebbinghaus", [4]time.Duration{5 * m, 5 * m, 5 * m, 30 * m}, [4]time.Duration{5 * m, d, 2 * d, 2 * d}},
		{"leitner", [4]time.Duration{10 * m, 10 * m, 10 * m, 12 * h}, [4]time.Duration{10 * m, d, 2 * d, 2 * d}},
		{"fixed", [4]time.Duration{15 * m, 2 * h, d, 2 * d}, [4]time.Duration{15 * m, 2 * h, d, 2 * d}},
	} {
		t.Run(tc.algorithm, func(t *testing.T) {
			newCard, review := l.SamplePreviewsFor(tc.algorithm, now, 1)
			for i, rating := range Ratings {
				wantNew := Preview{Rating: rating, Interval: tc.newCard[i], Label: intervalLabel(tc.newCard[i])}
				wantReview := Preview{Rating: rating, Interval: tc.review[i], Label: intervalLabel(tc.review[i])}
				if newCard[i] != wantNew || review[i] != wantReview {
					t.Errorf("%v previews = (%+v, %+v), want (%+v, %+v)", rating, newCard[i], review[i], wantNew, wantReview)
				}
			}
			if got := l.Setting("algorithm"); got != "fixed" {
				t.Errorf("SamplePreviewsFor changed the active algorithm to %q", got)
			}
		})
	}
	newCard, review := l.SamplePreviews(now, 1)
	for _, name := range []string{"fixed", "unknown"} {
		if gotNew, gotReview := l.SamplePreviewsFor(name, now, 1); gotNew != newCard || gotReview != review {
			t.Errorf("SamplePreviewsFor(%q) = (%+v, %+v), want active previews (%+v, %+v)", name, gotNew, gotReview, newCard, review)
		}
	}
}

func TestSimpleSchedulesThroughStudy(t *testing.T) {
	for _, tc := range []struct {
		algorithm string
		ladderKey string
		first     Rating
		graduate  Rating
	}{
		{"ebbinghaus", "ebbinghaus_steps", Good, Good},
		{"leitner", "leitner_boxes", Good, Good},
		{"fixed", "", Again, Easy},
	} {
		t.Run(tc.algorithm, func(t *testing.T) {
			dir := t.TempDir()
			l := importStudyFixture(t, dir)
			deck := studyDeck(t, l, "日语")
			setStudySetting(t, l, "algorithm", tc.algorithm)
			setStudySetting(t, l, "reviews_per_day", "0")
			if tc.ladderKey != "" {
				setStudySetting(t, l, tc.ladderKey, "5m 30m 1d")
			} else {
				setStudySetting(t, l, "fixed_again", "5m")
				setStudySetting(t, l, "fixed_good", "30m")
				setStudySetting(t, l, "fixed_easy", "1d")
			}

			start := studyTime(15, 3, 27).UTC()
			card := requireStudyCard(t, l, deck, start)
			id := card.Card.ID
			if card.Card.State != New || card.Previews[tc.first-1].Interval != 5*time.Minute {
				t.Fatalf("initial card = %+v, want a new card with a five-minute preview", card)
			}
			answerStudyCard(t, l, id, tc.first, start)
			first := start.Add(5 * time.Minute)
			if got := l.Counts(deck, start); got != (QueueCounts{Learning: 1}) {
				t.Errorf("initial learning counts = %+v, want one learning card", got)
			}
			card = requireStudyCard(t, l, deck, first)
			if card.Card.State != Learning || !card.Card.Due.Equal(first) || card.Previews[Good-1].Interval != 30*time.Minute {
				t.Fatalf("first learning card = %+v, want a learning card due at %v with a 30-minute Good preview", card, first)
			}
			answerStudyCard(t, l, id, Good, first)
			second := first.Add(30 * time.Minute)
			if got := l.Counts(deck, first); got.Total() != 0 {
				t.Errorf("counts before rollover = %+v, want zero", got)
			}
			if got := l.Forecast(&deck, first, 2); !slices.Equal(got, []int{0, 1}) {
				t.Errorf("forecast for the learning card = %v, want [0 1]", got)
			}
			if got := l.Counts(deck, second); got != (QueueCounts{Learning: 1}) {
				t.Errorf("counts after rollover = %+v, want one learning card", got)
			}
			card = requireStudyCard(t, l, deck, second)
			if card.Card.State != Learning || !card.Card.Due.Equal(second) || card.Previews[tc.graduate-1].Interval != intervalDay {
				t.Fatalf("second learning card = %+v, want a learning card due at %v with a one-day graduation preview", card, second)
			}
			answerStudyCard(t, l, id, tc.graduate, second)
			setStudySetting(t, l, "reviews_per_day", "1")

			due := studyTime(16, 4, 0).UTC()
			before := requireStudyCard(t, l, deck, due).Card
			if before.State != ReviewState || before.Interval != 1 || !before.Due.Equal(due) {
				t.Fatalf("graduated card = %+v, want a one-day review due at %v", before, due)
			}
			if got := l.Counts(deck, due); got != (QueueCounts{Review: 1}) {
				t.Errorf("graduated card counts = %+v, want one review card", got)
			}
			answerStudyCard(t, l, id, Again, due)

			l = openStudyLibrary(t, dir)
			retry := due.Add(5 * time.Minute)
			after := requireStudyCard(t, l, deck, retry).Card
			if after.State != Learning || after.Lapses != 1 || !after.Due.Equal(retry) {
				t.Errorf("reopened lapse = %+v, want a learning card due at %v with one lapse", after, retry)
			}
			detail, err := l.CardDetail(id, retry)
			if err != nil {
				t.Fatal(err)
			}
			wantLog := []Review{
				{At: due, Rating: Again, Taken: 1234 * time.Millisecond, State: ReviewState, Interval: 1},
				{At: second, Rating: tc.graduate, Taken: 1234 * time.Millisecond, State: Learning},
				{At: first, Rating: Good, Taken: 1234 * time.Millisecond, State: Learning},
				{At: start, Rating: tc.first, Taken: 1234 * time.Millisecond, State: New},
			}
			if !slices.Equal(detail.Reviews, wantLog) {
				t.Errorf("reopened review log = %+v, want %+v", detail.Reviews, wantLog)
			}
			if history := l.History(); history.Reviews() != 2 || history.Cards() != 1 {
				t.Errorf("history after the lapse = (%d reviews, %d cards), want (2, 1)", history.Reviews(), history.Cards())
			}
			undoStudyCard(t, l, id, true)
			l = openStudyLibrary(t, dir)
			if got, history := requireStudyCard(t, l, deck, due).Card, l.History(); got != before || history.Reviews() != 1 {
				t.Fatalf("reopened undo restored %+v and %d later-day answers, want %+v and one later-day answer", got, history.Reviews(), before)
			}

			// Answer the remaining reviews at the last stage and fit that history.
			current := before
			for range MinFitReviews - 1 {
				answerStudyCard(t, l, id, Easy, current.Due)
				current = l.Cards[l.cardIndex(id)]
			}
			fit, err := l.History().Fit(context.Background(), current.LastReview, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !fit.Params.Valid() || fit.Reviews != MinFitReviews || fit.Cards != 1 {
				t.Errorf("Fit = %+v, want valid parameters for %d reviews of one card", fit, MinFitReviews)
			}
			if err := l.UseFit(&fit); err != nil {
				t.Fatal(err)
			}
			if got := requireStudyCard(t, l, deck, current.Due).Card; got.State != current.State || got.Interval != current.Interval || !got.Due.Equal(current.Due) {
				t.Errorf("installing the fit changed the scheduled state, interval or due time: before %+v, after %+v", current, got)
			}
		})
	}
}
