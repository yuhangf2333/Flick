package library

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"testing"
	"time"
)

func TestHistoryKeepsLatestStartAndStudyDays(t *testing.T) {
	l := openStudyLibrary(t, "")
	l.Cards = []Card{{ID: 1}, {ID: 2, State: ReviewState, Interval: 3}, {ID: 3}}
	setStudySetting(t, l, "day_rollover_hour", "6")
	answerStudyCard(t, l, 1, Easy, studyTime(1, 12, 0))
	answerStudyCard(t, l, 1, Good, studyTime(4, 12, 0))
	answerStudyCard(t, l, 2, Good, studyTime(4, 12, 0))
	answerStudyCard(t, l, 2, Good, studyTime(7, 12, 0))
	if err := l.Forget(1); err != nil {
		t.Fatal(err)
	}
	answerStudyCard(t, l, 1, Again, studyTime(10, 5, 59))
	answerStudyCard(t, l, 1, Good, studyTime(10, 6, 0))
	answerStudyCard(t, l, 1, Good, studyTime(10, 6, 10))
	answerStudyCard(t, l, 3, Good, studyTime(10, 6, 10))
	h := l.History()
	if h.Reviews() != 1 || h.Cards() != 1 || len(h.cards) != 2 {
		t.Fatalf("History has %d predictive reviews, %d reviewed cards, %d full histories", h.Reviews(), h.Cards(), len(h.cards))
	}
	card := h.cards[0]
	var days []int64
	for _, answer := range card.reviews {
		days = append(days, answer.days)
	}
	if card.id != 1 || !slices.Equal(days, []int64{0, 1, 0}) || card.reviews[0].rating != Again || h.cards[1].id != 3 {
		t.Fatalf("unexpected histories: %+v", h.cards)
	}
	undoStudyCard(t, l, 3, true)
	undoStudyCard(t, l, 1, true)
	undoStudyCard(t, l, 1, true)
	if l.History().Reviews() != 0 || h.Reviews() != 1 || h.cards[0].reviews[1].days != 1 {
		t.Fatal("later answers or undos changed a history copy")
	}
}

func TestEvaluateHistory(t *testing.T) {
	l := openStudyLibrary(t, "")
	l.Cards = []Card{{ID: 1}, {ID: 2}, {ID: 3}}
	for id := int64(1); id <= 3; id++ {
		answerStudyCard(t, l, id, Good, studyTime(1, 12, 0))
	}
	answerStudyCard(t, l, 3, Hard, studyTime(1, 12, 10))
	answerStudyCard(t, l, 1, Again, studyTime(3, 12, 0))
	answerStudyCard(t, l, 2, Good, studyTime(3, 13, 0))
	answerStudyCard(t, l, 3, Good, studyTime(5, 12, 0))
	p := DefaultParams()
	p[2] = 2
	got := l.History().Evaluate(p)

	// The two 2-day predictions share a bin. Its means are 0.9 and 0.5.
	// The 4-day prediction has its own bin after a same-day Hard answer.
	shortTermS := 2 * math.Exp(p[17]*(p[18]-1)) * math.Pow(2, -p[19])
	decay := -p[20]
	r4 := math.Pow(1+(math.Pow(.9, 1/decay)-1)*4/shortTermS, decay)
	const first, second, third = .25, .34375, 1
	const total = first + second + third
	wantLoss := -(first*math.Log(.1) + second*math.Log(.9) + third*math.Log(r4)) / total
	wantRMSE := math.Sqrt(((first+second)*.4*.4 + third*(r4-1)*(r4-1)) / total)
	if math.Abs(got.LogLoss-wantLoss) > 1e-12 || math.Abs(got.RMSE-wantRMSE) > 1e-12 {
		t.Fatalf("Evaluate = %+v, want loss %.12f and RMSE %.12f", got, wantLoss, wantRMSE)
	}
}

func syntheticParams() Params {
	p := DefaultParams()
	p[0], p[1], p[2], p[3] = .55, 1.9, 3.8, 10.5
	p[8], p[9], p[10] = 1.20, .24, .58
	p[11], p[14], p[16], p[20] = 1.20, 1.30, 1.56, .27
	return p
}

// simulateHistory studies staggered new cards for a calendar year. A positive
// review limit ends the simulation as soon as that many later-day answers occur.
func simulateHistory(t testing.TB, cards, reviews int, seed int64, truth Params) History {
	t.Helper()
	l, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.UseFit(&Fit{Params: truth}); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("desired_retention", "0.92"); err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(seed))
	start := time.Date(2024, 1, 1, 12, 0, 0, 0, time.Local)
	introduced := make([]int, cards)
	l.Cards = make([]Card, cards)
	for i := range l.Cards {
		l.Cards[i].ID = int64(i + 1)
		introduced[i] = rng.Intn(125)
	}
	count := 0
	for day := 0; day < 366 && (reviews == 0 || count < reviews); day++ {
		date := start.AddDate(0, 0, day)
		for i := range l.Cards {
			if reviews > 0 && count == reviews {
				break
			}
			now := date.Add(time.Duration(i) * time.Millisecond)
			card := l.Cards[i]
			if introduced[i] > day || card.Due.After(now) {
				continue
			}
			rating := Good
			switch card.State {
			case New:
				switch draw := rng.Float64(); {
				case draw < .15:
					rating = Again
				case draw < .22:
					rating = Hard
				case draw > .93:
					rating = Easy
				}
			case ReviewState:
				elapsed := elapsedStudyDays(card.LastReview, studyDate(now, 4), 4)
				count++
				if rng.Float64() >= retrievability(card.Stability, elapsed, &truth) {
					rating = Again
				} else {
					switch draw := rng.Float64(); {
					case draw < .12:
						rating = Hard
					case draw > .94:
						rating = Easy
					}
				}
			}
			if err := l.Answer(card.ID, rating, now, time.Second); err != nil {
				t.Fatal(err)
			}
			for card = l.Cards[i]; card.State != ReviewState; card = l.Cards[i] {
				if err := l.Answer(card.ID, Good, card.Due, time.Second); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	h := l.History()
	if reviews > 0 && h.Reviews() != reviews {
		t.Fatalf("simulated %d later-day reviews on %d cards in a year, want %d", h.Reviews(), cards, reviews)
	}
	return h
}

func TestFitHistory(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates a year of studying")
	}
	truth := syntheticParams()
	for _, test := range []struct{ reviews, cards int }{{1000, 100}, {5000, 500}, {20000, 2000}, {0, 2000}} {
		name := fmt.Sprint(test.reviews)
		if test.reviews == 0 {
			name = "full year"
		}
		t.Run(name, func(t *testing.T) {
			h := simulateHistory(t, test.cards, test.reviews, 67, truth)
			at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
			var updates []float64
			start := time.Now()
			fit, err := h.Fit(context.Background(), at, func(progress float64) { updates = append(updates, progress) })
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("fit %d reviews on %d cards in %v: defaults %+v, fitted %+v, true %+v", h.Reviews(), h.Cards(), elapsed, fit.Default, fit.Fitted, h.Evaluate(truth))
			if fit.Reviews != h.Reviews() || fit.Cards != h.Cards() || fit.At != at || !fit.Params.Valid() || fit.Default != h.Evaluate(DefaultParams()) || fit.Fitted != h.Evaluate(fit.Params) {
				t.Fatalf("inconsistent fit: %+v", fit)
			}
			if len(updates) < 25 || updates[0] != 0 || updates[len(updates)-1] != 1 || !slices.IsSorted(updates) {
				t.Fatalf("unexpected fit progress: %v", updates)
			}
			if test.cards != 2000 {
				return
			}
			if h.Cards() != 2000 {
				t.Fatalf("largest history covered %d cards, want 2000", h.Cards())
			}
			if fit.Fitted.LogLoss >= fit.Default.LogLoss-.01 || fit.Fitted.RMSE >= fit.Default.RMSE-.02 || fit.Fitted.LogLoss > h.Evaluate(truth).LogLoss+.01 {
				t.Fatalf("fit did not sufficiently improve prediction: %+v", fit)
			}
			if test.reviews > 0 {
				return
			}
			repeat, err := h.Fit(context.Background(), at, nil)
			if err != nil || repeat != fit {
				t.Fatalf("repeat fit = %+v, %v, first fit = %+v", repeat, err, fit)
			}
		})
	}
}

func TestFitTooFewReviewsAndCancellation(t *testing.T) {
	var h History
	at := time.Time{}
	if _, err := h.Fit(context.Background(), at, nil); !errors.Is(err, ErrTooFewReviews) {
		t.Fatalf("Fit with no history returned %v", err)
	}
	h = simulateHistory(t, 100, 200, 67, syntheticParams())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Fit(ctx, at, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Fit called with a cancelled context returned %v", err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if _, err := h.Fit(ctx, at, func(fraction float64) {
		if fraction > 0 {
			cancel()
		}
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Fit cancelled by its progress callback returned %v", err)
	}
}

func TestFitPretrainingThreshold(t *testing.T) {
	defaults := DefaultParams()
	for _, test := range []struct {
		name       string
		groups     []int
		later      int
		wantChange int
	}{
		{"19 raw", []int{19}, 0, -1},
		{"20 raw", []int{20}, 0, 4},
		{"7 retained", []int{6, 7, 7}, 0, 0},
		{"8 retained", []int{6, 6, 8}, 0, 4},
		{"63 retained", []int{20}, 43, 4},
		{"64 retained", []int{20}, 44, 21},
	} {
		t.Run(test.name, func(t *testing.T) {
			start := studyTime(1, 12, 0)
			var entries []reviewEntry
			add := func(id int64, state State, rating Rating, days int) {
				entries = append(entries, reviewEntry{Before: Card{ID: id, State: state}, Rating: rating, ReviewedAt: start.AddDate(0, 0, days)})
			}
			id := int64(0)
			for group, size := range test.groups {
				for i := range size {
					id++
					add(id, New, Good, 0)
					rating := Good
					if i%4 == 0 {
						rating = Again
					}
					add(id, ReviewState, rating, 5+group)
				}
			}
			for i := int64(0); i < int64(test.later); i++ {
				add(i%id+1, ReviewState, Good, 105+int(i/id)*100)
			}
			fit, err := buildHistory(entries, 4).Fit(context.Background(), start, nil)
			if test.wantChange < 0 {
				if !errors.Is(err, ErrTooFewReviews) {
					t.Fatalf("Fit returned %v, want ErrTooFewReviews", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			lastChange := 0
			for i, p := range fit.Params {
				if p != defaults[i] {
					lastChange = i + 1
				}
			}
			if lastChange != test.wantChange {
				t.Fatalf("last changed parameter = %d, want %d", lastChange, test.wantChange)
			}
		})
	}
}
