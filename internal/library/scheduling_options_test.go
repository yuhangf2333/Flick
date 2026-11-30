package library

import (
	"math"
	"testing"
	"time"
)

// Keep the original scheduler tests running with the library defaults.
const (
	firstLearn  = time.Minute
	secondLearn = 10 * time.Minute
)

func defaultSchedulerConfig() schedulerConfig {
	return schedulerConfigFrom(nil)
}

func scheduleCard(card Card, rating Rating, now time.Time, retention float64, rollover int, w *Params) (Card, time.Duration) {
	return scheduleCardWithConfig(card, rating, now, retention, rollover, w, defaultSchedulerConfig())
}

func nextSchedule(card Card, rating Rating, elapsedDays int64, retention float64, w *Params) (Card, time.Duration) {
	return nextScheduleWithConfig(card, rating, elapsedDays, retention, w, defaultSchedulerConfig())
}

func fuzzInterval(days float64, minimum int, fuzz float64) int {
	return fuzzReviewInterval(days, minimum, maxReviewInterval, fuzz)
}

func TestSM2GraduatingIntervals(t *testing.T) {
	defaults := defaultSchedulerConfig()
	defaults.algorithm = "sm2"
	custom := defaults
	custom.graduatingInterval, custom.easyInterval, custom.startingEase = 7, 3, 2.8
	capped := custom
	capped.maxInterval = 7
	longStep := custom
	longStep.learnSteps = []time.Duration{time.Minute, 4*intervalDay + time.Hour}
	for _, test := range []struct {
		name     string
		config   schedulerConfig
		card     Card
		rating   Rating
		wantDays int
		wantEase float64
	}{
		{"default Good", defaults, Card{State: Learning, Step: 1}, Good, 1, 2.5},
		{"default Easy", defaults, Card{}, Easy, 4, 2.5},
		{"custom Good", custom, Card{State: Learning, Step: 1, Ease: 2}, Good, 7, 2.8},
		{"Easy before the final step", custom, Card{State: Learning}, Easy, 3, 2.8},
		{"Easy at least as long as a Good step", longStep, Card{State: Learning}, Easy, 5, 2.8},
		{"Easy after a short setting", custom, Card{State: Learning, Step: 1}, Easy, 8, 2.8},
		{"Easy at the cap", capped, Card{State: Learning, Step: 1}, Easy, 7, 2.8},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, delay := nextScheduleWithConfig(test.card, test.rating, 0, 0.9, &fsrsWeights, test.config)
			if got.State != ReviewState || got.Step != 0 || got.Interval != test.wantDays || got.Ease != test.wantEase || delay != time.Duration(test.wantDays)*intervalDay {
				t.Errorf("graduated to %+v with delay %v, want %d days at ease %.2f", got, delay, test.wantDays, test.wantEase)
			}
		})
	}
}

func TestSM2ReviewIntervals(t *testing.T) {
	defaults := defaultSchedulerConfig()
	defaults.algorithm = "sm2"
	modified := defaults
	modified.intervalModifier, modified.easyBonus = 1.5, 2
	shortHard := defaults
	shortHard.hardInterval = 0.5
	growth := defaults
	growth.hardInterval, growth.intervalModifier, growth.easyBonus = 1.01, 0.5, 1
	capped := defaults
	capped.maxInterval = 11
	// Card ID 4 with one repetition uses a stable fuzz factor of about .387.
	// At 10 days, the default candidates are 12, 25, and 32.5 days.
	// Ten days late changes them to 12, 37.5, and 65 days.
	for _, test := range []struct {
		name     string
		config   schedulerConfig
		interval int
		elapsed  int64
		ease     float64
		want     [3]int
	}{
		{"on time", defaults, 10, 10, 2.5, [3]int{12, 24, 32}},
		{"early", defaults, 10, 7, 2.5, [3]int{12, 24, 32}},
		{"late", defaults, 10, 20, 2.5, [3]int{12, 37, 64}},
		{"modifier and bonus", modified, 10, 10, 2.5, [3]int{17, 37, 74}},
		{"Hard can shorten", shortHard, 10, 10, 2.5, [3]int{5, 24, 32}},
		{"minimum ordering", growth, 2, 2, 1.3, [3]int{3, 4, 5}},
		{"ordered intervals clipped at maximum", capped, 10, 20, 2.5, [3]int{11, 11, 11}},
	} {
		t.Run(test.name, func(t *testing.T) {
			card := Card{ID: 4, Reps: 1, State: ReviewState, Interval: test.interval, Ease: test.ease}
			for i, rating := range [...]Rating{Hard, Good, Easy} {
				got, delay := nextScheduleWithConfig(card, rating, test.elapsed, 0.9, &fsrsWeights, test.config)
				if want := test.want[i]; got.State != ReviewState || got.Interval != want || delay != time.Duration(want)*intervalDay {
					t.Errorf("%v gives %+v with delay %v, want a %d-day review interval", rating, got, delay, want)
				}
			}
		})
	}
}

func TestSM2ReviewFuzzBounds(t *testing.T) {
	config := defaultSchedulerConfig()
	config.algorithm = "sm2"
	for _, test := range []struct {
		rating Rating
		lower  int
		upper  int
	}{
		{Hard, 11, 14},
		{Good, 22, 28},
		{Easy, 29, 36},
	} {
		lowest, highest := maxReviewInterval, 0
		for id := int64(1); id <= 256; id++ {
			card := Card{ID: id, Reps: 1, State: ReviewState, Interval: 10, Ease: 2.5}
			got, _ := nextScheduleWithConfig(card, test.rating, 10, 0.9, &fsrsWeights, config)
			lowest, highest = min(lowest, got.Interval), max(highest, got.Interval)
		}
		if lowest != test.lower || highest != test.upper {
			t.Errorf("%v fuzz spans [%d, %d], want [%d, %d]", test.rating, lowest, highest, test.lower, test.upper)
		}
	}
}

func TestSM2EaseChanges(t *testing.T) {
	config := defaultSchedulerConfig()
	config.algorithm, config.startingEase = "sm2", 2.8
	for _, test := range []struct {
		name   string
		rating Rating
		ease   float64
		want   float64
	}{
		{"Again decreases ease", Again, 2.5, 2.3},
		{"Hard decreases ease", Hard, 2.5, 2.35},
		{"Good preserves ease", Good, 2.5, 2.5},
		{"Easy increases ease", Easy, 2.5, 2.65},
		{"Again respects the floor", Again, 1.31, 1.30},
		{"Hard respects the floor", Hard, 1.31, 1.30},
		{"missing ease uses the starting ease", Good, 0, 2.8},
	} {
		t.Run(test.name, func(t *testing.T) {
			card := Card{State: ReviewState, Interval: 10, Ease: test.ease, Stability: 10, Difficulty: 5}
			got, _ := nextScheduleWithConfig(card, test.rating, 10, 0.9, &fsrsWeights, config)
			if math.Abs(got.Ease-test.want) > 1e-12 {
				t.Errorf("ease after %v = %v, want %v", test.rating, got.Ease, test.want)
			}
		})
	}
}

func TestSM2LapseIntervals(t *testing.T) {
	const rollover = 4
	config := defaultSchedulerConfig()
	config.algorithm, config.newInterval = "sm2", 0.25
	now := studyTime(15, 12, 0)
	card := Card{State: ReviewState, Interval: 18, Ease: 2.5, LastReview: now.AddDate(0, 0, -18)}
	failed, delay := scheduleCardWithConfig(card, Again, now, 0.9, rollover, &fsrsWeights, config)
	// 18 × .25 rounds from 4.5 to 5, even when there is still a learning step.
	if failed.State != Relearning || failed.Interval != 5 || failed.Lapses != 1 || delay != 10*time.Minute {
		t.Fatalf("lapsed card = %+v with delay %v, want five-day lapse with a 10-minute step", failed, delay)
	}
	for _, test := range []struct {
		rating    Rating
		wantState State
		wantDays  int
		wantDelay time.Duration
	}{
		{Again, Relearning, 1, 10 * time.Minute},
		{Hard, Relearning, 5, 15 * time.Minute},
		{Good, ReviewState, 5, 5 * intervalDay},
		{Easy, ReviewState, 6, 6 * intervalDay},
	} {
		got, delay := scheduleCardWithConfig(failed, test.rating, failed.Due, 0.9, rollover, &fsrsWeights, config)
		if got.State != test.wantState || got.Interval != test.wantDays || got.Lapses != 1 || got.Ease != failed.Ease || delay != test.wantDelay {
			t.Errorf("%v during relearning gives %+v with delay %v, want state %v, interval %d and delay %v", test.rating, got, delay, test.wantState, test.wantDays, test.wantDelay)
		}
	}
	config.relearnSteps = nil
	for _, test := range []struct {
		newInterval float64
		maximum     int
		wantDays    int
	}{
		{0.25, maxReviewInterval, 5},
		{0, maxReviewInterval, 1},
		{1, 3, 3},
	} {
		config.newInterval, config.maxInterval = test.newInterval, test.maximum
		got, delay := scheduleCardWithConfig(card, Again, now, 0.9, rollover, &fsrsWeights, config)
		if got.State != ReviewState || got.Step != 0 || got.Interval != test.wantDays || got.Lapses != 1 || delay != time.Duration(test.wantDays)*intervalDay {
			t.Errorf("lapse without steps at new interval %v and max %d = %+v with delay %v, want a %d-day review interval", test.newInterval, test.maximum, got, delay, test.wantDays)
		}
	}
}

func TestConfiguredLearningAndRelearningSteps(t *testing.T) {
	one := []time.Duration{2 * time.Minute}
	two := []time.Duration{time.Minute, 5 * time.Minute}
	three := []time.Duration{30 * time.Second, 2 * time.Minute, time.Hour}
	long := []time.Duration{3 * intervalDay}
	for _, algorithm := range []string{"fsrs", "sm2"} {
		t.Run(algorithm, func(t *testing.T) {
			for _, test := range []struct {
				name      string
				steps     []time.Duration
				state     State
				step      int
				rating    Rating
				wantState State
				wantStep  int
				wantDelay time.Duration
			}{
				{"new without steps Again", nil, New, 0, Again, ReviewState, 0, 0},
				{"new without steps Hard", nil, New, 0, Hard, ReviewState, 0, 0},
				{"new without steps Good", nil, New, 0, Good, ReviewState, 0, 0},
				{"new without steps Easy", nil, New, 0, Easy, ReviewState, 0, 0},
				{"empty steps with card already learning", nil, Learning, 2, Again, ReviewState, 0, 0},
				{"single step Again", one, New, 0, Again, Learning, 0, 2 * time.Minute},
				{"single step Hard", one, Learning, 0, Hard, Learning, 0, 3 * time.Minute},
				{"single step Good", one, New, 0, Good, ReviewState, 0, 0},
				{"single long step Hard", long, New, 0, Hard, Learning, 0, 4 * intervalDay},
				{"Hard on the first of three steps", three, Learning, 0, Hard, Learning, 0, 75 * time.Second},
				{"new Good skips the first step", three, New, 0, Good, Learning, 1, 2 * time.Minute},
				{"Hard repeats the middle step", three, Learning, 1, Hard, Learning, 1, 2 * time.Minute},
				{"Good advances to the third step", three, Learning, 1, Good, Learning, 2, time.Hour},
				{"Again returns to the first step", three, Learning, 2, Again, Learning, 0, 30 * time.Second},
				{"Good after the last step", three, Learning, 2, Good, ReviewState, 0, 0},
				{"Easy while still learning", three, Learning, 1, Easy, ReviewState, 0, 0},
				{"stored learning step past the end", three, Learning, 9, Hard, Learning, 2, time.Hour},
				{"lapse without relearning steps", nil, ReviewState, 0, Again, ReviewState, 0, 0},
				{"relearning steps removed", nil, Relearning, 1, Again, ReviewState, 0, 0},
				{"lapse with one relearning step", one, ReviewState, 0, Again, Relearning, 0, 2 * time.Minute},
				{"Hard on one relearning step", one, Relearning, 0, Hard, Relearning, 0, 3 * time.Minute},
				{"Good after one relearning step", one, Relearning, 0, Good, ReviewState, 0, 0},
				{"lapse with two relearning steps", two, ReviewState, 0, Again, Relearning, 0, time.Minute},
				{"Hard on the first relearning step", two, Relearning, 0, Hard, Relearning, 0, 3 * time.Minute},
				{"Good advances to the second relearning step", two, Relearning, 0, Good, Relearning, 1, 5 * time.Minute},
				{"Hard repeats the second relearning step", two, Relearning, 1, Hard, Relearning, 1, 5 * time.Minute},
				{"Again returns to the first relearning step", two, Relearning, 1, Again, Relearning, 0, time.Minute},
				{"Easy skips the second relearning step", two, Relearning, 0, Easy, ReviewState, 0, 0},
				{"stored relearning step past the end", two, Relearning, 9, Good, ReviewState, 0, 0},
			} {
				t.Run(test.name, func(t *testing.T) {
					config := defaultSchedulerConfig()
					config.algorithm, config.learnSteps, config.relearnSteps = algorithm, test.steps, test.steps
					card := Card{State: test.state, Step: test.step}
					if test.state == ReviewState || test.state == Relearning {
						card.Interval, card.Stability, card.Difficulty = 4, 4, 5
					}
					got, delay := nextScheduleWithConfig(card, test.rating, 0, 0.9, &fsrsWeights, config)
					if got.State != test.wantState || got.Step != test.wantStep {
						t.Errorf("next state %v step %d, want state %v step %d", got.State, got.Step, test.wantState, test.wantStep)
					}
					if got.State == ReviewState {
						if got.Interval < 1 || delay != time.Duration(got.Interval)*intervalDay {
							t.Errorf("review delay %v disagrees with interval %d", delay, got.Interval)
						}
					} else if delay != test.wantDelay {
						t.Errorf("step delay %v, want %v", delay, test.wantDelay)
					}
				})
			}
		})
	}
}

func TestSM2UpdatesFSRSMemory(t *testing.T) {
	config := defaultSchedulerConfig()
	config.algorithm = "sm2"
	for _, card := range []Card{
		{State: New},
		{State: Learning, Stability: 2, Difficulty: 4},
		{State: ReviewState, Interval: 10, Ease: 2, Stability: 10, Difficulty: 5},
		{State: Relearning, Interval: 3, Ease: 2, Stability: 3, Difficulty: 5},
	} {
		for _, rating := range Ratings {
			want, _ := nextSchedule(card, rating, 2, 0.9, &fsrsWeights)
			got, _ := nextScheduleWithConfig(card, rating, 2, 0.9, &fsrsWeights, config)
			if got.Stability != want.Stability || got.Difficulty != want.Difficulty || want.Ease != card.Ease {
				t.Errorf("state %v rating %v: SM-2 memory = (%v, %v), FSRS memory = (%v, %v), FSRS ease before and after = %v and %v", card.State, rating, got.Stability, got.Difficulty, want.Stability, want.Difficulty, card.Ease, want.Ease)
			}
		}
	}
}

func TestFSRSConfiguredMaximumInterval(t *testing.T) {
	config := defaultSchedulerConfig()
	config.maxInterval, config.relearnSteps = 1, nil
	card := Card{ID: 17, Reps: 3, State: ReviewState, Interval: 20, Stability: 20, Difficulty: 5}
	for _, rating := range Ratings {
		got, delay := nextScheduleWithConfig(card, rating, 20, 0.9, &fsrsWeights, config)
		if got.State != ReviewState || got.Interval != 1 || delay != intervalDay {
			t.Errorf("%v gives %+v with delay %v, want a one-day review", rating, got, delay)
		}
	}
}

func TestStudySchedulingSettingsPreviewsAndUndo(t *testing.T) {
	l := importStudyFixture(t, "")
	now := studyTime(15, 12, 0)
	deck := studyDeck(t, l, "日语")
	setStudySetting(t, l, "algorithm", "sm2")
	setStudySetting(t, l, "learn_steps", "30秒 2分钟 1小时")
	setStudySetting(t, l, "relearn_steps", "")
	setStudySetting(t, l, "new_interval", "0.5")
	setStudySetting(t, l, "starting_ease", "3")
	wantNew := [4]Preview{
		{Again, 30 * time.Second, "30秒"},
		{Hard, 75 * time.Second, "1.3分钟"},
		{Good, 2 * time.Minute, "2分钟"},
		{Easy, 4 * intervalDay, "4天"},
	}
	newPreview, reviewPreview := l.SamplePreviews(now, 20)
	if newPreview != wantNew {
		t.Errorf("SamplePreviews new = %+v, want %+v", newPreview, wantNew)
	}
	if reviewPreview[Again-1] != (Preview{Again, 10 * intervalDay, "10天"}) {
		t.Errorf("SamplePreviews lapse = %+v, want 10 days", reviewPreview[Again-1])
	}
	// Due today, a 20-day card at 3 ease has a 60-day Good candidate before fuzz.
	if got := reviewPreview[Good-1].Interval / intervalDay; got < 55 || got > 65 {
		t.Errorf("SamplePreviews review Good = %d days, want 55–65", got)
	}
	newCard := requireStudyCard(t, l, deck, now)
	if newCard.Card.State != New || newCard.Previews != wantNew {
		t.Fatalf("NextCard new state = %v, previews = %+v, want %+v", newCard.Card.State, newCard.Previews, wantNew)
	}
	id := newCard.Card.ID
	answerStudyCard(t, l, id, Easy, now)
	before := l.Cards[l.cardIndex(id)]
	if before.Interval != 4 || before.Ease != 3 || before.Stability != fsrsWeights[Easy-1] {
		t.Fatalf("card after its Easy preview was answered = %+v, want four days at starting ease and FSRS memory", before)
	}
	review := requireStudyCard(t, l, deck, before.Due)
	if got := review.Previews[Again-1]; got != (Preview{Again, 2 * intervalDay, "2天"}) {
		t.Errorf("NextCard review lapse = %+v, want 2 days", got)
	}
	answerStudyCard(t, l, id, Again, before.Due)
	if got := l.Cards[l.cardIndex(id)]; got.State != ReviewState || got.Interval != 2 || got.Lapses != 1 {
		t.Errorf("card after its Again preview was answered = %+v, want a two-day review lapse", got)
	}
	if l.History().Reviews() != 1 {
		t.Error("the SM-2 lapse did not appear in fitting history")
	}
	setStudySetting(t, l, "algorithm", "fsrs")
	undoStudyCard(t, l, id, true)
	if got := l.Cards[l.cardIndex(id)]; got != before || l.History().Reviews() != 0 {
		t.Fatalf("undo after switching algorithms restored %+v, want %+v and no later-day history", got, before)
	}
	fsrsCard, delay := scheduleCard(before, Good, before.Due, 0.9, 4, &fsrsWeights)
	if got := requireStudyCard(t, l, deck, before.Due).Previews[Good-1].Interval; got != delay {
		t.Errorf("Good preview after switching to FSRS = %v, want %v", got, delay)
	}
	answerStudyCard(t, l, id, Good, before.Due)
	if got := l.Cards[l.cardIndex(id)]; got != fsrsCard || got.Ease != 3 {
		t.Errorf("FSRS answer after switching restored %+v, want %+v at the saved ease", got, fsrsCard)
	}
}
