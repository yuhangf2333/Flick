package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// The library moves from the folder of the app's old name, douyin_word,
// to Flick's on the first start, and a library Flick has is never
// replaced.
func TestMoveOldData(t *testing.T) {
	mygo.App.SetName("Flick Dev")
	t.Cleanup(func() { mygo.App.SetName("") })
	base := t.TempDir()
	old := filepath.Join(base, "douyin_word Dev")
	dir := filepath.Join(base, "Flick Dev")
	write := func(path, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(old, "library.json"), "{}")
	write(filepath.Join(old, "media", "a.mp3"), "x")
	if err := os.MkdirAll(dir, 0o755); err != nil { // mygo makes it first
		t.Fatal(err)
	}

	moveOldData(dir)
	for _, f := range []string{"library.json", filepath.Join("media", "a.mp3")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s was not moved: %v", f, err)
		}
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the old folder is still there: %v", err)
	}

	write(filepath.Join(old, "library.json"), `{"old":true}`)
	moveOldData(dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "library.json")); string(b) != "{}" {
		t.Errorf("the library was replaced by the old one: %s", b)
	}
}
