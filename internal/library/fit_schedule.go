package library

import (
	"errors"
	"fmt"
	"slices"
)

// Params returns the parameters the library schedules with.
func (l *Library) Params() Params {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return l.params()
}

func (l *Library) params() Params {
	if l.fit != nil {
		return l.fit.Params
	}
	return DefaultParams()
}

// CurrentFit returns the fit the library schedules with, and false when it
// schedules with the defaults.
func (l *Library) CurrentFit() (Fit, bool) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	if l.fit == nil {
		return Fit{}, false
	}
	return *l.fit, true
}

// UseFit installs fit's parameters, or the defaults when fit is nil, and saves.
// It recomputes memory from each card's complete history while preserving the
// card's due date, interval and review log.
func (l *Library) UseFit(fit *Fit) error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	if fit != nil {
		copy := *fit
		if !copy.Params.Valid() {
			return errors.New("library: invalid fitted parameters")
		}
		fit = &copy
	}
	oldFit, oldCards := l.fit, l.Cards
	l.fit = fit
	params := l.params()
	history := buildHistory(l.reviews, l.rolloverHour())
	if len(history.cards) > 0 {
		l.Cards = slices.Clone(l.Cards)
		indices := make(map[int64]int, len(l.Cards))
		for i, card := range l.Cards {
			if card.State != New {
				indices[card.ID] = i
			}
		}
		for _, card := range history.cards {
			i, ok := indices[card.id]
			if !ok {
				continue
			}
			var memory memoryState
			for _, review := range card.reviews {
				memory = updateMemory(memory, review.rating, review.days, &params)
			}
			l.Cards[i].Stability, l.Cards[i].Difficulty = memory.stability, memory.difficulty
		}
	}
	if err := l.save(); err != nil {
		l.fit, l.Cards = oldFit, oldCards
		return fmt.Errorf("library: save fitted parameters: %w", err)
	}
	return nil
}
