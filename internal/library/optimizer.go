// The optimizer ports fsrs-rs v5.1.0.
//
// BSD 3-Clause License
//
// Copyright (c) 2023, Open Spaced Repetition
//
// Redistribution and use in source and binary forms, with or without
// modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this
//    list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice,
//    this list of conditions and the following disclaimer in the documentation
//    and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its
//    contributors may be used to endorse or promote products derived from
//    this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
// AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
// IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
// DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
// FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
// DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
// SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
// CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
// OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
// OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

package library

import (
	"cmp"
	"context"
	"math"
	"math/rand"
	"slices"
)

const (
	optimizerBatchSize   = 512
	optimizerEpochs      = 5
	optimizerMaxSequence = 64
)

var optimizerStdDev = Params{
	6.43, 9.66, 17.58, 27.85, 0.57, 0.28, 0.6, 0.12, 0.39, 0.18, 0.33,
	0.3, 0.09, 0.16, 0.57, 0.25, 1.03, 0.31, 0.32, 0.14, 0.27,
}

type optimizerItem struct {
	reviews []historyReview
	weight  float64
}

type initialReviewGroup struct {
	days             int64
	reviews, recalls int
}

func (h History) fitParams(ctx context.Context, progress func(float64)) (Params, error) {
	items, groups, recalled, err := h.optimizerData(ctx)
	if err != nil {
		return Params{}, err
	}
	p := DefaultParams()
	// This guard is applied to the post-filter count, even when many raw items exist.
	if len(items) < 8 {
		progress(1)
		return p, ctx.Err()
	}
	stabilities, counts := initialStabilities(groups, float64(recalled)/float64(len(items)), p)
	copy(p[:4], stabilities[:])
	if err := ctx.Err(); err != nil {
		return Params{}, err
	}
	if len(items) < 64 || len(items) == counts[0]+counts[1]+counts[2]+counts[3] {
		progress(1)
		return p, ctx.Err()
	}

	// Recency weights are assigned before applying the maximum sequence length.
	items = slices.DeleteFunc(items, func(item optimizerItem) bool {
		return len(item.reviews) > optimizerMaxSequence
	})
	if len(items) == 0 {
		progress(1)
		return p, ctx.Err()
	}
	slices.SortStableFunc(items, func(a, b optimizerItem) int {
		return cmp.Compare(len(a.reviews), len(b.reviews))
	})

	p, err = optimizeWeights(ctx, items, p, progress)
	if err != nil {
		return Params{}, err
	}
	copy(stabilities[:], p[:4])
	stabilities = smoothInitialStabilities(stabilities, counts, DefaultParams())
	copy(p[:4], stabilities[:])
	return p, nil
}

func (h History) optimizerData(ctx context.Context) ([]optimizerItem, [4][]initialReviewGroup, int, error) {
	var firstGroups [4]map[int64]initialReviewGroup
	firstLongTerm := make([]int64, len(h.cards))
	for i, card := range h.cards {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, [4][]initialReviewGroup{}, 0, ctx.Err()
		}
		for _, review := range card.reviews {
			if review.days == 0 {
				continue
			}
			firstLongTerm[i] = review.days
			groups := &firstGroups[card.reviews[0].rating-1]
			if *groups == nil {
				*groups = make(map[int64]initialReviewGroup)
			}
			group := (*groups)[review.days]
			group.days = review.days
			group.reviews++
			if review.rating != Again {
				group.recalls++
			}
			(*groups)[review.days] = group
			break
		}
	}
	var initialGroups [4][]initialReviewGroup
	for rating, groups := range firstGroups {
		var total int
		sorted := make([]initialReviewGroup, 0, len(groups))
		for _, group := range groups {
			sorted = append(sorted, group)
			total += group.reviews
		}
		slices.SortFunc(sorted, func(a, b initialReviewGroup) int {
			if a.reviews != b.reviews {
				return cmp.Compare(a.reviews, b.reviews)
			}
			return cmp.Compare(a.days, b.days)
		})
		limit := int64(100)
		if Rating(rating+1) == Easy {
			limit = 365
		}
		removed := 0
		for _, group := range sorted {
			if removed+group.reviews < max(20, total/20) {
				removed += group.reviews
				delete(groups, group.days)
			} else if group.reviews < 6 || group.days > limit {
				delete(groups, group.days)
			} else {
				initialGroups[rating] = append(initialGroups[rating], group)
			}
		}
		slices.SortFunc(initialGroups[rating], func(a, b initialReviewGroup) int {
			return cmp.Compare(a.days, b.days)
		})
	}

	var recalled int
	items := make([]optimizerItem, 0, h.Reviews())
	for i, item := range h.reviewOrder() {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, [4][]initialReviewGroup{}, 0, ctx.Err()
		}
		reviews := h.cards[item.card].reviews[:item.review+1]
		if _, keep := firstGroups[reviews[0].rating-1][firstLongTerm[item.card]]; keep {
			items = append(items, optimizerItem{reviews: reviews})
			if reviews[item.review].rating != Again {
				recalled++
			}
		}
	}
	for i := range items {
		items[i].weight = recencyWeight(i, len(items))
	}
	return items, initialGroups, recalled, nil
}

func optimizeWeights(ctx context.Context, items []optimizerItem, initial Params, progress func(float64)) (Params, error) {
	p, best := initial, initial
	bestLoss := math.Inf(1)
	var firstMoment, secondMoment Params
	firstPower, secondPower := 1.0, 1.0
	batchCount := (len(items) + optimizerBatchSize - 1) / optimizerBatchSize
	scheduleLength := (len(items)/optimizerBatchSize + 1) * optimizerEpochs
	batches := make([]int, batchCount)
	rng := rand.New(rand.NewSource(2023))
	step := 0

	work := 2 * optimizerEpochs * len(items)
	done, reported := 0, 0
	report := func() error {
		done++
		if done-reported >= max(1, work/64) {
			reported = done
			progress(float64(done) / float64(work))
			return ctx.Err()
		}
		return nil
	}
	for range optimizerEpochs {
		for i := range batches {
			batches[i] = i
		}
		rng.Shuffle(batchCount, func(i, j int) {
			batches[i], batches[j] = batches[j], batches[i]
		})
		for _, batch := range batches {
			if err := ctx.Err(); err != nil {
				return Params{}, err
			}
			start := batch * optimizerBatchSize
			group := items[start:min(start+optimizerBatchSize, len(items))]
			model := makeOptimizerModel(p)
			var gradient Params
			for _, item := range group {
				model.accumulateGradient(item.reviews, item.weight, &gradient)
				if err := report(); err != nil {
					return Params{}, err
				}
			}

			// The first four anchors are pretrained and the other anchors are defaults.
			penaltyScale := 2 * float64(len(group)) / float64(len(items))
			lr := 0.02 * (1 + math.Cos(math.Pi*float64(step)/float64(scheduleLength)))
			step++
			firstPower *= 0.9
			secondPower *= 0.999
			for i, stddev := range optimizerStdDev {
				g := gradient[i] + penaltyScale*(p[i]-initial[i])/(stddev*stddev)
				firstMoment[i] = 0.9*firstMoment[i] + 0.1*g
				secondMoment[i] = 0.999*secondMoment[i] + 0.001*g*g
				m := firstMoment[i] / (1 - firstPower)
				v := secondMoment[i] / (1 - secondPower)
				p[i] = max(paramsMin[i], min(paramsMax[i], p[i]-lr*m/(math.Sqrt(v)+1e-8)))
			}
		}

		// fsrs-rs picks the epoch with the lowest penalized loss on the same data.
		model := makeOptimizerModel(p)
		loss := 0.0
		for _, item := range items {
			loss += item.weight * model.itemLoss(item.reviews)
			if err := report(); err != nil {
				return Params{}, err
			}
		}
		for i, stddev := range optimizerStdDev {
			delta := (p[i] - initial[i]) / stddev
			loss += delta * delta
		}
		if loss < bestLoss {
			best, bestLoss = p, loss
		}
	}
	if reported != done {
		progress(1)
	}
	return best, ctx.Err()
}
