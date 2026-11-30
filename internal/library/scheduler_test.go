package library

import (
	"math"
	"testing"
	"time"
)

func TestFSRS6Memory(t *testing.T) {
	previous := memoryState{stability: 12, difficulty: 5}
	tests := []struct {
		rating                       Rating
		initialS, initialD, sameDayS float64
		laterS, updatedD             float64
	}{
		{Again, 0.212, 6.4133, 3.617835042, 1.495679467, 8.341762369},
		{Hard, 1.2931, 5.112170706, 6.223769750, 25.499960462, 6.665995369}, // same day: fsrs-rs lets 模糊 lower stability
		{Good, 2.3065, 2.118103970, 12, 34.447556472, 4.990228369},
		{Easy, 8.2956, 1, 18.418872020, 54.042028517, 3.314461369},
	}
	for _, test := range tests {
		t.Run(test.rating.Label(), func(t *testing.T) {
			check := func(got memoryState, stability, difficulty float64) {
				t.Helper()
				if math.Abs(got.stability-stability) >= 1e-8 || math.Abs(got.difficulty-difficulty) >= 1e-8 {
					t.Errorf("memory = %+v, want stability %.9f and difficulty %.9f", got, stability, difficulty)
				}
			}
			check(updateMemory(memoryState{}, test.rating, 0, &fsrsWeights), test.initialS, test.initialD)
			check(updateMemory(previous, test.rating, 0, &fsrsWeights), test.sameDayS, test.updatedD)
			check(updateMemory(previous, test.rating, 10, &fsrsWeights), test.laterS, test.updatedD)
		})
	}
}

func TestFSRS6DecayAndSM2Bridge(t *testing.T) {
	alternative := fsrsWeights
	alternative[20] = 0.5
	for _, weights := range []*Params{&fsrsWeights, &alternative} {
		if got := retrievability(12, 12, weights); math.Abs(got-0.9) >= 1e-12 {
			t.Errorf("retrievability at 12 days = %v, want 0.9", got)
		}
		if got := intervalAtRetention(12, 0.9, weights); math.Abs(got-12) >= 1e-12 {
			t.Errorf("interval at 0.9 retention = %v, want 12 days", got)
		}
	}
	if intervalAtRetention(12, 0.8, &fsrsWeights) <= 12 || intervalAtRetention(12, 0.95, &fsrsWeights) >= 12 {
		t.Error("lower retention should lengthen the interval and higher retention shorten it")
	}
	if math.Abs(retrievability(12, 90, &fsrsWeights)-retrievability(12, 90, &alternative)) <= 0.01 {
		t.Error("retrievability should change with the decay parameter")
	}
	if got := memoryFromSM2(25, 2.5, &fsrsWeights); got.stability != 25 || math.Abs(got.difficulty-6.240193511) >= 1e-8 {
		t.Errorf("SM-2 memory = %+v, want stability 25 and difficulty 6.240193511", got)
	}
	if got := memoryFromSM2(25, 1, &fsrsWeights); got.difficulty != 10 {
		t.Errorf("SM-2 difficulty = %v, want 10", got.difficulty)
	}
}

func TestSchedulerLearningAndRelearning(t *testing.T) {
	newCard := Card{ID: 4}
	check := func(card Card, rating Rating, elapsedDays int64, state State, step int, interval time.Duration) Card {
		t.Helper()
		next, delay := nextSchedule(card, rating, elapsedDays, 0.9, &fsrsWeights)
		if next.State != state || next.Step != step || delay != interval {
			t.Errorf("state %v step %v + %v = state %v step %v delay %v, want %v %v %v", card.State, card.Step, rating, next.State, next.Step, delay, state, step, interval)
		}
		return next
	}
	check(newCard, Hard, 0, Learning, 0, 330*time.Second)
	direct, _ := nextSchedule(newCard, Easy, 0, 0.9, &fsrsWeights)
	if direct.State != ReviewState || direct.Interval < 6 || direct.Interval > 10 {
		t.Errorf("Easy on a new card = %+v, want a review due in 6–10 days", direct)
	}
	first := check(newCard, Again, 0, Learning, 0, time.Minute)
	first.Reps = 1
	second := check(first, Good, 0, Learning, 1, 10*time.Minute)
	second.Reps = 2
	check(second, Hard, 0, Learning, 1, 10*time.Minute)
	check(second, Again, 0, Learning, 0, time.Minute)
	graduated := check(second, Good, 0, ReviewState, 0, intervalDay)
	graduated.Reps = 3
	failed := check(graduated, Again, 1, Relearning, 0, 10*time.Minute)
	failed.Reps = 4
	check(failed, Hard, 0, Relearning, 0, 15*time.Minute)
	check(failed, Again, 0, Relearning, 0, 10*time.Minute)
	check(failed, Good, 0, ReviewState, 0, intervalDay)
	check(failed, Easy, 0, ReviewState, 0, 2*intervalDay)
}

func TestSchedulerFuzz(t *testing.T) {
	for _, test := range []struct {
		days         float64
		lower, upper int
	}{
		{2.49, 2, 2},
		{2.5, 2, 4},
		{7, 5, 9},
		{17, 14, 20},
		{37, 33, 41},
	} {
		lower := fuzzInterval(test.days, 1, 0)
		upper := fuzzInterval(test.days, 1, 0.99)
		if lower != test.lower || upper != test.upper {
			t.Errorf("fuzz range for %v days = [%d, %d], want [%d, %d]", test.days, lower, upper, test.lower, test.upper)
		}
	}
	if got := fuzzInterval(2, 3, 0.99); got != 4 {
		t.Errorf("fuzz interval with minimum 3 = %v, want 4", got)
	}
	if got := fuzzInterval(60_000, maxReviewInterval, 0.99); got != maxReviewInterval {
		t.Errorf("capped fuzz interval = %v, want %v", got, maxReviewInterval)
	}
	if got := fuzzFactor(4, 1); got != 0.386768045983934 || got == fuzzFactor(4, 2) || got == fuzzFactor(5, 1) {
		t.Errorf("unexpected deterministic fuzz factor %v", got)
	}
	review := Card{ID: 17, Reps: 3, State: ReviewState, Interval: 20, Stability: 20, Difficulty: 5}
	hard, _ := nextSchedule(review, Hard, 20, 0.9, &fsrsWeights)
	good, _ := nextSchedule(review, Good, 20, 0.9, &fsrsWeights)
	easy, _ := nextSchedule(review, Easy, 20, 0.9, &fsrsWeights)
	if !(20 < hard.Interval && hard.Interval < good.Interval && good.Interval < easy.Interval) {
		t.Errorf("review intervals Hard/Good/Easy = %d/%d/%d, want increasing intervals greater than 20", hard.Interval, good.Interval, easy.Interval)
	}
}

func TestSchedulerChineseIntervalLabels(t *testing.T) {
	for _, test := range []struct {
		delay time.Duration
		label string
	}{
		{30 * time.Second, "30秒"},
		{time.Minute, "1分钟"},
		{330 * time.Second, "5.5分钟"},
		{10 * time.Minute, "10分钟"},
		{90 * time.Minute, "1.5小时"},
		{intervalDay, "1天"},
		{3 * intervalDay, "3天"},
		{75 * intervalDay, "2.5个月"},
		{438 * intervalDay, "1.2年"},
	} {
		if got := intervalLabel(test.delay); got != test.label {
			t.Errorf("label for %v = %q, want %q", test.delay, got, test.label)
		}
	}
}

func TestScheduleCardLegacyReview(t *testing.T) {
	const rollover = 4
	now := time.Date(2026, 1, 20, 10, 0, 0, 0, time.Local)
	legacy := Card{ID: 25, State: ReviewState, Due: now, Interval: 25, Ease: 2.5, Reps: 3, Lapses: 2}
	seeded := legacy
	memory := memoryFromSM2(legacy.Interval, legacy.Ease, &fsrsWeights)
	seeded.Stability, seeded.Difficulty = memory.stability, memory.difficulty
	seeded.LastReview = legacy.Due.Add(-25 * intervalDay)
	legacyAnswer, legacyDelay := scheduleCard(legacy, Good, now, 0.9, rollover, &fsrsWeights)
	seededAnswer, seededDelay := scheduleCard(seeded, Good, now, 0.9, rollover, &fsrsWeights)
	if legacyAnswer != seededAnswer || legacyDelay != seededDelay {
		t.Fatalf("legacy answer = %+v with delay %v, seeded answer = %+v with delay %v", legacyAnswer, legacyDelay, seededAnswer, seededDelay)
	}
	if legacyAnswer.Reps != 4 || legacyAnswer.Lapses != 2 || !legacyAnswer.LastReview.Equal(now) || legacyAnswer.Due.In(time.Local).Hour() != rollover {
		t.Errorf("unexpected review progress: %+v", legacyAnswer)
	}
	failed, delay := scheduleCard(legacy, Again, now, 0.9, rollover, &fsrsWeights)
	if failed.State != Relearning || failed.Reps != 4 || failed.Lapses != 3 || !failed.Due.Equal(now.Add(delay)) {
		t.Errorf("unexpected failed review progress: %+v", failed)
	}
}
