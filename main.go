// 刷词: Anki's decks, studied by swiping as on Douyin.
//
//	go tool mygo dev            # the desktop app, with live reload
//	go tool mygo dev -web       # in a browser
//	go tool mygo dev -platform android
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin_word/internal/library"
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
		lib, err := library.Open(dir)
		if err != nil {
			log.Printf("opening the library: %v", err)
			lib, _ = library.Open("")
			a.status = "读取词库失败：" + err.Error()
		}
		a.lib = lib
		useFSRS(lib)
		applyThemeSetting(lib)
		a.refresh()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "刷词",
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
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
