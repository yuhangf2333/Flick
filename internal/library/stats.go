package library

import (
	"cmp"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"douyin_word/internal/cardview"
	"golang.org/x/text/unicode/norm"
)

func (l *Library) progress(deck *Deck, now time.Time) StudyStats {
	var stats StudyStats
	var ids map[int64]bool
	if deck != nil {
		ids = l.deckAndChildren(*deck)
	}
	for _, card := range l.Cards {
		if ids != nil && !ids[card.DeckID] {
			continue
		}
		if card.State != New {
			stats.Learned++
		}
		if card.State == ReviewState && card.Interval >= 21 {
			stats.Mature++
		}
	}

	rollover := l.rolloverHour()
	today := studyDate(now, rollover)
	start := dayStart(today, rollover)
	answered := make(map[time.Time]bool)
	cutoffs := make(map[time.Time]time.Time)
	for i := range l.reviews {
		entry := &l.reviews[i]
		at := entry.ReviewedAt
		if at.After(now) || ids != nil && !ids[entry.Before.DeckID] {
			continue
		}
		if !at.Before(start) {
			stats.StudiedToday++
			continue
		}
		date := localDate(at)
		cutoff, ok := cutoffs[date]
		if !ok {
			cutoff = dayStart(date, rollover)
			cutoffs[date] = cutoff
		}
		if at.Before(cutoff) {
			date = date.AddDate(0, 0, -1)
		}
		answered[date] = true
	}
	if stats.StudiedToday > 0 {
		stats.StreakDays = 1
	}
	for date := today.AddDate(0, 0, -1); answered[date]; date = date.AddDate(0, 0, -1) {
		stats.StreakDays++
	}
	return stats
}

func (l *Library) cover(deck Deck, now time.Time) string {
	if l.media == nil {
		return ""
	}
	missing := make(map[string]bool)
	if _, next := l.queue(deck, now); next != nil {
		if name := l.cardCover(*next, missing); name != "" {
			return name
		}
	}
	if !hasAnyMedia(l.media) {
		return ""
	}

	ids := l.deckAndChildren(deck)
	imageTypes := make(map[int64]bool)
	for _, nt := range l.Notetypes {
		for _, tmpl := range nt.Templates {
			if hasImageMarkup(tmpl.QFmt) || hasImageMarkup(tmpl.AFmt) {
				imageTypes[nt.ID] = true
				break
			}
		}
	}

	// Only sort cards whose notes or templates could contain an image.
	l.index()
	var candidates []*Card
	for i := range l.Cards {
		card := &l.Cards[i]
		if !ids[card.DeckID] {
			continue
		}
		if ni, ok := l.notes[card.NoteID]; ok {
			note := &l.Notes[ni]
			if imageTypes[note.NotetypeID] || slices.ContainsFunc(note.Fields, hasImageMarkup) {
				candidates = append(candidates, card)
			}
		}
	}
	slices.SortFunc(candidates, func(a, b *Card) int {
		if order := cmp.Compare(a.NoteID, b.NoteID); order != 0 {
			return order
		}
		if order := cmp.Compare(a.Ord, b.Ord); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	checkedFields := make(map[string]bool)
	for i := 0; i < len(candidates); {
		note := &l.Notes[l.notes[candidates[i].NoteID]]
		for i < len(candidates) && candidates[i].NoteID == note.ID {
			if imageTypes[note.NotetypeID] {
				if name := l.cardCover(*candidates[i], missing); name != "" {
					return name
				}
			}
			i++
		}
		for _, field := range note.Fields {
			if hasImageMarkup(field) && !checkedFields[field] {
				checkedFields[field] = true
				if name := l.firstCoverImage(cardview.Parse(field), missing); name != "" {
					return name
				}
			}
		}
	}
	return ""
}

func (l *Library) cardCover(card Card, missing map[string]bool) string {
	question, answer, err := l.render(card)
	if err != nil {
		return ""
	}
	if name := l.firstCoverImage(question.Blocks, missing); name != "" {
		return name
	}
	return l.firstCoverImage(AnswerOnly(answer.Blocks), missing)
}

func (l *Library) firstCoverImage(blocks []cardview.Block, missing map[string]bool) string {
	for _, block := range blocks {
		if block.Kind == cardview.Image {
			name := norm.NFC.String(block.Src)
			if !missing[name] {
				if l.media.Has(name, 0) {
					return name
				}
				missing[name] = true
			}
		}
	}
	return ""
}

func hasAnyMedia(store MediaStore) bool {
	switch media := store.(type) {
	case *memoryMedia:
		media.mu.RLock()
		defer media.mu.RUnlock()
		return len(media.files) > 0
	case *dirMedia:
		dir, err := os.Open(media.dir)
		if err != nil {
			return !errors.Is(err, os.ErrNotExist)
		}
		defer dir.Close()
		names, err := dir.Readdirnames(1)
		return len(names) > 0 || !errors.Is(err, io.EOF)
	default:
		return true
	}
}

func hasImageMarkup(html string) bool {
	for {
		i := strings.IndexByte(html, '<')
		if i < 0 || len(html)-i < 4 {
			return false
		}
		if strings.EqualFold(html[i+1:i+4], "img") {
			return true
		}
		html = html[i+1:]
	}
}
