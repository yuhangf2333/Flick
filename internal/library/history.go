package library

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"time"
)

// History is a copy of the answers for each card, in order since its last
// first answer as a new card. It is safe to use on another goroutine.
type History struct {
	cards      []historyCard
	reviews    int
	studyCards int
}

type historyCard struct {
	id      int64
	reviews []historyReview
}

type historyReview struct {
	rating Rating
	days   int64
	at     time.Time
	order  int
}

// History copies the review log for fitting on another goroutine.
func (l *Library) History() History {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return buildHistory(l.reviews, l.rolloverHour())
}

func buildHistory(reviews []reviewEntry, rollover int) History {
	var h History
	indices := make(map[int64]int)
	for order, entry := range reviews {
		id := entry.Before.ID
		index, found := indices[id]
		if !found {
			if entry.Before.State != New {
				continue
			}
			index = len(h.cards)
			indices[id] = index
			h.cards = append(h.cards, historyCard{id: id})
		}
		card := &h.cards[index]
		var days int64
		if entry.Before.State == New {
			card.reviews = card.reviews[:0]
		} else {
			last := card.reviews[len(card.reviews)-1].at
			days = elapsedStudyDays(last, studyDate(entry.ReviewedAt, rollover), rollover)
		}
		card.reviews = append(card.reviews, historyReview{entry.Rating, days, entry.ReviewedAt, order})
	}
	for _, card := range h.cards {
		count := 0
		for _, review := range card.reviews {
			if review.days > 0 {
				count++
			}
		}
		h.reviews += count
		if count > 0 {
			h.studyCards++
		}
	}
	return h
}

// Reviews is the number of answers on a later study day than the card's previous answer.
func (h History) Reviews() int { return h.reviews }

// Cards is the number of cards with at least one such review.
func (h History) Cards() int { return h.studyCards }

type historyItem struct {
	card   int
	review int
}

// reviewOrder gives the predicted answers in timestamp order, as in Anki's revlog.
func (h History) reviewOrder() []historyItem {
	items := make([]historyItem, 0, h.reviews)
	for card, entry := range h.cards {
		for review, answer := range entry.reviews {
			if answer.days > 0 {
				items = append(items, historyItem{card, review})
			}
		}
	}
	slices.SortFunc(items, func(a, b historyItem) int {
		left := h.cards[a.card].reviews[a.review]
		right := h.cards[b.card].reviews[b.review]
		if order := left.at.Compare(right.at); order != 0 {
			return order
		}
		return cmp.Compare(left.order, right.order)
	})
	return items
}

// MinFitReviews is the fewest reviews Fit works with. Below 20 items,
// fsrs-rs 5.1.0's outlier filter discards every first long-term review group.
const MinFitReviews = 20

// ErrTooFewReviews is Fit's error for a history of fewer than MinFitReviews reviews.
var ErrTooFewReviews = errors.New("library: too few reviews to fit parameters")

// Metrics measure how well parameters predict whether words were remembered.
type Metrics struct {
	LogLoss float64 `json:"log_loss"` // Recency-weighted mean binary cross-entropy.
	RMSE    float64 `json:"rmse"`     // Anki's binned RMSE, from 0 to 1.
}

// Evaluate measures how well p predicts the history's reviews. A history
// without any later-day reviews has zero metrics.
func (h History) Evaluate(p Params) Metrics {
	metrics, _ := h.evaluate(context.Background(), p)
	return metrics
}

func (h History) evaluate(ctx context.Context, p Params) (Metrics, error) {
	if h.reviews == 0 {
		return Metrics{}, nil
	}
	weights := make(map[int]float64, h.reviews)
	for rank, item := range h.reviewOrder() {
		answer := h.cards[item.card].reviews[item.review]
		weights[answer.order] = recencyWeight(rank, h.reviews)
	}
	model := makeOptimizerModel(p)
	type bin struct {
		predicted, actual, weight float64
		count                     int
	}
	binIndices := make(map[[3]int]int)
	var bins []bin
	var loss, totalWeight float64
	for _, card := range h.cards {
		if err := ctx.Err(); err != nil {
			return Metrics{}, err
		}
		var memory memoryState
		longTerm, lapses := 0, 0
		for i, answer := range card.reviews {
			if i > 0 && i%256 == 0 {
				if err := ctx.Err(); err != nil {
					return Metrics{}, err
				}
			}
			if answer.days > 0 {
				longTerm++
				predicted := model.recall(memory.stability, answer.days)
				actual := 1.0
				weight := weights[answer.order]
				key := reviewBin(answer.days, longTerm, lapses)
				if answer.rating == Again {
					actual = 0
					lapses++
					loss -= weight * math.Log1p(-predicted)
				} else {
					loss -= weight * math.Log(predicted)
				}
				totalWeight += weight
				index, found := binIndices[key]
				if !found {
					index = len(bins)
					binIndices[key] = index
					bins = append(bins, bin{})
				}
				b := &bins[index]
				b.predicted += predicted
				b.actual += actual
				b.weight += weight
				b.count++
			}
			memory = model.advance(memory, answer)
		}
	}
	var squaredError float64
	for _, b := range bins {
		delta := (b.predicted - b.actual) / float64(b.count)
		squaredError += delta * delta * b.weight
	}
	return Metrics{LogLoss: loss / totalWeight, RMSE: math.Sqrt(squaredError / totalWeight)}, nil
}

func recencyWeight(index, count int) float64 {
	fraction := float64(index) / float64(max(1, count-1))
	return 0.25 + 0.75*fraction*fraction*fraction
}

func reviewBin(days int64, longTerm, lapses int) [3]int {
	bucket := func(value, base, scale float64) int {
		return int(math.Round(scale * math.Pow(base, math.Floor(math.Log(value)/math.Log(base)))))
	}
	key := [3]int{bucket(float64(days), 3.62, 248), bucket(float64(longTerm+1), 1.89, 1.99), 0}
	if lapses > 0 {
		key[2] = bucket(float64(lapses), 1.73, 1.65)
	}
	return key
}

// Fit is the outcome of fitting parameters to a history.
type Fit struct {
	At      time.Time `json:"at"`
	Params  Params    `json:"params"`
	Reviews int       `json:"reviews"`
	Cards   int       `json:"cards"`
	Default Metrics   `json:"default"`
	Fitted  Metrics   `json:"fitted"`
}

// Fit fits FSRS-6's parameters to the history as Anki's optimizer does.
// Run it on a separate goroutine. When progress is non-nil, Fit calls it
// there from 0 to 1, roughly every 2% during training. Fit returns ctx.Err()
// if cancelled. The supplied at becomes the fit's time.
func (h History) Fit(ctx context.Context, at time.Time, progress func(float64)) (Fit, error) {
	if err := ctx.Err(); err != nil {
		return Fit{}, err
	}
	if h.Reviews() < MinFitReviews {
		return Fit{}, ErrTooFewReviews
	}
	if progress == nil {
		progress = func(float64) {}
	}
	progress(0)
	p, err := h.fitParams(ctx, func(fraction float64) { progress(0.96 * fraction) })
	if err != nil {
		return Fit{}, err
	}
	baseline, err := h.evaluate(ctx, DefaultParams())
	if err != nil {
		return Fit{}, err
	}
	progress(0.98)
	fitted, err := h.evaluate(ctx, p)
	if err != nil {
		return Fit{}, err
	}
	if err := ctx.Err(); err != nil {
		return Fit{}, err
	}
	progress(1)
	return Fit{At: at, Params: p, Reviews: h.Reviews(), Cards: h.Cards(), Default: baseline, Fitted: fitted}, nil
}
