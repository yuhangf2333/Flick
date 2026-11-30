package library

import (
	"fmt"
	"math"
	"time"
)

const (
	maxReviewInterval = 36_500
	minStability      = 0.001
	secondsPerDay     = 86_400
	intervalDay       = secondsPerDay * time.Second
)

// Params are FSRS-6's 21 parameters.
type Params [21]float64

var fsrsWeights = Params{
	0.212, 1.2931, 2.3065, 8.2956, 6.4133, 0.8334, 3.0194, 0.001, 1.8722, 0.1666, 0.796, 1.4835,
	0.0614, 0.2629, 1.6483, 0.6014, 1.8729, 0.5425, 0.0912, 0.0658, 0.1542,
}

// FSRS-rs uses these bounds with short-term scheduling and one relearning step.
var (
	paramsMin = Params{0.001, 0.001, 0.001, 0.001, 1, 0.001, 0.001, 0.001, 0, 0, 0.001, 0.001, 0.001, 0.001, 0, 0, 1, 0, 0, 0.01, 0.1}
	paramsMax = Params{100, 100, 100, 100, 10, 4, 4, 0.75, 4.5, 0.8, 3.5, 5, 0.25, 0.9, 4, 1, 6, 2, 2, 0.8, 0.8}
)

// DefaultParams returns the FSRS-6 defaults used before a fit is installed.
func DefaultParams() Params { return fsrsWeights }

// Valid reports whether every parameter is finite and within FSRS-rs's bounds.
func (p Params) Valid() bool {
	for i, value := range p {
		if !(paramsMin[i] <= value && value <= paramsMax[i]) {
			return false
		}
	}
	return true
}

type memoryState struct {
	stability  float64
	difficulty float64
}

func decayAndFactor(weights *Params) (decay, factor float64) {
	decay = -weights[20]
	return decay, math.Pow(0.9, 1/decay) - 1
}

func retrievability(stability float64, elapsedDays int64, weights *Params) float64 {
	decay, factor := decayAndFactor(weights)
	return math.Pow(1+factor*float64(elapsedDays)/stability, decay)
}

func intervalAtRetention(stability, retention float64, weights *Params) float64 {
	decay, factor := decayAndFactor(weights)
	return stability * (math.Pow(retention, 1/decay) - 1) / factor
}

func initialDifficulty(grade float64, w *Params) float64 {
	return w[4] + 1 - math.Exp(w[5]*(grade-1))
}

func updateMemory(memory memoryState, rating Rating, elapsedDays int64, w *Params) memoryState {
	grade := float64(rating)
	if memory.stability == 0 {
		return memoryState{w[rating-1], max(1, min(10, initialDifficulty(grade, w)))}
	}

	s := max(minStability, min(maxReviewInterval, memory.stability))
	d := max(1, min(10, memory.difficulty))
	var stability float64
	if elapsedDays == 0 {
		increase := math.Exp(w[17]*(grade-3+w[18])) * math.Pow(s, -w[19])
		// As fsrs-rs 5.1.0 (Anki 25.09) has it: a same-day 记得 or 简单
		// never lowers stability, a same-day 模糊 can. py-fsrs 6.3.4 also
		// floors 模糊; the fit follows fsrs-rs, and so does scheduling.
		if rating >= Good {
			increase = max(1, increase)
		}
		stability = s * increase
	} else {
		forgotten := 1 - retrievability(s, elapsedDays, w)
		if rating == Again {
			afterLapse := w[11] * math.Pow(d, -w[12]) * (math.Pow(s+1, w[13]) - 1) * math.Exp(w[14]*forgotten)
			stability = min(afterLapse, s/math.Exp(w[17]*w[18]))
		} else {
			multiplier := 1.0
			switch rating {
			case Hard:
				multiplier = w[15]
			case Easy:
				multiplier = w[16]
			}
			gain := math.Exp(w[8]) * (11 - d) * math.Pow(s, -w[9]) * math.Expm1(w[10]*forgotten) * multiplier
			stability = s * (1 + gain)
		}
	}
	difficulty := d - w[6]*(grade-3)*(10-d)/9
	difficulty = w[7]*initialDifficulty(4, w) + (1-w[7])*difficulty
	return memoryState{
		stability:  max(minStability, min(maxReviewInterval, stability)),
		difficulty: max(1, min(10, difficulty)),
	}
}

func memoryFromSM2(interval int, ease float64, w *Params) memoryState {
	// At Anki's default historical retention of 0.9, stability is the SM-2 interval.
	stability := max(float64(interval), minStability)
	growth := math.Exp(w[8]) * math.Pow(stability, -w[9]) * math.Expm1(0.1*w[10])
	return memoryState{stability, max(1, min(10, 11-(ease-1)/growth))}
}

func cardMemory(card Card, w *Params) memoryState {
	if card.State == New {
		return memoryState{}
	}
	if card.Stability > 0 && card.Difficulty >= 1 && card.Difficulty <= 10 {
		return memoryState{card.Stability, card.Difficulty}
	}
	if card.State == ReviewState || card.State == Relearning {
		ease := card.Ease
		if ease <= 0 {
			ease = 2.5
		}
		return memoryFromSM2(max(1, card.Interval), ease, w)
	}
	return memoryState{}
}

func lastReview(card Card) time.Time {
	if card.LastReview.IsZero() && card.State == ReviewState && !card.Due.IsZero() {
		// Libraries saved before LastReview was recorded still have an Anki due date.
		interval := max(0, min(math.MaxUint32, int64(card.Interval)))
		return time.Unix(card.Due.Unix()-interval*secondsPerDay, int64(card.Due.Nanosecond()))
	}
	return card.LastReview
}

func elapsedStudyDays(last, today time.Time, rollover int) int64 {
	if last.IsZero() {
		return 0
	}
	return max(0, (today.Unix()-studyDate(last, rollover).Unix())/secondsPerDay)
}

// scheduleCardWithConfig advances a copy of the card. The returned interval is
// nominal because a review's due time advances by local study days.
func scheduleCardWithConfig(card Card, rating Rating, now time.Time, retention float64, rollover int, w *Params, config schedulerConfig) (Card, time.Duration) {
	today := studyDate(now, rollover)
	elapsed := elapsedStudyDays(lastReview(card), today, rollover)
	next, delay := nextScheduleWithConfig(card, rating, elapsed, retention, w, config)
	if next.State == ReviewState {
		next.Due = dayStart(today.AddDate(0, 0, next.Interval), rollover)
	} else {
		next.Due = now.Add(delay)
	}
	if next.Reps < math.MaxInt {
		next.Reps++
	}
	if card.State == ReviewState && rating == Again && next.Lapses < math.MaxInt {
		next.Lapses++
	}
	next.LastReview = now
	return next, delay
}

func nextScheduleWithConfig(card Card, rating Rating, elapsedDays int64, retention float64, w *Params, config schedulerConfig) (Card, time.Duration) {
	useSM2 := config.algorithm == "sm2"
	useGapSchedule := len(config.ladder) > 0 || config.algorithm == "fixed"
	updateEase := (useSM2 || useGapSchedule) && (card.State == ReviewState || card.State == Relearning)
	if updateEase && card.Ease <= 0 {
		card.Ease = config.startingEase
	}
	ease := card.Ease
	// Keep FSRS memory current with every scheduling algorithm.
	previousMemory := cardMemory(card, w)
	memory := updateMemory(previousMemory, rating, elapsedDays, w)
	card.Stability, card.Difficulty = memory.stability, memory.difficulty
	if updateEase {
		card.Ease = sm2AnswerEase(ease, card.State, rating)
	}
	if useGapSchedule {
		return scheduleGap(card, rating, config)
	}

	switch card.State {
	case New, Learning:
		if step, delay := nextLearningStep(config.learnSteps, card.Step, rating); delay > 0 {
			card.State, card.Step, card.Interval = Learning, step, 0
			return card, delay
		}
	case ReviewState, Relearning:
		if rating == Again {
			lapse := float64(card.Interval)
			if !useSM2 {
				lapse = intervalAtRetention(memory.stability, retention, w)
			} else if card.State == ReviewState || len(config.relearnSteps) > 0 {
				lapse *= config.newInterval
			}
			card.Interval = int(max(1, min(float64(config.maxInterval), math.Round(lapse))))
			card.State = Relearning
		}
		if card.State == Relearning {
			if step, delay := nextLearningStep(config.relearnSteps, card.Step, rating); delay > 0 {
				card.Step = step
				return card, delay
			}
		}
	}

	switch {
	case card.State == Relearning && rating == Again:
		// With no steps, the lapse interval is already the next review interval.
	case !useSM2:
		card.Interval = fsrsReviewInterval(card, rating, elapsedDays, retention, w, previousMemory, config.maxInterval)
	case card.State == ReviewState:
		card.Interval = sm2ReviewInterval(card, rating, elapsedDays, ease, config)
	case card.State == Relearning:
		card.Interval = max(1, min(card.Interval, config.maxInterval))
		if rating == Easy {
			card.Interval++
		}
	default:
		card.Ease = config.startingEase
		card.Interval = config.graduatingInterval
		if rating == Easy {
			goodMinimum := config.graduatingInterval + 1
			if _, delay := nextLearningStep(config.learnSteps, card.Step, Good); delay > 0 {
				// If Good is still learning, Easy need only match its delay.
				goodMinimum = int((delay + intervalDay - 1) / intervalDay)
			}
			card.Interval = max(config.easyInterval, goodMinimum)
		}
	}
	card.Interval = max(1, min(card.Interval, config.maxInterval))
	card.State, card.Step = ReviewState, 0
	return card, time.Duration(card.Interval) * intervalDay
}

func scheduleGap(card Card, rating Rating, config schedulerConfig) (Card, time.Duration) {
	delay := config.fixedGaps[rating-1]
	if len(config.ladder) > 0 {
		stage := 0
		if rating != Again {
			stage = max(0, ladderStage(card, config.ladder)+int(rating-Hard))
		}
		delay = config.ladder[min(stage, len(config.ladder)-1)]
	}
	card.Step = 0
	if delay < intervalDay {
		card.State, card.Interval = Learning, 0
		return card, delay
	}

	if card.State == New || card.State == Learning {
		card.Ease = config.startingEase
	}
	days := float64(delay) / float64(intervalDay)
	interval := min(int(math.Round(days)), config.maxInterval)
	card.State, card.Interval = ReviewState, interval
	return card, time.Duration(interval) * intervalDay
}

// ladderStage returns -1 for a card without a prior scheduled gap.
func ladderStage(card Card, ladder []time.Duration) int {
	var gap float64
	switch {
	case card.State == ReviewState || (card.State == Relearning && card.Interval > 0):
		// Review due times are anchored to the start of a study day.
		gap = float64(card.Interval) * float64(intervalDay)
	case card.State == Learning || card.State == Relearning:
		last := lastReview(card)
		if !card.Due.IsZero() && !last.IsZero() {
			gap = float64(card.Due.Sub(last))
		}
	}
	if gap <= 0 {
		return -1
	}
	stage, distance := 0, math.Inf(1)
	for i, step := range ladder {
		// Minimizing this ratio is equivalent to minimizing log-scale distance.
		stepDistance := max(gap/float64(step), float64(step)/gap)
		if stepDistance < distance {
			stage, distance = i, stepDistance
		}
	}
	return stage
}

// A zero delay means the answer graduates instead of scheduling another step.
func nextLearningStep(steps []time.Duration, current int, rating Rating) (int, time.Duration) {
	if len(steps) == 0 {
		return 0, 0
	}
	step := max(0, min(current, len(steps)-1))
	switch rating {
	case Again:
		return 0, steps[0]
	case Hard:
		if step > 0 {
			return step, steps[step]
		}
		if len(steps) == 1 {
			return 0, min(steps[0]*3/2, steps[0]+intervalDay)
		}
		return 0, (steps[0] + steps[1]) / 2
	case Good:
		if step+1 < len(steps) {
			return step + 1, steps[step+1]
		}
	}
	return 0, 0
}

func sm2AnswerEase(ease float64, state State, rating Rating) float64 {
	if state == ReviewState {
		switch rating {
		case Again:
			ease -= 0.20
		case Hard:
			ease -= 0.15
		case Easy:
			ease += 0.15
		}
	}
	return max(1.30, ease)
}

func sm2ReviewInterval(card Card, rating Rating, elapsedDays int64, ease float64, config schedulerConfig) int {
	interval := float64(max(1, card.Interval))
	late := max(0, float64(elapsedDays)-interval)
	fuzz := fuzzFactor(card.ID, card.Reps)
	fuzzed := func(days float64, minimum int) int {
		return fuzzReviewInterval(days*config.intervalModifier, minimum, config.maxInterval, fuzz)
	}
	hardMin := 1
	if config.hardInterval > 1 {
		hardMin = min(card.Interval, config.maxInterval) + 1
	}
	hard := fuzzed(interval*config.hardInterval, hardMin)
	if rating == Hard {
		return hard
	}
	good := fuzzed((interval+late/2)*ease, hard+1)
	if rating == Good {
		return good
	}
	return fuzzed((interval+late)*ease*config.easyBonus, good+1)
}

func fsrsReviewInterval(card Card, rating Rating, elapsedDays int64, retention float64, w *Params, previousMemory memoryState, maximum int) int {
	fuzz := fuzzFactor(card.ID, card.Reps)
	intervalFor := func(other Rating) float64 {
		if rating == other {
			return intervalAtRetention(card.Stability, retention, w)
		}
		otherMemory := updateMemory(previousMemory, other, elapsedDays, w)
		return intervalAtRetention(otherMemory.stability, retention, w)
	}
	if card.State == ReviewState {
		// Preserve Anki's ordered passing intervals and prevent fuzz from reversing growth.
		previous := 0
		for _, other := range [...]Rating{Hard, Good, Easy} {
			candidate := intervalFor(other)
			growthMin := 1
			if math.Round(candidate) > float64(card.Interval) {
				growthMin = min(card.Interval, maximum) + 1
			}
			previous = fuzzReviewInterval(candidate, max(growthMin, previous+1), maximum, fuzz)
			if rating == other {
				break
			}
		}
		return previous
	}
	minimum := 1
	if rating == Easy {
		minimum = fuzzReviewInterval(intervalFor(Good), 1, maximum, fuzz) + 1
	}
	return fuzzReviewInterval(math.Round(intervalFor(rating)), minimum, maximum, fuzz)
}

func fuzzFactor(cardID int64, reviewCount int) float64 {
	// SplitMix64 seeded with Anki's card ID plus the repetition count.
	seed := uint64(cardID) + uint64(max(0, min(math.MaxUint32, int64(reviewCount)))) + 0x9e3779b97f4a7c15
	seed = (seed ^ (seed >> 30)) * 0xbf58476d1ce4e5b9
	seed = (seed ^ (seed >> 27)) * 0x94d049bb133111eb
	return float64((seed^(seed>>31))>>11) / (1 << 53)
}

func fuzzReviewInterval(days float64, minimum, maximum int, fuzz float64) int {
	minimum = min(minimum, maximum)
	days = max(float64(minimum), min(float64(maximum), days))
	delta := 0.0
	if days >= 2.5 {
		delta = 1 + (min(days, 7)-2.5)*0.15 + max(0, min(days, 20)-7)*0.1 + max(0, days-20)*0.05
	}
	lower := max(minimum, min(maximum, int(math.Round(days-delta))))
	upper := max(minimum, min(maximum, int(math.Round(days+delta))))
	if upper == lower && upper >= 3 && upper < maximum {
		upper++
	}
	return lower + int(fuzz*float64(upper-lower+1))
}

func intervalLabel(delay time.Duration) string {
	unit, label := time.Second, "秒"
	for _, choice := range [...]struct {
		unit  time.Duration
		label string
	}{
		{365 * intervalDay, "年"},
		{30 * intervalDay, "个月"},
		{intervalDay, "天"},
		{time.Hour, "小时"},
		{time.Minute, "分钟"},
	} {
		if delay >= choice.unit {
			unit, label = choice.unit, choice.label
			break
		}
	}
	tenths := int64(math.Round(10 * float64(delay) / float64(unit)))
	if tenths%10 == 0 {
		return fmt.Sprintf("%d%s", tenths/10, label)
	}
	return fmt.Sprintf("%d.%d%s", tenths/10, tenths%10, label)
}
