package library

import "time"

// Activity is the answering done in one period of time.
type Activity struct {
	// Start is when the period begins: a study day's start (honoring the
	// day_rollover_hour setting, as dayStart computes it), or an hour's.
	Start time.Time
	// Answered counts answers given in the period.
	Answered int
	// Taken is the time spent on those answers. Each answer counts at most
	// 60 seconds, as Anki caps it, so a card left open doesn't swell it.
	Taken time.Duration
	// Ratings counts the answers by rating, at index r-1 for rating r.
	Ratings [4]int
}

// Days returns the activity of the n study days ending with the one now
// falls in, oldest first: one entry per day, days without answers
// included. deck nil means the whole library; otherwise the deck and its
// subdecks, as Progress counts them.
func (l *Library) Days(deck *Deck, now time.Time, n int) []Activity {
	if n <= 0 {
		return nil
	}
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()

	rollover := l.rolloverHour()
	today := studyDate(now, rollover)
	days := make([]Activity, n)
	indices := make(map[time.Time]int, n)
	date := today.AddDate(0, 0, 1-n)
	for i := range days {
		days[i].Start = dayStart(date, rollover)
		indices[date] = i
		date = date.AddDate(0, 0, 1)
	}
	current := &days[n-1]
	var ids map[int64]bool
	if deck != nil {
		ids = l.deckAndChildren(*deck)
	}
	for i := range l.reviews {
		entry := &l.reviews[i]
		at := entry.ReviewedAt
		if at.After(now) || ids != nil && !ids[entry.Before.DeckID] {
			continue
		}
		// Progress counts every answer since today's rollover as today's.
		if !at.Before(current.Start) {
			current.add(entry)
			continue
		}
		if n == 1 {
			continue
		}
		day, ok := indices[localDate(at)]
		if !ok {
			continue
		}
		if at.Before(days[day].Start) {
			day--
		}
		if day >= 0 {
			days[day].add(entry)
		}
	}
	return days
}

// Hours returns the activity of the study day now falls in, hour by hour:
// 24 entries, the first starting at the day's start (the rollover hour).
// Hours after now are included with zero counts. If a clock change extends
// the study day beyond 24 hours, the final entry includes the extra time.
func (l *Library) Hours(deck *Deck, now time.Time) []Activity {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()

	rollover := l.rolloverHour()
	start := dayStart(studyDate(now, rollover), rollover)
	hours := make([]Activity, 24)
	for i := range hours {
		hours[i].Start = start.Add(time.Duration(i) * time.Hour)
	}
	var ids map[int64]bool
	if deck != nil {
		ids = l.deckAndChildren(*deck)
	}
	for i := range l.reviews {
		entry := &l.reviews[i]
		at := entry.ReviewedAt
		if at.Before(start) || at.After(now) || ids != nil && !ids[entry.Before.DeckID] {
			continue
		}
		hour := min(int(at.Sub(start)/time.Hour), len(hours)-1)
		hours[hour].add(entry)
	}
	return hours
}

func (a *Activity) add(entry *reviewEntry) {
	a.Answered++
	a.Taken += cappedTaken(entry.TakenMS)
	if entry.Rating >= Again && entry.Rating <= Easy {
		a.Ratings[entry.Rating-1]++
	}
}

func cappedTaken(takenMS int64) time.Duration {
	return time.Duration(min(max(takenMS, 0), (60*time.Second).Milliseconds())) * time.Millisecond
}
