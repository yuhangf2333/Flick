// Flick (刷词): Anki's decks, studied by swiping as on Douyin.
//
//	go tool mygo dev            # the desktop app, with live reload
//	go tool mygo dev -web       # in a browser
//	go tool mygo dev -platform android
package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

func main() {
	// One instance, which takes the packages later launches open, so that
	// double-clicking another .apkg imports it into the open window.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := newApp()
	// Packages opened with the app: double-clicked (fileAssociations in
	// mygo.json) or passed on the command line. Registered before Run, it
	// also gets those the app was launched with.
	mygo.App.OnOpenFile(func(path string) {
		if a.win == nil {
			a.pending = append(a.pending, path)
			return
		}
		a.win.Update(func() { a.importFile(path) })
	})
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil || !writable(dir) {
			dir = "" // browsers: the library stays in memory
		}
		moveOldData(dir)
		lib, err := library.Open(dir)
		if err != nil {
			log.Printf("opening the library: %v", err)
			lib, _ = library.Open("")
			a.status = "读取词库失败：" + err.Error()
		}
		a.lib = lib
		cleanStorage(lib)
		useFSRS(lib)
		applyThemeSetting(lib)
		a.refresh()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Flick",
			Width:     420,
			Height:    760,
			MinWidth:  320,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		for _, p := range a.pending {
			a.importFile(p)
		}
		a.pending = nil
		// A new study day, as after a night in the background, reads the
		// figures again.
		mygo.App.OnDidBecomeActive(func() { a.win.Update(a.newDay) })
		go func() {
			for range time.Tick(time.Minute) {
				if mygo.App.IsActive() {
					a.win.Update(a.newDay)
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// moveOldData brings the library over from the folder the app kept it in
// while it was named douyin_word, on the first start as Flick. Only
// computers name that folder after the app; phones keep the data in the
// app's own folder, which the name does not change.
func moveOldData(dir string) {
	if dir == "" || filepath.Base(dir) != mygo.App.Name() {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "library.json")); err == nil {
		return
	}
	rest, ok := strings.CutPrefix(filepath.Base(dir), "Flick") // "" or " Dev"
	if !ok {
		return
	}
	old := filepath.Join(filepath.Dir(dir), "douyin_word"+rest)
	if _, err := os.Stat(filepath.Join(old, "library.json")); err != nil {
		return
	}
	entries, err := os.ReadDir(old)
	if err != nil {
		return
	}
	for _, e := range entries {
		to := filepath.Join(dir, e.Name())
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := os.Rename(filepath.Join(old, e.Name()), to); err != nil {
			log.Printf("moving %s to %s: %v", e.Name(), dir, err)
		}
	}
	os.Remove(old) // only once it is empty
}
