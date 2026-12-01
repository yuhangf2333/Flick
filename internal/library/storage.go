package library

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	fileName    = "library.json"
	journalName = "library.reviews.jsonl"
)

type reviewEntry struct {
	Before     Card      `json:"before"`
	ReviewedAt time.Time `json:"at"`
	Rating     Rating    `json:"rating"`
	TakenMS    int64     `json:"taken_ms"`
}

type libraryData Library

type snapshot struct {
	*libraryData
	Settings map[string]string `json:"settings,omitempty"`
	Reviews  []reviewEntry     `json:"reviews,omitempty"`
	Revision uint64            `json:"review_revision,omitempty"`
	Fit      *Fit              `json:"fit,omitempty"`
}

// A record with no review is an undo of the last review in insertion order,
// unless it is an edit: a card starred, suspended or forgotten, as After.
// (Versions before edits refuse such a record as an invalid undo rather
// than taking back an answer.)
type journalRecord struct {
	Revision uint64       `json:"revision"`
	Review   *reviewEntry `json:"review,omitempty"`
	After    *Card        `json:"after,omitempty"`
	Edit     bool         `json:"edit,omitempty"`
}

// Open loads the library saved in dir, or starts an empty one there. An
// empty dir keeps the library and its media in memory.
func Open(dir string) (*Library, error) {
	l := &Library{Version: 1, dir: dir}
	if dir == "" {
		l.media = newMemoryMedia()
		return l, nil
	}
	l.media = &dirMedia{dir: filepath.Join(dir, "media")}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		l.needsSnapshot = true
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	saved := snapshot{libraryData: (*libraryData)(l)}
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("library: %s: %w", fileName, err)
	}
	if saved.Fit != nil && !saved.Fit.Params.Valid() {
		return nil, fmt.Errorf("library: %s: invalid fitted parameters", fileName)
	}
	l.settings, l.reviews, l.revision = saved.Settings, saved.Reviews, saved.Revision
	l.fit = saved.Fit
	if err := l.replayJournal(); err != nil {
		return nil, fmt.Errorf("library: %s: %w", journalName, err)
	}
	return l, nil
}

// Save writes the library to its directory, replacing the file whole.
func (l *Library) Save() error {
	l.studyMu.Lock()
	defer l.studyMu.Unlock()
	return l.save()
}

func (l *Library) save() error {
	if l.dir == "" {
		return nil
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot{
		libraryData: (*libraryData)(l), Settings: l.settings, Reviews: l.reviews,
		Revision: l.revision, Fit: l.fit,
	})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(l.dir, fileName+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(l.dir, fileName)); err != nil {
		return err
	}
	l.needsSnapshot = false
	// The revision in the snapshot makes replay safe if cleanup is interrupted.
	if err := os.Remove(filepath.Join(l.dir, journalName)); err == nil || errors.Is(err, os.ErrNotExist) {
		l.journalSize, l.journalTail = 0, 0
	}
	return nil
}

func (l *Library) replayJournal() error {
	f, err := os.Open(filepath.Join(l.dir, journalName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	cards := make(map[int64]int, len(l.Cards))
	for i, c := range l.Cards {
		cards[c.ID] = i
	}
	checkpoint := l.revision
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			// A partial last line was never committed. The next append trims it.
			l.journalTail = int64(len(line))
			return nil
		}
		if err != nil {
			return err
		}
		l.journalSize += int64(len(line))
		var record journalRecord
		if err := json.Unmarshal(line, &record); err != nil {
			return err
		}
		if record.Revision != 0 && record.Revision <= checkpoint {
			continue
		}
		if record.Revision != l.revision+1 {
			return fmt.Errorf("unexpected review revision %d after %d", record.Revision, l.revision)
		}
		if record.Edit {
			if record.After == nil || record.Review != nil {
				return fmt.Errorf("invalid edit at revision %d", record.Revision)
			}
			i, ok := cards[record.After.ID]
			if !ok {
				return missingCard(record.After.ID)
			}
			l.Cards[i] = *record.After
		} else if record.Review == nil {
			n := len(l.reviews) - 1
			if n < 0 || record.After != nil {
				return fmt.Errorf("invalid undo at revision %d", record.Revision)
			}
			before := l.reviews[n].Before
			i, ok := cards[before.ID]
			if !ok {
				return missingCard(before.ID)
			}
			l.Cards[i] = undoAnswer(l.Cards[i], before)
			l.reviews = l.reviews[:n]
		} else {
			before := record.Review.Before
			i, ok := cards[before.ID]
			if !ok {
				return missingCard(before.ID)
			}
			if record.After == nil || record.After.ID != before.ID {
				return fmt.Errorf("invalid answer at revision %d", record.Revision)
			}
			l.Cards[i] = *record.After
			l.reviews = append(l.reviews, *record.Review)
		}
		l.revision = record.Revision
	}
}

func (l *Library) appendReview(record journalRecord) error {
	if l.dir == "" {
		return nil
	}
	if l.needsSnapshot {
		if err := l.save(); err != nil {
			return err
		}
	}
	record.Revision = l.revision + 1
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(filepath.Join(l.dir, journalName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if size != l.journalSize+l.journalTail {
		return errors.New("review journal changed on disk")
	}
	if size > l.journalSize {
		if err := f.Truncate(l.journalSize); err != nil {
			return err
		}
		l.journalTail = 0
		if _, err := f.Seek(l.journalSize, io.SeekStart); err != nil {
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		return errors.Join(err, f.Truncate(l.journalSize))
	}
	l.journalSize += int64(len(data))
	l.revision = record.Revision
	return nil
}
