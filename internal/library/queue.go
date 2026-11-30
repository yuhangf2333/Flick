package library

import "time"

const learnAhead = 20 * time.Minute

func localDate(now time.Time) time.Time {
	year, month, day := now.In(time.Local).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// studyDate represents a local calendar day as a UTC midnight, so calendar
// arithmetic is independent of the lengths of the days.
func studyDate(now time.Time, rollover int) time.Time {
	date := localDate(now)
	if now.Before(dayStart(date, rollover)) {
		date = date.AddDate(0, 0, -1)
	}
	return date
}

// dayStart chooses the first occurrence of a repeated local hour and the
// first valid local minute at or after an hour skipped by a clock change.
func dayStart(date time.Time, rollover int) time.Time {
	wall := date.Add(time.Duration(rollover) * time.Hour)
	var best time.Time
	bestDelay := 24*time.Hour + time.Minute
	// Inspect the offset of each zone that could cover the requested minute
	// or the following 24 hours of local minutes.
	limit := wall.Add(48 * time.Hour)
	for probe := wall.Add(-24 * time.Hour); !probe.After(limit); {
		local := probe.In(time.Local)
		_, offset := local.Zone()
		start, end := local.ZoneBounds()
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		var delay time.Duration
		if candidate.Before(start) && !start.IsZero() {
			delay = (start.Sub(candidate) + time.Minute - 1).Truncate(time.Minute)
			candidate = candidate.Add(delay)
		}
		if (end.IsZero() || candidate.Before(end)) &&
			(delay < bestDelay || delay == bestDelay && candidate.Before(best)) {
			best, bestDelay = candidate, delay
		}
		if end.IsZero() || !end.After(probe) {
			break
		}
		probe = end
	}
	if bestDelay > 24*time.Hour {
		return wall
	}
	return best
}

func earlierDue(a, b *Card) bool {
	return b == nil || a.Due.Before(b.Due) || a.Due.Equal(b.Due) && a.ID < b.ID
}

func (l *Library) queue(deck Deck, now time.Time) (QueueCounts, *Card) {
	ids := l.deckAndChildren(deck)
	rollover := l.rolloverHour()
	date := studyDate(now, rollover)
	start := dayStart(date, rollover)
	end := dayStart(date.AddDate(0, 0, 1), rollover)
	var counts QueueCounts
	var newCard, learning, review *Card
	for i := range l.Cards {
		card := &l.Cards[i]
		if card.Suspended || !ids[card.DeckID] {
			continue
		}
		switch card.State {
		case New:
			counts.New++
			if newCard == nil || card.Position < newCard.Position ||
				card.Position == newCard.Position && card.ID < newCard.ID {
				newCard = card
			}
		case Learning, Relearning:
			if card.Due.IsZero() {
				continue
			}
			if card.Due.Before(end) {
				counts.Learning++
			}
			if earlierDue(card, learning) {
				learning = card
			}
		case ReviewState:
			if !card.Due.IsZero() && card.Due.Before(end) {
				counts.Review++
				if earlierDue(card, review) {
					review = card
				}
			}
		}
	}

	var newDone, reviewDone int
	for i := range l.reviews {
		entry := &l.reviews[i]
		if !ids[entry.Before.DeckID] || entry.ReviewedAt.Before(start) || !entry.ReviewedAt.Before(end) {
			continue
		}
		switch entry.Before.State {
		case New:
			newDone++
		case ReviewState:
			reviewDone++
		}
	}
	counts.New = min(counts.New, max(0, l.dailyLimit("new_per_day", 20)-newDone))
	counts.Review = min(counts.Review, max(0, l.dailyLimit("reviews_per_day", 200)-reviewDone))

	if learning != nil && !learning.Due.After(now) {
		return counts, learning
	}
	if counts.New > 0 {
		// Spread the capped new quota evenly among review answers. The
		// completed answers keep the same position after a restart.
		newTotal := uint64(newDone + counts.New)
		reviewTotal := uint64(reviewDone + counts.Review)
		if counts.Review == 0 || uint64(reviewDone)*newTotal >= uint64(newDone+1)*reviewTotal {
			return counts, newCard
		}
	}
	if counts.Review > 0 {
		return counts, review
	}
	if learning != nil && !learning.Due.After(now.Add(learnAhead)) {
		return counts, learning
	}
	return counts, nil
}
