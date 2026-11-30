package library

import (
	"os"
	"path/filepath"
	"testing"

	"flick/internal/anki"
)

// Files no note uses go; those the cards show, and template files, stay,
// until the deck that uses them is deleted.
func TestPruneMedia(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := anki.OpenFile("../anki/testdata/sample.apkg")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := l.Import(p, "sample.apkg"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unused.mp3", "_font.ttf"} {
		if err := l.Media().Put(name, []byte("12345")); err != nil {
			t.Fatal(err)
		}
	}
	files, size, err := l.PruneMedia()
	if err != nil || files != 1 || size != 5 {
		t.Fatalf("pruned %d files, %d bytes, %v", files, size, err)
	}
	media := filepath.Join(dir, "media")
	for name, want := range map[string]bool{"apple.png": true, "apple.mp3": true, "_font.ttf": true, "unused.mp3": false} {
		if _, err := os.Stat(filepath.Join(media, name)); (err == nil) != want {
			t.Errorf("%s kept: %v, want %v", name, err == nil, want)
		}
	}
	for _, d := range l.Decks {
		if err := l.DeleteDeck(d.ID); err != nil {
			t.Fatal(err)
		}
	}
	if files, _, _ := l.PruneMedia(); files != 2 {
		t.Fatalf("after deleting the decks pruned %d files", files)
	}
}
