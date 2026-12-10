package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"flick/internal/anki"
	"flick/internal/cardview"
	"flick/internal/library"
)

type screen int

const (
	screenHome screen = iota
	screenStudy
)

// The bottom bar's tabs.
const (
	tabStudy = iota
	tabWords
	tabTopics
	tabStats
	tabSettings
)

// The 统计 page's time chart covers a day, a week or a month.
const (
	rangeDay = iota
	rangeWeek
	rangeMonth
)

const guideSeen = "guide_seen"

// settingLock keeps the study page locked from one session to the next.
const settingLock = "study_lock"

// app is the state the window shows. The view reads it on the main
// thread; work on other goroutines hands results back with Window.Update.
type app struct {
	win *mygo.Window
	lib *library.Library

	// busy is set while an import changes lib on another goroutine: the
	// view leaves lib alone until it is done.
	busy   bool
	status string
	// pending are packages opened before the window was; queued, those
	// opened while another imports.
	pending, queued []string

	// The home page's figures, read when it shows.
	covers map[int64]string
	stats  map[int64]library.StudyStats
	dues   map[int64]library.QueueCounts
	totals map[int64]int
	all    library.StudyStats
	swipes map[int64]*mobile.SwipeState
	// days is the last 31 study days, today last; hours today's, hour by
	// hour: what the 统计 page draws.
	days  []library.Activity
	hours []library.Activity
	// forecast is how many cards come back on each of the next 7 days.
	forecast []int
	// day is the study day the figures were read on: a new one reads them
	// all again (newDay).
	day time.Time
	// doneAll is today's figures under the session's summary, read once
	// for doneFor-1 answers rather than on every frame of its counters.
	doneAll library.StudyStats
	doneFor int

	// nav holds the pages over the tabs: "/" the tabs, "/study" a deck
	// being studied, "/card/{id}" a card's page. Android's back button and
	// iOS's swipe from the edge go back in it.
	nav       *ui.Router
	tab       int
	timeRange int
	// The 词库 tab's search: the text, the filter chip, the deck (0 for
	// all) and how many results show.
	// session is what this round of studying has done, for its summary;
	// doneShown is set once the summary has started counting up.
	session   session
	doneShown bool
	// cram is the pile of starred cards being gone through (收藏复习), the
	// next first, while cramMode lasts; cramTotal and cramKnown count the
	// pile's cards and those known. starred is the starred cards' ids,
	// read once.
	cramMode             bool
	cram                 []int64
	cramTotal, cramKnown int
	starred              []int64

	// fitting is the fit of the memory parameters running or done, nil
	// when there is none to show; fitCount the reviews it would learn
	// from, counted once fitCounted.
	fitting    *fitJob
	fitCount   int
	fitCounted bool

	// drafts are the steps being typed on the 记忆算法 page, by setting,
	// kept until the page opens again.
	drafts map[string]string

	query string
	found *search
	// details are the card pages\' cards, read once.
	details  map[int64]library.Detail
	filter   library.Filter
	wordDeck int64
	// wordList is the 词库 tab's list, which builds only the rows in view;
	// wordKey what chose its rows last.
	wordList ui.ListState
	wordKey  wordKey
	// topicList is the list of a topic's page, topicOpen its topic.
	topicList ui.ListState
	topicOpen string

	// dotHover is the day of the month the streak's dots are pointed at,
	// barHover one past the time chart's column pointed at; 0 for none.
	dotHover, barHover int

	screen   screen
	deck     library.Deck
	card     *library.StudyCard
	counts   library.QueueCounts
	flipped  bool
	shownAt  time.Time
	answered int
	cardErr  string
	// offset is the card's, as MyGo's Draggable moves it: the middle, or
	// away in a rating's direction once answered.
	offset ui.Point
	// leaving is the rating the card is going away with, until it is gone.
	leaving library.Rating
	// armed is the answer a drag has gone far enough to give.
	armed library.Rating
	guide bool
	// touring is while the tour lights the header's buttons; tourStep is
	// the one lit, and pill measures them (tour.go).
	touring  bool
	tourStep int
	pill     [pillButtons]ui.Handle
	// locked keeps the cards still: no swipe or arrow key answers them,
	// and no gesture or key (Android's back swipe from a screen edge,
	// Escape) leaves the page; a tap still turns a card, and the page's
	// own back button still goes back.
	locked bool
	// guideStart is when the guide's demo started playing, on the view's
	// clock; zero until it shows.
	guideStart time.Time
	// cardBox measures the card, to center what it holds.
	cardBox ui.Handle
	// imgMax is how tall the card\'s pictures may be.
	imgMax float32

	bitmaps map[string]*ui.Bitmap
	sounds  map[string]*audio.Sound
}

func newApp() *app {
	return &app{
		covers:    map[int64]string{},
		stats:     map[int64]library.StudyStats{},
		dues:      map[int64]library.QueueCounts{},
		totals:    map[int64]int{},
		swipes:    map[int64]*mobile.SwipeState{},
		bitmaps:   map[string]*ui.Bitmap{},
		details:   map[int64]library.Detail{},
		timeRange: rangeMonth,
		nav:       ui.NewRouter("/"),
		filter:    library.AllCards,
		sounds:    map[string]*audio.Sound{},
	}
}

// writable reports whether files can be written in dir, which browsers
// can't.
func writable(dir string) bool {
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".probe")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// refresh reads the home page's figures again.
func (a *app) refresh() { a.refreshDecks(nil) }

// refreshDecks reads the home page's figures again, for the decks only
// chooses (all of them when it is nil): leaving a study session only
// changes the studied deck, its parents and its children, and the other
// decks' figures are not worth a stall in the page's transition.
func (a *app) refreshDecks(only func(library.Deck) bool) {
	if a.lib == nil {
		return
	}
	now := time.Now()
	if day := a.lib.StudyDay(now); !day.Equal(a.day) {
		// A new day: every deck's figures are yesterday's.
		a.day, only = day, nil
	}
	for _, d := range a.lib.Decks {
		if only != nil && !only(d) {
			if _, ok := a.stats[d.ID]; ok {
				continue
			}
		}
		a.covers[d.ID] = a.lib.Cover(d, now)
		a.stats[d.ID] = a.lib.Progress(&d, now)
		a.dues[d.ID] = a.lib.Counts(d, now)
		a.totals[d.ID] = a.lib.Stats(d, now).Total
	}
	a.all = a.lib.Progress(nil, now)
	a.changed()
	a.days = a.lib.Days(nil, now, 31)
	a.hours = a.lib.Hours(nil, now)
	a.forecast = a.lib.Forecast(nil, now, 7)
	a.warmSearch()
}

// newDay reads the figures again once a new study day has begun: a phone
// keeps the app open in the background overnight, and the morning would
// otherwise show yesterday's 今天的都刷完了 with nothing to start. A
// session that runs into the new day reads them as it ends.
func (a *app) newDay() {
	if a.lib == nil || a.busy || a.screen == screenStudy {
		return
	}
	if !a.lib.StudyDay(time.Now()).Equal(a.day) {
		a.refresh()
	}
}

// Importing
//------------------------------------------------------------------

// pickPackage asks for packages to import; the dialog blocks, so it runs
// on a goroutine of its own.
func (a *app) pickPackage() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    "选择 Anki 牌组",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Anki 牌组 (*.apkg, *.colpkg)", Extensions: []string{"apkg", "colpkg"}},
			},
		})
		win.Update(func() {
			if err != nil {
				a.status = "无法打开文件对话框：" + err.Error() + "。可以把 .apkg 文件拖进窗口。"
				return
			}
			for _, p := range paths {
				a.importFile(p)
			}
		})
	}()
}

// importFile imports a package in the background.
func (a *app) importFile(path string) {
	if a.busy {
		a.queued = append(a.queued, path)
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".apkg" && ext != ".colpkg" {
		a.tell(mygo.MessageWarning, "无法导入", filepath.Base(path)+" 不是 Anki 牌组（.apkg / .colpkg）", "")
		return
	}
	a.busy = true
	name := filepath.Base(path)
	a.status = "正在导入 " + name + " …"
	win, lib := a.win, a.lib
	go func() {
		last := -1
		res, err := importPackage(lib, path, func(done, total int) {
			if total <= 0 {
				return
			}
			pct := done * 100 / total
			if pct == last {
				return
			}
			last = pct
			win.Update(func() {
				if a.busy {
					a.status = fmt.Sprintf("正在导入 %s … %d%%", name, pct)
				}
			})
		})
		dropPickedCopy(path)
		if err == nil {
			lib.PruneMedia() // what the package carried that no card uses
		}
		win.Update(func() {
			a.busy = false
			a.status = ""
			if err != nil {
				a.tell(mygo.MessageError, "导入失败", name, err.Error())
			} else {
				a.tell(mygo.MessageInfo, "导入完成", name, describeImport(res))
			}
			a.refresh()
			if len(a.queued) > 0 {
				next := a.queued[0]
				a.queued = a.queued[1:]
				a.importFile(next)
			}
		})
	}()
}

// importPackage imports the package at path, telling progress how far it
// is, from the importing goroutine.
func importPackage(lib *library.Library, path string, progress func(done, total int)) (library.ImportResult, error) {
	p, err := anki.OpenFile(path)
	if err != nil {
		return library.ImportResult{}, err
	}
	defer p.Close()
	res, err := lib.ImportProgress(p, path, progress)
	if err != nil {
		return res, err
	}
	return res, lib.Save()
}

func describeImport(r library.ImportResult) string {
	s := fmt.Sprintf("新增 %d 张卡片", r.NewCards)
	if r.KeptCards > 0 {
		s += fmt.Sprintf("，%d 张已有（保留进度）", r.KeptCards)
	}
	if r.Media > 0 {
		s += fmt.Sprintf("，%d 个媒体文件", r.Media)
	}
	if r.MediaErrors > 0 {
		s += fmt.Sprintf("，%d 个媒体文件出错", r.MediaErrors)
	}
	return s
}

// tell shows the result of something the user did in the system's message
// box, so it goes away when they close it instead of sitting under every
// page's title.
func (a *app) tell(kind mygo.MessageType, title, msg, detail string) {
	win := a.win
	if win == nil {
		return
	}
	go mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  win,
		Type:    kind,
		Title:   title,
		Message: msg,
		Detail:  detail,
		Buttons: []string{"确定"},
	})
}

// confirmDelete asks the system's message box before deleting a deck.
func (a *app) confirmDelete(d library.Deck) {
	win := a.win
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       win,
			Type:         mygo.MessageWarning,
			Title:        "删除牌组",
			Message:      "删除牌组「" + strings.ReplaceAll(d.Name, "::", " › ") + "」？",
			Detail:       "牌组里的卡片和学习进度会一起删除，无法恢复。",
			Buttons:      []string{"删除", "取消"},
			CancelButton: 1,
		})
		win.Update(func() {
			if err != nil || res.Button != 0 {
				return
			}
			if err := a.lib.DeleteDeck(d.ID); err != nil {
				a.status = "删除失败：" + err.Error()
			}
			delete(a.swipes, d.ID)
			a.refresh()
			go a.lib.PruneMedia() // the deck's pictures and sounds
		})
	}()
}

// Studying
//------------------------------------------------------------------

func (a *app) openDeck(d library.Deck) {
	a.deck = d
	if a.nav.Path() != "/study" {
		a.nav.Push("/study")
	}
	a.screen = screenStudy
	a.cramMode = false
	a.session = session{started: time.Now()}
	a.answered, a.doneFor = 0, 0
	a.guide, a.guideStart = a.lib.Setting(guideSeen) != "1", time.Time{}
	a.locked = a.lib.Setting(settingLock) == "1"
	a.touring = false
	a.loadCard()
	a.maybeTour()
}

// loadCard shows the next card of the deck, in the middle.
func (a *app) loadCard() {
	a.doneShown = false
	if a.cramMode {
		a.loadCram()
		return
	}
	now := time.Now()
	card, err := a.lib.NextCard(a.deck, now)
	a.card, a.cardErr = card, ""
	if err != nil {
		a.cardErr = err.Error()
	}
	a.counts = a.lib.Counts(a.deck, now)
	a.flipped = false
	a.offset = ui.Point{}
	a.leaving = 0
	a.shownAt = now
	if card == nil {
		return
	}
	for _, side := range []library.Side{card.Question, card.Answer} {
		for _, b := range side.Blocks {
			if b.Kind == cardview.Image {
				a.bitmap(b.Src)
			}
		}
	}
	if !a.guide {
		a.playFirst(card.Question.Blocks)
	}
}

func (a *app) flip() {
	if a.card == nil || a.leaving != 0 {
		return
	}
	a.flipped = !a.flipped
	if a.flipped {
		a.playFirst(library.AnswerOnly(a.card.Answer.Blocks))
	}
}

// awayFor is where a card swiped way d goes when answered: off the
// window.
func awayFor(d dir) ui.Point {
	u := d.unit()
	return ui.Point{X: u.X * 1000, Y: u.Y * 1400}
}

// swipeAt is the way a card moved to p is being swiped, if it is, and how
// far along it is, from 0 to 1, toward answering.
func swipeAt(p ui.Point) (dir, bool, float32) {
	const commit = 110
	ax, ay := abs(p.X), abs(p.Y)
	if ax < 8 && ay < 8 {
		return 0, false, 0
	}
	var d dir
	var dist float32
	switch {
	case ay >= ax && p.Y < 0:
		d, dist = dirUp, ay
	case ay >= ax:
		d, dist = dirDown, ay
	case p.X < 0:
		d, dist = dirLeft, ax
	default:
		d, dist = dirRight, ax
	}
	return d, true, min(dist/commit, 1)
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// snap chooses where the card comes to rest from where the throw would
// carry it (MyGo's Draggable projects the pointer's velocity): away in a
// rating's direction once far enough, else back to the middle.
func (a *app) snap(p ui.Point) ui.Point {
	if a.guide || a.touring {
		return ui.Point{}
	}
	if d, ok, along := swipeAt(p); ok && along >= 1 {
		a.leaving = a.ways()[d]
		return awayFor(d)
	}
	return ui.Point{}
}

// rate sends the card away as a key does, as a swipe would.
func (a *app) rate(r library.Rating) {
	if a.card == nil || a.leaving != 0 || a.guide || a.touring || a.locked {
		return
	}
	a.leaving = r
	a.offset = awayFor(a.ways().dirOf(r))
}

// commit records the answer of a card that has gone, and shows the next.
func (a *app) commit(c *ui.Context) {
	r := a.leaving
	if a.card == nil || r == 0 {
		return
	}
	taken := time.Since(a.shownAt)
	if a.cramMode {
		a.commitCram(r, taken)
		return
	}
	if err := a.lib.Answer(a.card.Card.ID, r, time.Now(), taken); err != nil {
		c.Toast("保存失败：" + err.Error())
	} else {
		a.answered++
		a.session.add(r, taken)
		mygo.Haptics.Light()
		// No toast: quick swipes would stack them over the card. The undo
		// button stays in the header pill.
	}
	a.loadCard()
	if a.card == nil && a.answered > 0 {
		mygo.Haptics.Success()
	}
}

// suspendCurrent takes the card on screen out of study and shows the
// next; the toast can put it back.
func (a *app) suspendCurrent(c *ui.Context) {
	if a.card == nil || a.leaving != 0 {
		return
	}
	id := a.card.Card.ID
	if err := a.lib.SetSuspended(id, true); err != nil {
		c.Toast("暂停失败：" + err.Error())
		return
	}
	a.changed()
	// Going through the starred words, the card leaves the pile, which
	// would otherwise show it again at once.
	cram := a.cramMode && len(a.cram) > 0 && a.cram[0] == id
	if cram {
		a.cram = a.cram[1:]
		a.cramTotal--
	}
	c.ToastAction("这张暂停了，不会再出现", "撤销", func() {
		a.lib.SetSuspended(id, false)
		a.changed()
		if a.screen != screenStudy {
			return // left meanwhile: nothing to show again
		}
		if cram && a.cramMode {
			a.cram = append([]int64{id}, a.cram...)
			a.cramTotal++
		}
		a.loadCard()
	})
	a.loadCard()
}

// undo takes back this session's last answer. With none, it does nothing:
// the library's last answer is then one from an earlier session, maybe of
// another deck, which would change out of sight.
func (a *app) undo() {
	if a.lib == nil || a.cramMode || a.answered == 0 {
		return
	}
	if _, ok, err := a.lib.Undo(); err != nil {
		a.status = "撤销失败：" + err.Error()
		return
	} else if !ok {
		return
	}
	a.answered = max(a.answered-1, 0)
	a.session.pop()
	mygo.Haptics.Light()
	if a.screen == screenStudy {
		a.loadCard()
	}
}

// back leaves the study page.
func (a *app) back() {
	if a.nav.Path() == "/study" {
		a.nav.Back()
	}
	a.leaveStudy()
}

// leaveStudy ends a session: by back, or by the system's back gesture,
// which leaves the page on its own.
func (a *app) leaveStudy() {
	a.screen = screenHome
	a.card = nil
	a.guide = false
	a.touring = false
	studied := a.deck.Name
	a.refreshDecks(func(d library.Deck) bool {
		return d.Name == studied || strings.HasPrefix(d.Name, studied+"::") || strings.HasPrefix(studied, d.Name+"::")
	})
}

// openCard shows a card's page.
func (a *app) openCard(id int64) {
	a.nav.Push(fmt.Sprintf("/card/%d", id))
}

// keepLocked returns to the study page, locked, when the router has gone
// back from it by a key or a gesture (its own button leaves anyway).
func (a *app) keepLocked(c *ui.Context) {
	if a.locked && a.screen == screenStudy && a.nav.Path() != "/study" && a.nav.CanGoForward() {
		a.nav.Forward()
		c.Toast("已锁定")
	}
}

// setLocked locks the study page, so that no swipe or key answers a card
// or goes back, or unlocks it, and remembers which.
func (a *app) setLocked(on bool) {
	if a.leaving != 0 {
		return // a card on its way out finishes first
	}
	a.locked = on
	v := "0"
	if on {
		v = "1"
	}
	if err := a.lib.SetSetting(settingLock, v); err != nil {
		a.status = "保存设置失败：" + err.Error()
	}
	mygo.Haptics.Light()
}

func (a *app) closeGuide() {
	a.guide = false
	a.lib.SetSetting(guideSeen, "1")
	a.maybeTour()
	if a.card != nil {
		a.playFirst(a.card.Question.Blocks)
	}
}

// Pictures and sounds
//------------------------------------------------------------------

// bitmap returns a media file's picture, decoded once.
func (a *app) bitmap(name string) *ui.Bitmap {
	if b, ok := a.bitmaps[name]; ok {
		return b
	}
	var bm *ui.Bitmap
	if data, err := a.lib.Media().Get(name); err == nil {
		bm, _ = ui.DecodeBitmapScaled(data, 1600)
	}
	a.bitmaps[name] = bm // nil too, so that a missing file is not read again
	return bm
}

// playFirst plays the first sound of a side, as Anki plays a side's
// sounds when it shows.
func (a *app) playFirst(blocks []cardview.Block) {
	if a.lib.Setting(settingAutoplay) == "0" {
		return
	}
	for _, b := range blocks {
		if b.Kind == cardview.Sound {
			a.play(b.Src)
			return
		}
	}
}

func (a *app) play(name string) {
	s, ok := a.sounds[name]
	if !ok {
		if data, err := a.lib.Media().Get(name); err == nil {
			s, _ = audio.DecodeSound(data)
		}
		a.sounds[name] = s
	}
	if s != nil {
		s.Play()
	}
}

// Storage
//------------------------------------------------------------------

// A phone gives an app no path to another app's file: MyGo copies a
// package chosen in the system's picker into the cache ("picked/…") for
// the import to read. Those copies are as large as the decks, so they go
// once read, and any left from before go as the app starts.

// pickedDir is where the picker's copies are, "" where there is none.
func pickedDir() string {
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil || cache == "" {
		return ""
	}
	return filepath.Join(cache, "picked")
}

// dropPickedCopy removes a package that was imported, if it is the
// picker's copy, and its folder.
func dropPickedCopy(path string) {
	dir := pickedDir()
	if dir == "" {
		return
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return
	}
	os.Remove(path)
	os.Remove(filepath.Dir(path)) // only once empty
}

// cleanStorage removes the picker's copies left by earlier runs and the
// media no card uses, off the UI thread.
func cleanStorage(lib *library.Library) {
	go func() {
		if dir := pickedDir(); dir != "" {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				// A copy made in the last minutes may be on its way in.
				if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 10*time.Minute {
					os.RemoveAll(filepath.Join(dir, e.Name()))
				}
			}
		}
		lib.PruneMedia()
	}()
}
