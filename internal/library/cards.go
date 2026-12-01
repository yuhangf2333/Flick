package library

import (
	"fmt"
	"slices"
	"time"
)

// SetStarred stars or unstars a card, and saves.
func (l *Library) SetStarred(cardID int64, on bool) error {
	return l.editCard(cardID, func(card *Card) { card.Starred = on })
}

// SetSuspended takes a card out of study, or puts it back, and saves.
func (l *Library) SetSuspended(cardID int64, on bool) error {
	return l.editCard(cardID, func(card *Card) { card.Suspended = on })
}

// Forget makes a card new again and moves it after the deck's other new
// cards. It keeps its repetitions, lapses, and review history, and saves.
func (l *Library) Forget(cardID int64) error {
	return l.editCard(cardID, func(card *Card) {
		var lastPosition int64
		hasOtherNew := false
		for i := range l.Cards {
			other := &l.Cards[i]
			if other != card && other.DeckID == card.DeckID && other.State == New {
				if !hasOtherNew || other.Position > lastPosition {
					lastPosition = other.Position
					hasOtherNew = true
				}
			}
		}
		card.State, card.Position = New, lastPosition+1
		card.Due, card.LastReview = time.Time{}, time.Time{}
		card.Interval, card.Step = 0, 0
		card.Stability, card.Difficulty = 0, 0
	})
}

func (l *Library) editCard(cardID int64, edit func(*Card)) error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	i := l.cardIndex(cardID)
	if i < 0 {
		return missingCard(cardID)
	}
	before := l.Cards[i]
	edit(&l.Cards[i])
	// One line in the journal, not the whole library again: starring a
	// word mid-study must not stall the swipe that follows.
	after := l.Cards[i]
	if err := l.appendReview(journalRecord{After: &after, Edit: true}); err != nil {
		l.Cards[i] = before
		return fmt.Errorf("library: save card %d: %w", cardID, err)
	}
	return nil
}

// Review is one answer from the review log.
type Review struct {
	At     time.Time
	Rating Rating
	// Taken is the time spent on the answer, capped at 60 seconds.
	Taken time.Duration
	// State and Interval are the card's before the answer.
	State    State
	Interval int
}

// Detail is a card with everything its page shows.
type Detail struct {
	Entry
	Question, Answer Side
	// Reviews is the card's answers in the review log, newest first.
	Reviews []Review
	// Recall is the probability that the card is remembered now. It is
	// between 0 and 1, or -1 for new cards or when unknown.
	Recall float64
}

// CardDetail returns the details of a card.
func (l *Library) CardDetail(cardID int64, now time.Time) (Detail, error) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	i := l.cardIndex(cardID)
	if i < 0 {
		return Detail{}, missingCard(cardID)
	}
	card := l.Cards[i]
	question, answer, err := l.render(card)
	if err != nil {
		return Detail{}, err
	}
	front, back := entryText(question, answer)
	detail := Detail{
		Entry:    Entry{Card: card, Deck: l.deckName(card.DeckID), Front: front, Back: back},
		Question: question,
		Answer:   answer,
		Recall:   -1,
	}
	for i := len(l.reviews) - 1; i >= 0; i-- {
		entry := &l.reviews[i]
		if entry.Before.ID == cardID {
			detail.Reviews = append(detail.Reviews, Review{
				At:       entry.ReviewedAt,
				Rating:   entry.Rating,
				Taken:    cappedTaken(entry.TakenMS),
				State:    entry.Before.State,
				Interval: entry.Before.Interval,
			})
		}
	}
	slices.SortStableFunc(detail.Reviews, func(a, b Review) int { return b.At.Compare(a.At) })
	params := l.params()
	memory, last := cardMemory(card, &params), lastReview(card)
	if memory.stability > 0 && !last.IsZero() {
		rollover := l.rolloverHour()
		elapsed := elapsedStudyDays(last, studyDate(now, rollover), rollover)
		detail.Recall = retrievability(memory.stability, elapsed, &params)
	}
	return detail, nil
}
