package library

import (
	"testing"
	"time"
)

func TestLadderRatings(t *testing.T) {
	const ladder = "5m 30m 12h 1d 2d"
	gaps := [...]time.Duration{5 * time.Minute, 30 * time.Minute, 12 * time.Hour, intervalDay, 2 * intervalDay}
	now := studyTime(15, 2, 0)
	for algorithm, key := range map[string]string{"ebbinghaus": "ebbinghaus_steps", "leitner": "leitner_boxes"} {
		t.Run(algorithm, func(t *testing.T) {
			config := schedulerConfigFor(map[string]string{key: ladder}, algorithm)
			for _, test := range []struct {
				name   string
				stage  int
				wanted [4]int
			}{
				{"new", -1, [4]int{0, 0, 0, 1}},
				{"first", 0, [4]int{0, 0, 1, 2}},
				{"middle", 2, [4]int{0, 2, 3, 4}},
				{"last", 4, [4]int{0, 4, 4, 4}},
			} {
				t.Run(test.name, func(t *testing.T) {
					card := Card{ID: 5}
					if test.stage >= 0 {
						card.State, card.Step = Learning, 9
						gap := gaps[test.stage]
						if gap >= intervalDay {
							card.State, card.Interval = ReviewState, int(gap/intervalDay)
						}
						card.Due, card.LastReview = now, now.Add(-gap)
					}
					for i, rating := range Ratings {
						got, delay := scheduleCardWithConfig(card, rating, now, 0.9, 4, &fsrsWeights, config)
						wantDelay := gaps[test.wanted[i]]
						wantState, wantDue := Learning, now.Add(wantDelay)
						if wantDelay >= intervalDay {
							wantState, wantDue = ReviewState, studyTime(14+int(wantDelay/intervalDay), 4, 0)
						}
						if delay != wantDelay || got.State != wantState || !got.Due.Equal(wantDue) || got.Step != 0 {
							t.Errorf("%s scheduled state %d, due %v, step %d, delay %v; want state %d, due %v, step 0, delay %v",
								rating.Label(), got.State, got.Due, got.Step, delay, wantState, wantDue, wantDelay)
						}
					}
				})
			}
		})
	}
}

func TestLadderProgressByStudyHour(t *testing.T) {
	const rollover = 4
	for _, test := range []struct {
		algorithm string
		gaps      []time.Duration
	}{
		{"ebbinghaus", []time.Duration{5 * time.Minute, 30 * time.Minute, 12 * time.Hour,
			intervalDay, 2 * intervalDay, 4 * intervalDay, 7 * intervalDay, 15 * intervalDay, 30 * intervalDay, 30 * intervalDay}},
		{"leitner", []time.Duration{intervalDay, 2 * intervalDay, 4 * intervalDay, 8 * intervalDay, 16 * intervalDay, 16 * intervalDay}},
	} {
		config := schedulerConfigFor(nil, test.algorithm)
		for _, hour := range []int{22, 3, 10} {
			start := studyTime(15, hour, 0)
			t.Run(test.algorithm+"/"+start.Format("15:04"), func(t *testing.T) {
				card := Card{ID: 5}
				now := start
				for i, want := range test.gaps {
					var delay time.Duration
					card, delay = scheduleCardWithConfig(card, Good, now, 0.9, rollover, &fsrsWeights, config)
					if delay != want {
						t.Fatalf("answer %d at %v scheduled a gap of %v, want %v", i+1, now, delay, want)
					}
					due := card.Due.In(time.Local)
					if want >= intervalDay && (card.State != ReviewState || card.Interval != int(want/intervalDay) || due.Hour() != rollover) {
						t.Fatalf("answer %d scheduled %+v, want a %v review due at rollover", i+1, card, want)
					}
					// Review at the first occurrence of the chosen hour on or after Due.
					year, month, day := due.Date()
					now = time.Date(year, month, day, hour, 0, 0, 0, time.Local)
					if now.Before(due) {
						now = now.AddDate(0, 0, 1)
					}
				}
			})
		}
	}
}

func TestLadderStageFromStoredFuzzedInterval(t *testing.T) {
	config := schedulerConfigFor(nil, "ebbinghaus")
	for _, interval := range []int{14, 17} {
		card := Card{State: ReviewState, Interval: interval}
		if stage := ladderStage(card, config.ladder); stage != 7 {
			t.Errorf("%dd interval mapped to stage %d, want stage 7 (15d)", card.Interval, stage)
		}
	}
}

func TestLadderStageFromPreviousAlgorithm(t *testing.T) {
	start := studyTime(15, 20, 0)
	ladder := schedulerConfigFor(map[string]string{"leitner_boxes": "12h 1d 3d"}, "leitner").ladder
	for _, algorithm := range []string{"fsrs", "sm2"} {
		t.Run(algorithm, func(t *testing.T) {
			previous := schedulerConfigFor(map[string]string{"max_interval": "2"}, algorithm)
			card, _ := scheduleCardWithConfig(Card{ID: 8}, Easy, start, 0.9, 4, &fsrsWeights, previous)
			if card.State != ReviewState || card.Interval != 2 {
				t.Fatalf("previous algorithm scheduled %+v, want a two-day review", card)
			}
			// The two study days translate to 32 clock hours. Only the stored
			// two-day interval is closer to three days than one in log space.
			if stage := ladderStage(card, ladder); stage != 2 {
				t.Errorf("switched to ladder stage %d, want stage 2 (3d)", stage)
			}
			card.LastReview = time.Time{}
			if stage := ladderStage(card, ladder); stage != 2 {
				t.Errorf("older card with no LastReview mapped to stage %d, want stage 2 (3d)", stage)
			}
		})
	}
}

func TestLadderStageFromRelearning(t *testing.T) {
	ladder := []time.Duration{10 * time.Minute, intervalDay, 2 * intervalDay}
	now := studyTime(15, 22, 0)
	card := Card{State: Relearning, Interval: 2, LastReview: now, Due: now.Add(10 * time.Minute)}
	if stage := ladderStage(card, ladder); stage != 2 {
		t.Errorf("relearning card with a stored interval mapped to stage %d, want stage 2 (2d)", stage)
	}
	card.Interval = 0
	if stage := ladderStage(card, ladder); stage != 0 {
		t.Errorf("relearning card with a stored step mapped to stage %d, want stage 0 (10m)", stage)
	}
}

func TestEditedLadderUsesExistingGap(t *testing.T) {
	l := importStudyFixture(t, "")
	deck := studyDeck(t, l, "日语")
	setStudySetting(t, l, "algorithm", "ebbinghaus")
	setStudySetting(t, l, "ebbinghaus_steps", "5m 35m 3h")
	now := studyTime(15, 12, 0)
	card := requireStudyCard(t, l, deck, now).Card
	answerStudyCard(t, l, card.ID, Easy, now)
	setStudySetting(t, l, "ebbinghaus_steps", "5m 15m 1h 2h")
	// 35m is closer to 1h in log space, and closer to 15m in linear space.
	now = now.Add(35 * time.Minute)
	preview := requireStudyCard(t, l, deck, now).Previews[Hard-1]
	if preview.Interval != time.Hour {
		t.Fatalf("Hard preview after editing the ladder = %v, want 1h", preview.Interval)
	}
	answerStudyCard(t, l, card.ID, Hard, now)
	if got := l.Cards[l.cardIndex(card.ID)].Due; !got.Equal(now.Add(time.Hour)) {
		t.Errorf("Hard due after editing the ladder = %v, want one hour later", got)
	}
}

func TestFixedIntervals(t *testing.T) {
	now := studyTime(15, 3, 55)
	defaultConfig := schedulerConfigFor(nil, "fixed")
	for i, gap := range [...]time.Duration{10 * time.Minute, intervalDay, 3 * intervalDay, 7 * intervalDay} {
		card := Card{ID: 5, State: ReviewState, Interval: 21, Lapses: 3}
		rating := Ratings[i]
		got, delay := scheduleCardWithConfig(card, rating, now, 0.9, 4, &fsrsWeights, defaultConfig)
		wantState, wantInterval, wantDue, wantLapses := Learning, 0, now.Add(gap), card.Lapses
		if rating == Again {
			wantLapses++
		}
		if gap >= intervalDay {
			wantState = ReviewState
			wantInterval = int(gap / intervalDay)
			wantDue = studyTime(14+wantInterval, 4, 0)
		}
		if delay != gap || got.State != wantState || got.Interval != wantInterval || !got.Due.Equal(wantDue) || got.Lapses != wantLapses {
			t.Errorf("%s scheduled %+v with delay %v; want state %d, interval %d, due %v, %d lapses and delay %v",
				rating.Label(), got, delay, wantState, wantInterval, wantDue, wantLapses, gap)
		}
	}
	for _, algorithm := range []string{"ebbinghaus", "leitner", "fixed"} {
		config := schedulerConfigFor(map[string]string{
			"max_interval": "2", "ebbinghaus_steps": "7d", "leitner_boxes": "7d", "fixed_easy": "7d",
		}, algorithm)
		got, delay := scheduleCardWithConfig(Card{ID: 5}, Easy, now, 0.9, 4, &fsrsWeights, config)
		if got.State != ReviewState || got.Interval != 2 || delay != 2*intervalDay || !got.Due.Equal(studyTime(16, 4, 0)) {
			t.Errorf("%s with max_interval=2 scheduled %+v with delay %v; want a two-day review", algorithm, got, delay)
		}
	}
}

func TestGapReviewRoundsToNearestDay(t *testing.T) {
	config := schedulerConfigFor(map[string]string{"fixed_again": "1.25d", "fixed_hard": "2.49d", "fixed_good": "2.5d"}, "fixed")
	for i, days := range [...]int{1, 2, 3} {
		rating := Ratings[i]
		got, delay := nextScheduleWithConfig(Card{ID: 5}, rating, 0, 0.9, &fsrsWeights, config)
		if got.State != ReviewState || got.Interval != days || delay != time.Duration(days)*intervalDay {
			t.Errorf("%v gap %v scheduled state %v, interval %d and delay %v; want a %d-day review", rating, config.fixedGaps[i], got.State, got.Interval, delay, days)
		}
	}
}

func TestConfiguredReviewGapsAreExactAcrossCards(t *testing.T) {
	now := studyTime(15, 22, 0)
	for _, test := range []struct {
		algorithm string
		rating    Rating
		days      int
		label     string
	}{
		{"fixed", Good, 3, "3天"},
		{"fixed", Easy, 7, "7天"},
		{"ebbinghaus", Good, 15, "15天"},
	} {
		config := schedulerConfigFor(nil, test.algorithm)
		want := Preview{Rating: test.rating, Interval: time.Duration(test.days) * intervalDay, Label: test.label}
		wantDue := studyTime(15+test.days, 4, 0)
		for _, id := range []int64{5, 23, 42} {
			card := Card{ID: id, State: ReviewState, Interval: 7, Due: studyTime(15, 4, 0), LastReview: now.AddDate(0, 0, -7)}
			preview := schedulePreviews(card, now, 0.9, 4, &fsrsWeights, config)[test.rating-1]
			if preview != want {
				t.Errorf("%s card %d preview = %+v, want %+v", test.algorithm, id, preview, want)
			}
			got, _ := scheduleCardWithConfig(card, test.rating, now, 0.9, 4, &fsrsWeights, config)
			if got.State != ReviewState || got.Interval != test.days || !got.Due.Equal(wantDue) {
				t.Errorf("%s card %d scheduled state %v, interval %d and due %v; want a %d-day review due %v", test.algorithm, id, got.State, got.Interval, got.Due, test.days, wantDue)
			}
		}
	}
}

func TestGapSchedulesKeepSM2MemoryAndEase(t *testing.T) {
	settings := map[string]string{"starting_ease": "3.1", "learn_steps": "1d", "relearn_steps": "1d"}
	sm2 := schedulerConfigFor(nil, "sm2")
	for _, algorithm := range []string{"ebbinghaus", "leitner", "fixed"} {
		config := schedulerConfigFor(settings, algorithm)
		for _, card := range []Card{
			{State: ReviewState, Interval: 18, Difficulty: 5, Stability: 8, Ease: 2.9},
			{State: ReviewState, Interval: 18},
			{State: Relearning, Interval: 3, Difficulty: 6, Stability: 4, Ease: 2.3},
		} {
			for _, rating := range Ratings {
				want, _ := nextScheduleWithConfig(card, rating, 10, 0.9, &fsrsWeights, sm2)
				got, _ := nextScheduleWithConfig(card, rating, 10, 0.9, &fsrsWeights, config)
				if got.Stability != want.Stability || got.Difficulty != want.Difficulty || got.Ease != want.Ease {
					t.Errorf("%s state %d %s kept (%v, %v, %v); want SM-2 memory and ease (%v, %v, %v)",
						algorithm, card.State, rating.Label(), got.Stability, got.Difficulty, got.Ease, want.Stability, want.Difficulty, want.Ease)
				}
			}
		}
		if got, _ := nextScheduleWithConfig(Card{}, Again, 0, 0.9, &fsrsWeights, config); got.State == ReviewState && got.Ease != 2.5 {
			t.Errorf("%s initialized review ease to %v; want 2.5", algorithm, got.Ease)
		}
	}
}
