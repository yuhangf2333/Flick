package library

import (
	"sort"
	"time"
)

// Forecast counts cards due on each of the n study days starting today.
// The first day includes overdue cards. Only learning, relearning and
// review cards count, and suspended cards are excluded. Days follow the
// configured rollover hour. A nil deck includes the whole library.
func (l *Library) Forecast(deck *Deck, now time.Time, n int) []int {
	if n <= 0 {
		return nil
	}
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()

	rollover := l.rolloverHour()
	today := studyDate(now, rollover)
	cutoffs := make([]time.Time, n)
	for i := range cutoffs {
		cutoffs[i] = dayStart(today.AddDate(0, 0, i+1), rollover)
	}

	var ids map[int64]bool
	if deck != nil {
		ids = l.deckAndChildren(*deck)
	}
	counts := make([]int, n)
	for _, card := range l.Cards {
		if card.Suspended || ids != nil && !ids[card.DeckID] {
			continue
		}
		switch card.State {
		case Learning, Relearning, ReviewState:
			day := sort.Search(n, func(i int) bool { return card.Due.Before(cutoffs[i]) })
			if day < n {
				counts[day]++
			}
		}
	}
	return counts
}
