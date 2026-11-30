package library

import "math"

func initialStabilities(groups [4][]initialReviewGroup, averageRecall float64, defaults Params) ([4]float64, [4]int) {
	var stabilities [4]float64
	var counts [4]int
	decay, factor := decayAndFactor(&defaults)
	for i, byDays := range groups {
		if len(byDays) == 0 {
			continue
		}
		for _, group := range byDays {
			counts[i] += group.reviews
		}
		loss := func(s float64) float64 {
			sum := math.Abs(s-defaults[i]) / 16
			for _, group := range byDays {
				// Use the full training set's recall rate as one prior observation.
				count := float64(group.reviews)
				recall := (float64(group.recalls) + averageRecall) / (1 + count)
				r := math.Exp(decay * math.Log1p(float64(group.days)/s*factor))
				sum -= count * (recall*math.Log(r) + (1-recall)*math.Log1p(-r))
			}
			return sum
		}

		low, high := paramsMin[i], paramsMax[i]
		for range 1000 {
			left, right := low+(high-low)/3, high-(high-low)/3
			if loss(left) < loss(right) {
				if high == right {
					break
				}
				high = right
			} else {
				if low == left {
					break
				}
				low = left
			}
		}
		stabilities[i] = (low + high) / 2
	}
	return smoothInitialStabilities(stabilities, counts, defaults), counts
}

func smoothInitialStabilities(stability [4]float64, counts [4]int, defaults Params) [4]float64 {
	// If adjacent ratings conflict, keep the estimate with more observations.
	for _, pair := range [...][2]int{{0, 1}, {1, 2}, {2, 3}, {0, 2}, {1, 3}, {0, 3}} {
		a, b := pair[0], pair[1]
		if counts[a] > 0 && counts[b] > 0 && stability[a] > stability[b] {
			if counts[a] > counts[b] {
				stability[b] = stability[a]
			} else {
				stability[a] = stability[b]
			}
		}
	}

	// The reference interpolates and extrapolates missing ratings in log space.
	present := 0
	for i, count := range counts {
		if count > 0 {
			present |= 1 << i
		}
	}
	const w1, w2 = 0.41, 0.54
	s1, s2, s3, s4 := stability[0], stability[1], stability[2], stability[3]
	blend := func(a, b, weight float64) float64 {
		return math.Pow(a, weight) * math.Pow(b, 1-weight)
	}
	switch present {
	case 0b0001, 0b0010, 0b0100, 0b1000:
		for i := range counts {
			if counts[i] > 0 {
				factor := stability[i] / defaults[i]
				for j := range stability {
					stability[j] = defaults[j] * factor
				}
				s1, s2, s3, s4 = stability[0], stability[1], stability[2], stability[3]
				break
			}
		}
	case 0b1100:
		s2 = blend(s3, s4, 1/(1-w2))
		s1 = blend(s2, s3, 1/w1)
	case 0b1010:
		s3 = blend(s2, s4, 1-w2)
		s1 = blend(s2, s3, 1/w1)
	case 0b0110:
		s4 = blend(s2, s3, 1-1/w2)
		s1 = blend(s2, s3, 1/w1)
	case 0b1001:
		denominator := w1 + w2 - w1*w2
		s2 = blend(s1, s4, w1/denominator)
		s3 = blend(s1, s4, 1-w2/denominator)
	case 0b0101:
		s2 = blend(s1, s3, w1)
		s4 = blend(s2, s3, 1-1/w2)
	case 0b0011:
		s3 = blend(s1, s2, 1-1/(1-w1))
		s4 = blend(s2, s3, 1-1/w2)
	case 0b1110:
		s1 = blend(s2, s3, 1/w1)
	case 0b1101:
		s2 = blend(s1, s3, w1)
	case 0b1011:
		s3 = blend(s2, s4, 1-w2)
	case 0b0111:
		s4 = blend(s2, s3, 1-1/w2)
	}
	stability = [4]float64{s1, s2, s3, s4}
	for i, s := range stability {
		stability[i] = max(paramsMin[i], min(paramsMax[i], s))
	}
	return stability
}
