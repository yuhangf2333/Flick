package library

import (
	"os"
	"testing"
	"time"

	"douyin_word/internal/anki"
)

func TestImportTiming(t *testing.T) {
	path := os.Getenv("ANKI_PACKAGE")
	if path == "" {
		t.Skip("set ANKI_PACKAGE to time importing a deck")
	}
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := anki.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	start := time.Now()
	mergeStart, mergeEnd := start, start
	res, err := l.ImportProgress(p, path, func(done, total int) {
		if done == total-1 {
			mergeStart = time.Now()
		}
		if done == total {
			mergeEnd = time.Now()
		}
	})
	importTime := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	// The callbacks bracketing the merge approximate the uncontended lock hold.
	t.Logf("%d notes, %d cards, %d/%d media copied (%d errors); lock held ~%v, import %v, save %v",
		res.NewNotes, res.NewCards, res.Media, len(p.Media), res.MediaErrors, mergeEnd.Sub(mergeStart), importTime, time.Since(start))
}
