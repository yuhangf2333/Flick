package library

import (
	"errors"
	"testing"
	"time"

	"douyin_word/internal/anki"
)

type importLockProbe struct {
	MediaStore
	lib *Library
}

func (m importLockProbe) Put(name string, data []byte) error {
	if !m.lib.studyMu.TryRLock() {
		return errors.New("study lock held during media write")
	}
	m.lib.studyMu.RUnlock()
	return m.MediaStore.Put(name, data)
}

func TestImportProgressLeavesStudyUnlockedDuringMediaCopy(t *testing.T) {
	const fixture = "../anki/testdata/sample.apkg"
	p, err := anki.OpenFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l.media = importLockProbe{MediaStore: l.media, lib: l}

	type completion struct {
		result ImportResult
		err    error
	}
	completed := make(chan completion, 1)
	var steps [][2]int
	go func() {
		res, err := l.ImportProgress(p, fixture, func(done, total int) {
			l.Setting("x")
			steps = append(steps, [2]int{done, total})
		})
		completed <- completion{result: res, err: err}
	}()
	select {
	case c := <-completed:
		if c.err != nil || c.result.MediaErrors != 0 || c.result.Media != len(p.Media) {
			t.Fatalf("media copy got %+v, %v, want %d copied with the study lock free", c.result, c.err, len(p.Media))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("import stalled while a progress callback called Setting")
	}

	if len(steps) < 2 {
		t.Fatalf("want progress during the import and at completion, got %v", steps)
	}
	total := steps[0][1]
	if total != len(p.Media) && total != len(p.Media)+1 {
		t.Fatalf("progress total %d does not account for %d media files", total, len(p.Media))
	}
	last := -1
	for _, step := range steps {
		if step[0] <= last || step[0] > total || step[1] != total {
			t.Fatalf("invalid progress sequence %v", steps)
		}
		last = step[0]
	}
	if last != total {
		t.Fatalf("final progress %d/%d, want %d/%d", last, total, total, total)
	}
}
