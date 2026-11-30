package library

import "math"

// optimizerModel follows the fsrs-rs 5.1.0 model used for fitting and evaluation.
type optimizerModel struct {
	p                       Params
	decay, factor           float64
	factorLogDerivative     float64
	easyDifficulty, easyExp float64
	growth, lapseLimit      float64
}

func makeOptimizerModel(p Params) optimizerModel {
	logRetention := math.Log(0.9)
	factor := math.Expm1(-logRetention / p[20])
	easyExp := math.Exp(3 * p[5])
	return optimizerModel{
		p: p, decay: p[20], factor: factor,
		factorLogDerivative: logRetention * (1 + factor) / (factor * p[20] * p[20]),
		easyDifficulty:      p[4] + 1 - easyExp, easyExp: easyExp,
		growth: math.Exp(p[8]), lapseLimit: math.Exp(-p[17] * p[18]),
	}
}

func (m *optimizerModel) recall(stability float64, days int64) float64 {
	return math.Exp(-m.decay * math.Log1p(m.factor*float64(days)/stability))
}

func (m *optimizerModel) recallPartials(stability float64, days int64) (r, dS, dDecay float64) {
	amount := m.factor * float64(days) / stability
	logBase := math.Log1p(amount)
	r = math.Exp(-m.decay * logBase)
	share := amount / (1 + amount)
	return r, r * m.decay * share / stability, r * (-logBase - m.decay*m.factorLogDerivative*share)
}

func (m *optimizerModel) initial(rating Rating) (memoryState, float64) {
	e := math.Exp(m.p[5] * float64(rating-1))
	return memoryState{m.p[rating-1], m.p[4] + 1 - e}, e
}

func (m *optimizerModel) advance(memory memoryState, review historyReview) memoryState {
	if memory.stability == 0 {
		initial, _ := m.initial(review.rating)
		initial.difficulty = max(1, min(10, initial.difficulty))
		return initial
	}
	return m.transition(memory, review, nil)
}

// stabilityPartials stores the local derivatives of next stability. Each branch
// depends on at most four consecutive weights, plus decay and a rating modifier.
type stabilityPartials struct {
	priorS, priorD, decay float64
	firstWeight           int
	weights               [4]float64
	modifierIndex         int
	modifier              float64
}

type memoryPartials struct {
	stability        stabilityPartials
	priorD           float64
	difficultyParams [4]float64
}

func (m *optimizerModel) transition(memory memoryState, review historyReview, derivatives *memoryPartials) memoryState {
	p := &m.p
	s, d := memory.stability, memory.difficulty
	grade := float64(review.rating)
	var nextS float64
	if review.days == 0 {
		gradeOffset := grade - 3 + p[18]
		logS := math.Log(s)
		exponent := p[17]*gradeOffset - p[19]*logS
		// The optimizer leaves the same-day Hard multiplier unclamped.
		if review.rating >= Good && exponent < 0 {
			nextS = s
			if derivatives != nil {
				derivatives.stability = stabilityPartials{priorS: 1}
			}
		} else {
			increase := math.Exp(exponent)
			nextS = s * increase
			if derivatives != nil {
				derivatives.stability = stabilityPartials{
					priorS: increase * (1 - p[19]), firstWeight: 17,
					weights: [4]float64{nextS * gradeOffset, nextS * p[17], -nextS * logS},
				}
			}
		}
	} else {
		var r, rS, rDecay float64
		if derivatives == nil {
			r = m.recall(s, review.days)
		} else {
			r, rS, rDecay = m.recallPartials(s, review.days)
		}
		forgotten := 1 - r
		if review.rating == Again {
			logD, logSPlusOne := math.Log(d), math.Log1p(s)
			power := math.Expm1(p[13] * logSPlusOne)
			prefactor := p[11] * math.Exp(-p[12]*logD+p[14]*forgotten)
			nextS = prefactor * power
			limit := s * m.lapseLimit
			if limit < nextS {
				nextS = limit
				if derivatives != nil {
					derivatives.stability = stabilityPartials{
						priorS: m.lapseLimit, firstWeight: 17,
						weights: [4]float64{-limit * p[18], -limit * p[17]},
					}
				}
			} else if derivatives != nil {
				powerSlope := prefactor * (1 + power)
				derivatives.stability = stabilityPartials{
					priorS:      powerSlope*p[13]/(1+s) - nextS*p[14]*rS,
					priorD:      -nextS * p[12] / d,
					decay:       -nextS * p[14] * rDecay,
					firstWeight: 11,
					weights:     [4]float64{nextS / p[11], -nextS * logD, powerSlope * logSPlusOne, nextS * forgotten},
				}
			}
		} else {
			logS := math.Log(s)
			difficultyFactor := 11 - d
			growth := m.growth * difficultyFactor * math.Exp(-p[9]*logS)
			recallGain := math.Expm1(p[10] * forgotten)
			bonus, bonusIndex := 1.0, 0
			switch review.rating {
			case Hard:
				bonus, bonusIndex = p[15], 15
			case Easy:
				bonus, bonusIndex = p[16], 16
			}
			gain := growth * recallGain * bonus
			nextS = s * (1 + gain)
			if derivatives != nil {
				gainSlope := growth * (1 + recallGain) * bonus
				derivatives.stability = stabilityPartials{
					priorS:        1 + gain*(1-p[9]) - s*gainSlope*p[10]*rS,
					priorD:        -s * gain / difficultyFactor,
					decay:         -s * gainSlope * p[10] * rDecay,
					firstWeight:   8,
					weights:       [4]float64{s * gain, -s * gain * logS, s * gainSlope * forgotten},
					modifierIndex: bonusIndex,
				}
				if bonusIndex != 0 {
					derivatives.stability.modifier = s * growth * recallGain
				}
			}
		}
	}

	drift := (3 - grade) / 9
	difficulty := d + p[6]*drift*(10-d)
	nextD := difficulty + p[7]*(m.easyDifficulty-difficulty)
	if derivatives != nil {
		if nextS < minStability || nextS > maxReviewInterval {
			derivatives.stability = stabilityPartials{}
		}
		derivatives.priorD = 0
		derivatives.difficultyParams = [4]float64{}
		if nextD >= 1 && nextD <= 10 {
			derivatives.priorD = (1 - p[7]) * (1 - p[6]*drift)
			derivatives.difficultyParams = [4]float64{
				p[7], -p[7] * 3 * m.easyExp, (1 - p[7]) * drift * (10 - d), m.easyDifficulty - difficulty,
			}
		}
	}
	return memoryState{max(minStability, min(maxReviewInterval, nextS)), max(1, min(10, nextD))}
}

func (m *optimizerModel) accumulateGradient(reviews []historyReview, weight float64, gradient *Params) {
	var steps [optimizerMaxSequence]memoryPartials
	first, prediction := reviews[0], reviews[len(reviews)-1]
	initial, e := m.initial(first.rating)
	memory := initial
	memory.difficulty = max(1, min(10, memory.difficulty))
	for i, review := range reviews[1 : len(reviews)-1] {
		memory = m.transition(memory, review, &steps[i])
	}

	r, rS, rDecay := m.recallPartials(memory.stability, prediction.days)
	slope := -weight / r
	if prediction.rating == Again {
		slope = weight / (1 - r)
	}
	gradient[20] += slope * rDecay
	s, d := slope*rS, 0.0
	for i := len(reviews) - 3; i >= 0; i-- {
		step := &steps[i]
		stability := &step.stability
		for j, dw := range stability.weights {
			gradient[stability.firstWeight+j] += s * dw
		}
		gradient[stability.modifierIndex] += s * stability.modifier
		gradient[20] += s * stability.decay
		for j, dw := range step.difficultyParams {
			gradient[4+j] += d * dw
		}
		s, d = s*stability.priorS, s*stability.priorD+d*step.priorD
	}
	gradient[first.rating-1] += s
	if initial.difficulty >= 1 && initial.difficulty <= 10 {
		gradient[4] += d
		gradient[5] -= d * float64(first.rating-1) * e
	}
}

func (m *optimizerModel) itemLoss(reviews []historyReview) float64 {
	var memory memoryState
	for _, review := range reviews[:len(reviews)-1] {
		memory = m.advance(memory, review)
	}
	prediction := reviews[len(reviews)-1]
	r := m.recall(memory.stability, prediction.days)
	if prediction.rating == Again {
		return -math.Log1p(-r)
	}
	return -math.Log(r)
}
