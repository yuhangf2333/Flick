package library

// Studying: what is due today, scheduling answers, undo, progress
// figures and settings.
//
// This file is the contract with the MyGo front end (go/*.go). Add to it,
// but do not rename, remove, or change the signatures, fields or meaning
// documented here.

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"flick/internal/anki"
)

// Rating is the answer to a card, as Anki's four buttons. In the app:
// swipe up = Good, left = Again, right = Easy, down = Hard.
type Rating int

const (
	Again Rating = 1
	Hard  Rating = 2
	Good  Rating = 3
	Easy  Rating = 4
)

// Ratings lists the ratings in the order of StudyCard.Previews.
var Ratings = [4]Rating{Again, Hard, Good, Easy}

// Label is the Chinese label the app shows: 忘了, 模糊, 记得, 简单.
func (r Rating) Label() string {
	switch r {
	case Again:
		return "忘了"
	case Hard:
		return "模糊"
	case Good:
		return "记得"
	case Easy:
		return "简单"
	}
	return ""
}

// QueueCounts is what is left to study today in a deck and its subdecks.
type QueueCounts struct {
	New      int // new cards still to introduce today, within the daily limit
	Learning int // learning and relearning cards due today
	Review   int // review cards due today, within the daily limit
}

// Total is all that is left today.
func (q QueueCounts) Total() int { return q.New + q.Learning + q.Review }

// Preview is the next interval one rating would give a card.
type Preview struct {
	Rating   Rating
	Interval time.Duration
	// Label is short Chinese text for the interval: "1分钟", "10分钟",
	// "1天", "3天", "2.5个月", "1.2年".
	Label string
}

// StudyCard is a card ready to study.
type StudyCard struct {
	Card     Card
	Question Side
	// Answer is the whole answer side; AnswerOnly drops what it repeats of
	// the question.
	Answer Side
	// Previews follows Ratings: Again, Hard, Good, Easy.
	Previews [4]Preview
}

// StudyStats are the progress figures of the home page, for one deck with
// its subdecks or for the whole library.
type StudyStats struct {
	// StudiedToday counts answers since today's rollover.
	StudiedToday int
	// StreakDays counts consecutive study days with at least one answer,
	// ending today, or yesterday when nothing has been studied yet today.
	StreakDays int
	// Learned counts cards that are no longer new.
	Learned int
	// Mature counts review cards whose interval is 21 days or more.
	Mature int
}

// Counts returns what is left to study today in a deck and its subdecks.
func (l *Library) Counts(deck Deck, now time.Time) QueueCounts {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	counts, _ := l.queue(deck, now)
	return counts
}

// NextCard returns the next card to study in a deck and its subdecks, or
// nil when the day's study is done.
func (l *Library) NextCard(deck Deck, now time.Time) (*StudyCard, error) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	_, card := l.queue(deck, now)
	if card == nil {
		return nil, nil
	}
	q, a, err := l.render(*card)
	if err != nil {
		return nil, err
	}
	params := l.params()
	previews := schedulePreviews(*card, now, l.retention(), l.rolloverHour(), &params, l.schedulerConfig())
	return &StudyCard{Card: *card, Question: q, Answer: a, Previews: previews}, nil
}

// SamplePreviews returns the rating intervals for a new card and a review
// card due today. The review card's previous interval and stability are days
// (bounded to 1–36,500), with difficulty 5 and the configured starting ease.
// Index each array by Rating-1, as with StudyCard.Previews.
func (l *Library) SamplePreviews(now time.Time, days int) (newCard, review [4]Preview) {
	return l.SamplePreviewsFor("", now, days)
}

// SamplePreviewsFor is SamplePreviews for an algorithm other than the one in
// use ("fsrs", "sm2", "ebbinghaus", "leitner", "fixed"), with the settings as
// they are; an unknown name is the one in use.
func (l *Library) SamplePreviewsFor(algorithm string, now time.Time, days int) (newCard, review [4]Preview) {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	days = max(1, min(days, maxReviewInterval))
	retention, rollover := l.retention(), l.rolloverHour()
	params := l.params()
	config := schedulerConfigFor(l.settings, algorithm)
	previousDate := studyDate(now, rollover).AddDate(0, 0, -days)
	sample := Card{
		State: ReviewState, Due: now, LastReview: dayStart(previousDate, rollover),
		Interval: days, Stability: float64(days), Difficulty: 5, Ease: config.startingEase,
	}
	return schedulePreviews(Card{}, now, retention, rollover, &params, config),
		schedulePreviews(sample, now, retention, rollover, &params, config)
}

func schedulePreviews(card Card, now time.Time, retention float64, rollover int, params *Params, config schedulerConfig) (previews [4]Preview) {
	for i, rating := range Ratings {
		_, interval := scheduleCardWithConfig(card, rating, now, retention, rollover, params, config)
		previews[i] = Preview{Rating: rating, Interval: interval, Label: intervalLabel(interval)}
	}
	return previews
}

// Answer records an answer: it schedules the card, logs the
// review, and saves both. taken is how long the card was shown.
func (l *Library) Answer(cardID int64, r Rating, now time.Time, taken time.Duration) error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	if r < Again || r > Easy {
		return fmt.Errorf("library: invalid rating %d", r)
	}
	i := l.cardIndex(cardID)
	if i < 0 {
		return missingCard(cardID)
	}
	before := l.Cards[i]
	params := l.params()
	after, _ := scheduleCardWithConfig(before, r, now, l.retention(), l.rolloverHour(), &params, l.schedulerConfig())
	review := reviewEntry{Before: before, ReviewedAt: now, Rating: r, TakenMS: max(0, taken.Milliseconds())}
	if err := l.appendReview(journalRecord{Review: &review, After: &after}); err != nil {
		return fmt.Errorf("library: save answer: %w", err)
	}
	l.Cards[i] = after
	l.reviews = append(l.reviews, review)
	return nil
}

// Undo takes back the last answer, of this or an earlier run, and returns
// the card's ID. It leaves later card edits in place. It returns ok as
// false when there is nothing to undo.
func (l *Library) Undo() (cardID int64, ok bool, err error) {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	n := len(l.reviews) - 1
	if n < 0 {
		return 0, false, nil
	}
	before := l.reviews[n].Before
	i := l.cardIndex(before.ID)
	if i < 0 {
		return 0, false, missingCard(before.ID)
	}
	if err := l.appendReview(journalRecord{}); err != nil {
		return 0, false, fmt.Errorf("library: save undo: %w", err)
	}
	l.Cards[i] = undoAnswer(l.Cards[i], before)
	l.reviews = l.reviews[:n]
	return before.ID, true, nil
}

func undoAnswer(current, before Card) Card {
	if current.State == New {
		// A later Forget already replaced the answer's scheduling.
		current.Reps, current.Lapses = before.Reps, before.Lapses
		return current
	}
	before.Starred, before.Suspended = current.Starred, current.Suspended
	return before
}

func (l *Library) cardIndex(id int64) int {
	return slices.IndexFunc(l.Cards, func(card Card) bool { return card.ID == id })
}

func missingCard(id int64) error { return fmt.Errorf("library: card %d not found", id) }

// Progress returns the progress figures of a deck and its subdecks, or of
// the whole library when deck is nil.
func (l *Library) Progress(deck *Deck, now time.Time) StudyStats {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return l.progress(deck, now)
}

// Cover returns the name of a picture to show for a deck on the home page
// (resolve it with Media): the first image of the card NextCard would show
// now, if it has one; else the first image, in note order, of a card of the
// deck or its subdecks that Media has. "" when the deck has no pictures. It
// must stay fast on a deck of 10 000 notes.
func (l *Library) Cover(deck Deck, now time.Time) string {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return l.cover(deck, now)
}

var defaultSettings = map[string]string{
	"new_per_day":         "20",
	"reviews_per_day":     "200",
	"desired_retention":   "0.9",
	"day_rollover_hour":   "4",
	"algorithm":           "fsrs",
	"learn_steps":         "1m 10m",
	"relearn_steps":       "10m",
	"max_interval":        "36500",
	"graduating_interval": "1",
	"easy_interval":       "4",
	"starting_ease":       "2.5",
	"easy_bonus":          "1.3",
	"hard_interval":       "1.2",
	"interval_modifier":   "1",
	"new_interval":        "0",
	"ebbinghaus_steps":    "5m 30m 12h 1d 2d 4d 7d 15d 30d",
	"leitner_boxes":       "1d 2d 4d 8d 16d",
	"fixed_again":         "10m",
	"fixed_hard":          "1d",
	"fixed_good":          "3d",
	"fixed_easy":          "7d",
}

// Setting returns a setting's value, or "" when unset.
func (l *Library) Setting(key string) string {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	if value, ok := l.settings[key]; ok {
		return value
	}
	return defaultSettings[key]
}

// SetSetting stores a setting and saves it.
func (l *Library) SetSetting(key, value string) error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	valid := true
	switch key {
	case "new_per_day", "reviews_per_day":
		_, err := strconv.ParseUint(value, 10, 32)
		valid = err == nil
	case "desired_retention":
		_, valid = parseRetention(value)
	case "day_rollover_hour":
		_, valid = parseRollover(value)
	case "algorithm":
		valid = validAlgorithm(value)
	case "learn_steps", "relearn_steps":
		steps, err := ParseSteps(value)
		valid = err == nil
		if valid {
			value = FormatSteps(steps)
		}
	case "max_interval", "graduating_interval", "easy_interval":
		_, valid = parseScheduleDays(value)
	case "starting_ease", "easy_bonus", "hard_interval", "interval_modifier", "new_interval":
		_, valid = parseScheduleFloat(key, value)
	case "ebbinghaus_steps", "leitner_boxes":
		var gaps []time.Duration
		gaps, valid = parseScheduleGaps(value, maxLadderGaps)
		if valid {
			value = FormatSteps(gaps)
		}
	case "fixed_again", "fixed_hard", "fixed_good", "fixed_easy":
		var gaps []time.Duration
		gaps, valid = parseScheduleGaps(value, 1)
		if valid {
			value = FormatSteps(gaps)
		}
	}
	if !valid {
		return fmt.Errorf("library: invalid value %q for setting %s", value, key)
	}
	if l.settings == nil {
		l.settings = make(map[string]string)
	}
	previous, had := l.settings[key]
	l.settings[key] = value
	if err := l.save(); err != nil {
		if had {
			l.settings[key] = previous
		} else {
			delete(l.settings, key)
		}
		return fmt.Errorf("library: save setting %s: %w", key, err)
	}
	return nil
}

func (l *Library) dailyLimit(key string, fallback int) int {
	limit, err := strconv.ParseUint(l.settings[key], 10, 32)
	if err != nil {
		return fallback
	}
	return int(min(limit, uint64(int(^uint(0)>>1))))
}

func parseRollover(value string) (int, bool) {
	hour, err := strconv.ParseUint(value, 10, 32)
	return int(hour), err == nil && hour < 24
}

// StudyDay is the study day now falls on, which starts at the
// day_rollover_hour setting rather than at midnight.
func (l *Library) StudyDay(now time.Time) time.Time {
	l.studyMu.RLock()
	defer l.studyMu.RUnlock()
	return studyDate(now, l.rolloverHour())
}

func (l *Library) rolloverHour() int {
	if hour, ok := parseRollover(l.settings["day_rollover_hour"]); ok {
		return hour
	}
	return 4
}

func parseRetention(value string) (float64, bool) {
	retention, err := strconv.ParseFloat(value, 64)
	return retention, err == nil && retention > 0 && retention < 1
}

func (l *Library) retention() float64 {
	if retention, ok := parseRetention(l.settings["desired_retention"]); ok {
		return retention
	}
	return 0.9
}

// DeleteDeck deletes a deck and its subdecks, their cards and review log,
// and notes left without cards, and saves.
func (l *Library) DeleteDeck(id int64) error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	i := slices.IndexFunc(l.Decks, func(deck Deck) bool { return deck.ID == id })
	if i < 0 {
		return nil
	}
	ids := l.deckAndChildren(l.Decks[i])
	decks := slices.DeleteFunc(slices.Clone(l.Decks), func(deck Deck) bool { return ids[deck.ID] })
	cards := make([]Card, 0, len(l.Cards))
	orphaned := make(map[int64]bool)
	for _, card := range l.Cards {
		if ids[card.DeckID] {
			orphaned[card.NoteID] = true
		} else {
			cards = append(cards, card)
		}
	}
	for _, card := range cards {
		delete(orphaned, card.NoteID)
	}
	notes := slices.DeleteFunc(slices.Clone(l.Notes), func(note anki.Note) bool { return orphaned[note.ID] })
	reviews := slices.DeleteFunc(slices.Clone(l.reviews), func(review reviewEntry) bool { return ids[review.Before.DeckID] })
	oldDecks, oldCards, oldNotes, oldReviews := l.Decks, l.Cards, l.Notes, l.reviews
	l.Decks, l.Cards, l.Notes, l.reviews = decks, cards, notes, reviews
	if err := l.save(); err != nil {
		l.Decks, l.Cards, l.Notes, l.reviews = oldDecks, oldCards, oldNotes, oldReviews
		return fmt.Errorf("library: save deck deletion: %w", err)
	}
	l.invalidate()
	return nil
}
