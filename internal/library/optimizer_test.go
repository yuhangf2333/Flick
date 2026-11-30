package library

import (
	"math"
	"testing"
)

func TestOptimizerGradient(t *testing.T) {
	p := DefaultParams()
	p[5], p[7], p[17], p[18], p[19], p[20] = 0.51, 0.08, 0.6, 0.21, 0.17, 0.22
	capped := p
	capped[11], capped[13], capped[14] = 3.1, 0.7, 2.9
	for _, test := range []struct {
		name    string
		p       Params
		reviews []historyReview
	}{
		{
			name: "same-day steps and lapse",
			p:    p,
			reviews: []historyReview{
				{rating: Again}, {rating: Hard}, {rating: Good}, {rating: Easy, days: 3},
				{rating: Again, days: 8}, {rating: Again}, {rating: Good},
				{rating: Hard, days: 2}, {rating: Again, days: 15},
			},
		},
		{
			name: "capped lapse and recall",
			p:    capped,
			reviews: []historyReview{
				{rating: Easy}, {rating: Good, days: 2}, {rating: Hard},
				{rating: Again, days: 10}, {rating: Good}, {rating: Good, days: 5},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			const epsilon, weight = 1e-6, 0.83
			model := makeOptimizerModel(test.p)
			var gradient Params
			model.accumulateGradient(test.reviews, weight, &gradient)
			for i, actual := range gradient {
				below, above := test.p, test.p
				below[i] -= epsilon
				above[i] += epsilon
				lower, upper := makeOptimizerModel(below), makeOptimizerModel(above)
				expected := weight * (upper.itemLoss(test.reviews) - lower.itemLoss(test.reviews)) / (2 * epsilon)
				if math.IsNaN(actual) || math.Abs(actual-expected) > 1e-7*max(1, math.Abs(expected)) {
					t.Errorf("w%d gradient = %g, finite difference = %g", i, actual, expected)
				}
			}
		})
	}
}
