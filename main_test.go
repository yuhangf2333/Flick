package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"flick/internal/library"
)

func sampleApp(t *testing.T, pkg string) *app {
	t.Helper()
	a := newApp()
	lib, err := library.Open("")
	if err != nil {
		t.Fatal(err)
	}
	a.lib = lib
	if _, err := importPackage(lib, pkg, nil); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	// The tour of the header's buttons has its own test.
	if t.Name() != "TestStudy" {
		lib.SetSetting(tourSeen, "1")
	}
	return a
}

// studyHistory answers cards of the deck 开始刷 studies on most of the
// past 24 days, and a few today, so that the charts have something to
// draw.
func studyHistory(t *testing.T, a *app) {
	t.Helper()
	deck, _, ok := a.featured()
	if !ok {
		t.Fatal("no deck to study")
	}
	now := time.Now()
	for back := 24; back >= 0; back-- {
		if back%6 == 4 { // a day off now and then
			continue
		}
		day := now.AddDate(0, 0, -back)
		start := time.Date(day.Year(), day.Month(), day.Day(), 20, 0, 0, 0, time.Local)
		if back == 0 {
			start = now.Add(-30 * time.Minute)
		}
		n := 4 + (back*7)%23
		if back == 0 {
			n = 6
		}
		for i := range n {
			at := start.Add(time.Duration(i) * 40 * time.Second)
			card, err := a.lib.NextCard(deck, at)
			if err != nil || card == nil {
				break
			}
			taken := time.Duration(8+(i*5+back)%30) * time.Second
			if err := a.lib.Answer(card.Card.ID, library.Good, at, taken); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.refresh()
}

func hasPrefix(tt *ui.Tester, prefix string) bool {
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// The view runs without a window: open a deck, read the guide, flip the
// card, swipe it up, take it back, and answer with a key.
func TestStudy(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 760)
	if !tt.HasText("牌组") || !tt.HasText("开始刷") {
		t.Fatalf("home shows %q", tt.Texts())
	}
	if err := tt.Click("英语::四级"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second) // the guide's sheet slides up from below
	if a.screen != screenStudy || a.card == nil || !a.guide || !tt.HasText("点一下看答案，往哪边滑就是哪个答案") {
		t.Fatalf("studying: screen %d, card %v, guide %v, texts %q", a.screen, a.card != nil, a.guide, tt.Texts())
	}
	if err := tt.Click("知道了，开始刷"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.guide || a.lib.Setting(guideSeen) != "1" {
		t.Fatalf("guide still open: %v, setting %q", a.guide, a.lib.Setting(guideSeen))
	}

	// Then the tour lights the header's buttons one by one; while it
	// shows, no key answers a card.
	if !a.touring || !tt.HasText(tourSteps[pillStar].body) || !tt.HasText("1 / 4") {
		t.Fatalf("tour: %v, texts %q", a.touring, tt.Texts())
	}
	saveShot(t, tt, "tour-1.png")
	tt.Key(0, ui.KeyUp)
	tt.Advance(time.Second)
	if a.answered != 0 {
		t.Fatal("a key answered a card under the tour")
	}
	for i, want := range []int{pillUndo, pillLock, pillMore} {
		if err := tt.Click("下一个"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if a.tourStep != want || !tt.HasText(tourSteps[want].body) {
			t.Fatalf("tour step %d: at %d, texts %q", i+2, a.tourStep, tt.Texts())
		}
		saveShot(t, tt, fmt.Sprintf("tour-%d.png", i+2))
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.touring || a.lib.Setting(tourSeen) != "1" {
		t.Fatalf("tour still on: %v, setting %q", a.touring, a.lib.Setting(tourSeen))
	}

	first := a.card.Card.ID
	if err := tt.Click("卡片"); err != nil {
		t.Fatal(err)
	}
	if !a.flipped {
		t.Fatal("a tap did not flip the card")
	}

	// Drag the card up and let go: it goes away and is answered Good.
	r, ok := tt.Find("卡片")
	if !ok {
		t.Fatal("no card")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		tt.Move(x, y-float32(i)*25)
	}
	if d, _, _ := swipeAt(a.offset); a.ways()[d] != library.Good && !hasPrefix(tt, "记得 · ") {
		t.Errorf("while dragging up: offset %v, texts %q", a.offset, tt.Texts())
	}
	tt.Release(x, y-200)
	tt.Advance(2 * time.Second)
	if a.answered != 1 || a.card == nil || a.card.Card.ID == first || a.flipped {
		t.Fatalf("after the swipe: answered %d, card %v", a.answered, a.card)
	}
	if got := a.session.answers; len(got) != 1 || got[0].rating != library.Good {
		t.Errorf("after the swipe: answers %v", got)
	}
	// No toast covers the card after an answer; undo lives in the header.
	if hasPrefix(tt, "记得 · ") || !tt.HasText("撤销") {
		t.Errorf("toast after answering, or no undo button: %q", tt.Texts())
	}

	// A short drag goes back to the middle and answers nothing.
	tt.Press(x, y)
	tt.Move(x+20, y)
	tt.Move(x+40, y)
	time.Sleep(150 * time.Millisecond)
	tt.Release(x+40, y)
	tt.Advance(2 * time.Second)
	if a.answered != 1 || a.offset != (ui.Point{}) {
		t.Fatalf("a short drag answered: %d, offset %v", a.answered, a.offset)
	}

	// Ctrl+Z takes it back; the left arrow answers Again.
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if a.answered != 0 {
		t.Fatalf("undo: answered %d", a.answered)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Advance(2 * time.Second)
	if a.answered != 1 {
		t.Fatalf("left arrow: answered %d", a.answered)
	}

	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if a.screen != screenHome {
		t.Fatal("back did not go home")
	}
}

// The 统计 tab, whose time chart switches range.
func TestStatsTab(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	studyHistory(t, a)
	tt := ui.NewTester(a.view, 420, 900)
	if err := tt.Click("统计页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.tab != tabStats || !tt.HasText("刷词时长") || !hasPrefix(tt, "连续 ") || tt.HasText("连续 0 天") {
		t.Fatalf("stats tab shows %q", tt.Texts())
	}
	if !tt.HasText("接下来 7 天要复习") || !hasPrefix(tt, "记住率") {
		t.Errorf("no forecast or ratings: %q", tt.Texts())
	}
	if err := tt.Click("周"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.timeRange != rangeWeek || !hasPrefix(tt, "近 7 天") {
		t.Fatalf("week: range %d, texts %q", a.timeRange, tt.Texts())
	}
	if err := tt.Click("刷词页"); err != nil {
		t.Fatal(err)
	}
	if a.tab != tabStudy || !tt.HasText("开始刷") {
		t.Fatalf("back home: tab %d, texts %q", a.tab, tt.Texts())
	}
}

// 词库 finds a word, opens its page, stars it, and the 收藏 chip lists it.
func TestWordsAndCardPage(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 900)
	if err := tt.Click("词库页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	all := a.lib.Search(library.Query{})
	if len(all) == 0 {
		t.Fatal("no cards to search")
	}
	word := all[0].Front
	a.query = word
	tt.Frame()
	if !tt.HasText(word) || !hasPrefix(tt, "1 个") && !hasPrefix(tt, "2 个") && !hasPrefix(tt, "3 个") {
		t.Errorf("searching %q shows %q", word, tt.Texts())
	}
	r, ok := tt.Find(word)
	if !ok {
		t.Fatalf("no row for %q: %q", word, tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
	if !strings.HasPrefix(a.nav.Path(), "/card/") || !tt.HasText("复习记录") || !tt.HasText("现在还记得的可能") {
		t.Fatalf("card page: path %q, texts %q", a.nav.Path(), tt.Texts())
	}
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d, _ := a.lib.CardDetail(all[0].Card.ID, time.Now()); !d.Card.Starred || !tt.HasText("取消收藏") && !hasLabel(tt, "取消收藏") {
		t.Fatalf("starring: starred %v", d.Card.Starred)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	a.query = ""
	if err := tt.Click("收藏"); err != nil { // the chip
		t.Fatal(err)
	}
	tt.Frame()
	if a.filter != library.StarredCards || !tt.HasText(word) || !hasPrefix(tt, "1 个") {
		t.Fatalf("starred chip: filter %d, texts %q", a.filter, tt.Texts())
	}
}

// 设置 is a directory: 每天的量 opens its page, where + adds new cards; back
// returns to the directory, which shows the new value. 记忆算法 opens
// FSRS-6's page straight away: there is no list of algorithms.
func TestSettings(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 900)
	if err := tt.Click("设置页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("每天的量") || !tt.HasText("记忆算法") || !tt.HasText("新词 20 · 复习 200") || tt.HasText("增加新词") {
		t.Fatalf("the directory shows %q", tt.Texts())
	}
	if err := tt.Click("每天的量"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.nav.Path() != "/settings/plan" || !tt.HasText("20 个") {
		t.Fatalf("plan page: path %q, texts %q", a.nav.Path(), tt.Texts())
	}
	if err := tt.Click("增加新词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.lib.Setting("new_per_day") != "25" || !tt.HasText("25 个") {
		t.Fatalf("new per day %q, texts %q", a.lib.Setting("new_per_day"), tt.Texts())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.nav.Path() != "/" || !tt.HasText("新词 25 · 复习 200") {
		t.Fatalf("back: path %q, texts %q", a.nav.Path(), tt.Texts())
	}
	if err := tt.Click("记忆算法"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText("艾宾浩斯") || tt.HasText("SM-2") || tt.HasText("使用中") {
		t.Fatalf("a list of algorithms: %q", tt.Texts())
	}
	if a.nav.Path() != "/settings/memory" || !tt.HasText("天后再见") || !tt.HasText("复习时还记得的比例") || !hasPrefix(tt, "约为 90% 时的 1.0 倍") {
		t.Fatalf("memory page shows %q", tt.Texts())
	}
}

// The forgetting curve's maths: at 90% a word of stability s comes back
// after s days, as FSRS defines stability; a higher target, sooner.
func TestForgettingCurve(t *testing.T) {
	f := forgettingOf(library.DefaultParams())
	if d := f.dueAfter(10, 0.9); math.Abs(d-10) > 1e-9 {
		t.Errorf("due after %v days at 90%%, want 10", d)
	}
	if r := f.recall(10, 10); math.Abs(r-0.9) > 1e-9 {
		t.Errorf("recall after s days %v, want 0.9", r)
	}
	if f.dueAfter(10, 0.95) >= f.dueAfter(10, 0.9) || f.dueAfter(10, 0.8) <= f.dueAfter(10, 0.9) {
		t.Error("a higher target should bring words back sooner")
	}
}

// Starred words are gone through apart from their schedule: a swipe left
// puts one back in the pile, up takes it out, and the round ends with its
// summary.
func TestStarredReview(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting(guideSeen, "1")
	all := a.lib.Search(library.Query{})
	for _, e := range all[:2] {
		if err := a.lib.SetStarred(e.Card.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	a.changed()
	before, _ := a.lib.CardDetail(all[0].Card.ID, time.Now())
	tt := ui.NewTester(a.view, 420, 900)
	for _, s := range []string{"词库页", "收藏", "过一遍收藏的 2 个词"} {
		if err := tt.Click(s); err != nil {
			t.Fatalf("%s: %v (%q)", s, err, tt.Texts())
		}
		tt.Advance(time.Second)
	}
	if !a.cramMode || a.card == nil || !tt.HasText("记住 0 / 2") {
		t.Fatalf("cram: mode %v, card %v, texts %q", a.cramMode, a.card != nil, tt.Texts())
	}
	for _, k := range []ui.Key{ui.KeyLeft, ui.KeyUp, ui.KeyUp, ui.KeyUp} {
		tt.Key(0, k)
		tt.Advance(2 * time.Second)
	}
	if a.card != nil || a.cramKnown != 2 || !tt.HasText("收藏的词过完了") || !tt.HasText("这一轮") && !tt.HasText("个词") {
		t.Fatalf("after the round: card %v, known %d, texts %q", a.card != nil, a.cramKnown, tt.Texts())
	}
	after, _ := a.lib.CardDetail(all[0].Card.ID, time.Now())
	if len(after.Reviews) != len(before.Reviews) || after.Card.Due != before.Card.Due {
		t.Errorf("going through starred words changed the schedule: %d → %d reviews", len(before.Reviews), len(after.Reviews))
	}
	if err := tt.Click("回到首页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.screen != screenHome || a.nav.Path() != "/" {
		t.Fatalf("back home: screen %d, path %q", a.screen, a.nav.Path())
	}
}

// A preset in 设置 changes what the swipes and arrow keys answer, and a
// way's menu swaps two answers.
func TestSwipeDirections(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 1600)
	if err := tt.Click("设置页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("滑动方向"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("右滑记得"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	m := a.ways()
	if m[dirRight] != library.Good || m[dirLeft] != library.Again || !m.valid() {
		t.Fatalf("after the preset: %v", m.describe())
	}
	a.nav.Back()
	tt.Advance(time.Second)
	if !tt.HasText("右滑记得") {
		t.Errorf("the directory doesn't show the preset: %q", tt.Texts())
	}
	// Swapping keeps one answer each.
	m2 := m.with(dirUp, library.Good)
	if !m2.valid() || m2[dirUp] != library.Good || m2[dirRight] != m[dirUp] {
		t.Fatalf("swap: %v → %v", m.describe(), m2.describe())
	}
	// Studying: the right arrow, as a swipe right, now answers 记得.
	a.lib.SetSetting(guideSeen, "1")
	if err := tt.Click("刷词页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("开始刷"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyRight)
	tt.Advance(2 * time.Second)
	if got := a.session.answers; a.answered != 1 || len(got) != 1 || got[0].rating != library.Good {
		t.Fatalf("right arrow: answered %d, texts %q", a.answered, tt.Texts())
	}
	// A broken setting falls back to the first preset.
	a.lib.SetSetting(settingSwipes, "3311")
	if a.ways() != defaultSwipes {
		t.Errorf("a broken map was used: %v", a.ways().describe())
	}
}

// The guide plays its demo: it moves through the four ways in turn.
func TestGuideDemo(t *testing.T) {
	seen := map[int]bool{}
	for ms := 0; ms < int((demoTap+4*demoSwipe)/time.Millisecond); ms += 100 {
		if step, out, next := demoAt(time.Duration(ms) * time.Millisecond); out {
			seen[step] = true
		} else if next <= 0 {
			t.Fatalf("no next frame at %dms", ms)
		}
	}
	for _, step := range []int{-1, 0, 1, 2, 3} {
		if !seen[step] {
			t.Errorf("the demo never shows step %d", step)
		}
	}
}

func hasLabel(tt *ui.Tester, s string) bool {
	_, ok := tt.Find(s)
	return ok
}

func TestEmptyHome(t *testing.T) {
	a := newApp()
	a.lib, _ = library.Open("")
	a.refresh()
	tt := ui.NewTester(a.view, 420, 760)
	if !tt.HasText("从一个 Anki 牌组开始") {
		t.Fatalf("empty home shows %q", tt.Texts())
	}
}

// TestScreenshots draws the screens into SCREENSHOT_DIR, when set, from
// the package ANKI_PACKAGE names or else the sample.
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("set SCREENSHOT_DIR to draw the screens")
	}
	pkg := os.Getenv("ANKI_PACKAGE")
	if pkg == "" {
		pkg = "internal/anki/testdata/sample.apkg"
	}
	save := func(tt *ui.Tester, name string) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	// settle lets what the last input started finish.
	settle := func(tt *ui.Tester) {
		tt.Frame()
		tt.Advance(time.Second)
	}

	empty := newApp()
	empty.lib, _ = library.Open("")
	empty.refresh()
	et := ui.NewTester(empty.view, 420, 800)
	settle(et)
	save(et, "0-empty.png")

	a := sampleApp(t, pkg)
	a.status = ""
	studyHistory(t, a)
	tt := ui.NewTester(a.view, 420, 800)
	settle(tt)
	save(tt, "1-home.png")
	// The other tabs, and a card's page.
	for _, s := range []struct{ tab, file string }{{"统计页", "1b-stats.png"}, {"词库页", "1d-words.png"}, {"设置页", "1f-settings.png"}} {
		if err := tt.Click(s.tab); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		save(tt, s.file)
	}
	if err := tt.Click("统计页"); err != nil {
		t.Fatal(err)
	}
	tt.Scroll(210, 600, 0, 900)
	settle(tt)
	save(tt, "1c-stats-more.png")
	if err := tt.Click("词库页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if e := a.lib.Search(library.Query{}); len(e) > 0 {
		a.openCard(e[0].Card.ID)
		settle(tt)
		save(tt, "1e-card.png")
		a.nav.Back()
		settle(tt)
	}
	if err := tt.Click("刷词页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// As a user does: start the day's work, which opens the guide.
	if err := tt.Click("开始刷"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	save(tt, "2-guide.png")
	if err := tt.Click("知道了，开始刷"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	save(tt, "3-front.png")
	// Tap the card near its top: its middle may hold a sound's button.
	r, _ := tt.Find("卡片")
	tt.ClickAt(r.X+r.W/2, r.Y+24)
	tt.Advance(time.Second)
	save(tt, "4-back.png")
	// Held mid-swipe, up: the card shows the rating it points at.
	x, y := r.X+r.W/2, r.Y+24
	tt.Press(x, y)
	for i := 1; i <= 4; i++ {
		tt.Move(x-8, y-float32(i)*24)
	}
	save(tt, "5-drag-up.png")
	tt.Release(x-8, y-96)
	settle(tt)

	// The card and home again, in dark mode.
	tt.SetDark(true)
	settle(tt)
	save(tt, "6-dark-card.png")
	a.back()
	settle(tt)
	save(tt, "7-dark-home.png")

	// On phones: an iPhone's screen, with its notch and home indicator.
	phone := ui.NewTester(a.view, 393, 852)
	phone.SetInsets(59, 0, 34, 0)
	settle(phone)
	save(phone, "p1-home.png")
	for _, s := range []struct{ tab, file string }{{"词库页", "p2-words.png"}, {"统计页", "p3-stats.png"}, {"设置页", "p4-settings.png"}} {
		if err := phone.Click(s.tab); err != nil {
			t.Fatal(err)
		}
		settle(phone)
		save(phone, s.file)
	}
	if err := phone.Click("刷词页"); err != nil {
		t.Fatal(err)
	}
	settle(phone)
	// A round of the starred words, and its summary.
	for _, e := range a.lib.Search(library.Query{})[:3] {
		a.lib.SetStarred(e.Card.ID, true)
	}
	a.changed()
	a.startCram()
	settle(phone)
	save(phone, "p5-cram.png")
	for range 3 {
		phone.Key(0, ui.KeyUp)
		phone.Advance(800 * time.Millisecond)
	}
	settle(phone)
	save(phone, "p6-done.png")
	a.back()
	settle(phone)

	// The guide, caught as its card is tapped and as it is swiped up and
	// left; and the swipe settings.
	a.openGuide()
	phone.Frame()
	phone.Advance(900 * time.Millisecond)
	save(phone, "p7-guide-tap.png")
	phone.Advance(demoTap - 900*time.Millisecond + 700*time.Millisecond)
	save(phone, "p8-guide-up.png")
	phone.Advance(demoSwipe)
	save(phone, "p9-guide-left.png")
	a.closeGuide()
	settle(phone)
	if err := phone.Click("设置页"); err != nil {
		t.Fatal(err)
	}
	settle(phone)
	save(phone, "p11-settings.png")
	for _, s := range []struct{ entry, file string }{
		{"滑动方向", "p10-swipe-settings.png"},
		{"记忆算法", "p12-memory.png"},
		{"每天的量", "p14-plan.png"},
	} {
		if err := phone.Click(s.entry); err != nil {
			t.Fatal(err)
		}
		settle(phone)
		save(phone, s.file)
		a.nav.Back()
		settle(phone)
	}
	if err := phone.Click("刷词页"); err != nil {
		t.Fatal(err)
	}
	settle(phone)

	// 记忆算法 after months of reviews: ready to fit, the fit, and in use.
	b := sampleApp(t, pkg)
	b.status = ""
	longHistory(t, b, 150)
	fp := ui.NewTester(b.view, 393, 852)
	fp.SetInsets(59, 0, 34, 0)
	settle(fp)
	if err := fp.Click("设置页"); err != nil {
		t.Fatal(err)
	}
	settle(fp)
	if err := fp.Click("记忆算法"); err != nil {
		t.Fatal(err)
	}
	settle(fp)
	if r, ok := fp.Find("按你的记录调整"); ok {
		fp.Scroll(196, 500, 0, r.Y-130)
	}
	settle(fp)
	save(fp, "p15-fit-ready.png")
	if err := fp.Click("开始调整"); err != nil {
		t.Fatal(err)
	}
	fp.Frame()
	fp.Advance(200 * time.Millisecond)
	save(fp, "p16-fit-running.png")
	waitFit(t, b, fp)
	fp.Advance(250 * time.Millisecond)
	save(fp, "p17-fit-result-moving.png")
	settle(fp)
	save(fp, "p17-fit-result.png")
	if fp.HasText("用新参数") {
		if err := fp.Click("用新参数"); err != nil {
			t.Fatal(err)
		}
		settle(fp)
		save(fp, "p18-fit-used.png")
		fp.Scroll(196, 400, 0, -2000)
		settle(fp)
		save(fp, "p19-memory-fitted.png")
	}
}

// longHistory studies the deck 开始刷 studies every day for the past days
// days, as someone does who mostly remembers: some answers 忘了, a few 模糊
// or 简单, every card due that day, and the day's new ones.
func longHistory(t *testing.T, a *app, days int) {
	t.Helper()
	deck, _, ok := a.featured()
	if !ok {
		t.Fatal("no deck to study")
	}
	now := time.Now()
	seed := uint32(7)
	next := func() uint32 { // xorshift: the same history every run
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return seed
	}
	for back := days; back >= 1; back-- {
		day := now.AddDate(0, 0, -back)
		at := time.Date(day.Year(), day.Month(), day.Day(), 20, 0, 0, 0, time.Local)
		for range 400 {
			card, err := a.lib.NextCard(deck, at)
			if err != nil || card == nil {
				break
			}
			r := library.Good
			switch n := next() % 100; {
			case n < 12:
				r = library.Again
			case n < 20:
				r = library.Hard
			case n < 28:
				r = library.Easy
			}
			if err := a.lib.Answer(card.Card.ID, r, at, 9*time.Second); err != nil {
				t.Fatal(err)
			}
			at = at.Add(20 * time.Second)
		}
	}
	a.refresh()
}

// waitFit lets a fit started on the page finish, on its own goroutine.
func waitFit(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	for range 600 {
		if j := a.fitting; j == nil {
			return
		} else if _, done, _, _ := j.state(); done {
			tt.Frame()
			return
		}
		time.Sleep(25 * time.Millisecond)
		tt.Advance(25 * time.Millisecond)
	}
	t.Fatal("the fit did not finish in 15 s")
}

// 设置 › 记忆算法: too few reviews to fit at first; after months of them,
// the fit runs, beats the defaults, and is used, then the defaults again.
func TestFitSettings(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 900)
	open := func() {
		t.Helper()
		a.nav.Push("/settings/memory")
		tt.Advance(time.Second)
	}
	open()
	if !hasPrefix(tt, "还差 ") {
		t.Fatalf("with no reviews the page shows %q", tt.Texts())
	}
	a.nav.Back()
	tt.Advance(time.Second)

	longHistory(t, a, 150)
	n := a.lib.History().Reviews()
	if n < library.MinFitReviews {
		t.Fatalf("150 days gave %d reviews, fewer than %d", n, library.MinFitReviews)
	}
	open()
	if !tt.HasText(fmt.Sprintf("可以按你的 %d 次复习调整", n)) {
		t.Fatalf("after 150 days the page shows %q", tt.Texts())
	}
	if err := tt.Click("开始调整"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitFit(t, a, tt)
	tt.Advance(time.Second)
	if !tt.HasText("调整好了") || !hasPrefix(tt, "准了 ") {
		t.Fatalf("after the fit the page shows %q", tt.Texts())
	}
	if err := tt.Click("用新参数"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	fit, custom := a.lib.CurrentFit()
	if !custom || fit.Reviews != n || a.lib.Params() == library.DefaultParams() {
		t.Fatalf("in use: %v, %d reviews, params %v", custom, fit.Reviews, a.lib.Params())
	}
	if !tt.HasText(fmt.Sprintf("已按你的 %d 次复习调整", n)) || !tt.HasText("FSRS-6 · 你的参数") {
		t.Fatalf("with the fit in use the page shows %q", tt.Texts())
	}
	a.nav.Back()
	tt.Advance(time.Second)
	if err := tt.Click("设置页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("你的参数 · 90%") {
		t.Errorf("the directory shows %q", tt.Texts())
	}
	open()
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if _, custom := a.lib.CurrentFit(); custom || a.lib.Params() != library.DefaultParams() {
		t.Fatal("恢复默认 kept the fit")
	}
	if !tt.HasText(fmt.Sprintf("可以按你的 %d 次复习调整", n)) {
		t.Fatalf("back to the defaults the page shows %q", tt.Texts())
	}
}

// Locked, the study page stays on Android's back (a swipe from a screen
// edge) and on Escape; unlocked, they go back home. The lock is kept.
func TestStudyLock(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting(guideSeen, "1")
	tt := ui.NewTester(a.view, 420, 760)
	open := func() {
		t.Helper()
		if err := tt.Click("英语::四级"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if a.nav.Path() != "/study" || a.card == nil {
			t.Fatalf("not studying: path %q", a.nav.Path())
		}
	}
	open()
	if err := tt.Click("锁定"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.locked || a.lib.Setting(settingLock) != "1" {
		t.Fatalf("lock: locked %v, setting %q", a.locked, a.lib.Setting(settingLock))
	}
	// Locked, neither a key nor a drag answers the card.
	first := a.card.Card.ID
	tt.Key(0, ui.KeyUp)
	tt.Advance(time.Second)
	r, ok := tt.Find("卡片")
	if !ok {
		t.Fatal("no card")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		tt.Move(x, y-float32(i)*25)
	}
	tt.Release(x, y-200)
	tt.Advance(2 * time.Second)
	if a.answered != 0 || a.card == nil || a.card.Card.ID != first {
		t.Fatalf("locked, the card was answered: answered %d", a.answered)
	}
	for _, k := range []ui.Key{ui.KeyBack, ui.KeyEscape} {
		tt.Key(0, k)
		tt.Advance(time.Second)
		if a.nav.Path() != "/study" || a.screen != screenStudy {
			t.Fatalf("locked, key %v left the page: path %q", k, a.nav.Path())
		}
	}
	if err := tt.Click("解锁"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	tt.Advance(time.Second)
	if a.nav.Path() == "/study" || a.screen == screenStudy {
		t.Fatalf("unlocked, back stayed: path %q", a.nav.Path())
	}
	// Locked again, the next session opens locked.
	a.lib.SetSetting(settingLock, "1")
	open()
	if !a.locked || !tt.HasText("解锁") && !hasLabel(tt, "解锁") {
		t.Fatalf("the lock was not kept: %v", a.locked)
	}
}

// 设置 › 记忆算法: FSRS-6 alone, what each answer gives with it, and steps
// typed in Chinese kept in the canonical form. A library set to another
// algorithm before is set back to FSRS-6 when it opens.
func TestAlgorithmSettings(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting("algorithm", "sm2")
	useFSRS(a.lib)
	if got := a.lib.Setting("algorithm"); got != "fsrs" {
		t.Fatalf("algorithm %q after opening, want fsrs", got)
	}
	tt := ui.NewTester(a.view, 420, 1400)
	a.nav.Push("/settings/memory")
	tt.Advance(time.Second)
	if !tt.HasText("新词") || !tt.HasText("隔 10 天") || !tt.HasText("目标记住率") || !tt.HasText("新词步骤") {
		t.Fatalf("记忆算法 shows %q", tt.Texts())
	}
	if tt.HasText("简单间隔") || tt.HasText("用这个") {
		t.Fatalf("SM-2's settings on the page: %q", tt.Texts())
	}
	// The box sits at the end of the row named 新词步骤.
	r, ok := tt.Find("新词步骤")
	if !ok {
		t.Fatal("no 新词步骤 row")
	}
	x, y := float32(420-pagePad-60), r.Y+r.H/2
	tt.Press(x, y)
	tt.Release(x, y)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2分钟 15分钟")
	tt.Advance(time.Second)
	if got := a.lib.Setting("learn_steps"); got != "2m 15m" {
		t.Fatalf("learn steps %q, texts %q", got, tt.Texts())
	}
	if !tt.HasText("2分钟") {
		t.Fatalf("a new word's 忘了 should give 2 minutes: %q", tt.Texts())
	}
}

// 滑动方向: 自定义 is there from the start; with a map of the user's own
// kept, it brings it back.
func TestCustomSwipes(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 900)
	a.nav.Push("/settings/swipes")
	tt.Advance(time.Second)
	if !tt.HasText("自定义") {
		t.Fatalf("no 自定义 at first: %q", tt.Texts())
	}
	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.ways() != defaultSwipes {
		t.Fatalf("自定义 with nothing kept changed the map to %v", a.ways())
	}
	a.lib.SetSetting(settingCustomSwipes, "1234")
	tt.Frame()
	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := a.ways().String(); got != "1234" {
		t.Fatalf("自定义 gave %q, want the kept 1234", got)
	}
	if err := tt.Click("上滑记得"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.ways() != defaultSwipes || !tt.HasText("自定义") {
		t.Fatalf("back to the preset: %v, texts %q", a.ways(), tt.Texts())
	}
}

// 专题: the verb pack has a form for each person of every card, and
// adding it makes a deck once, which the button then studies.
func TestTopics(t *testing.T) {
	for _, tp := range topics {
		cards := tp.cards()
		if len(cards) == 0 {
			t.Errorf("%s has no cards", tp.id)
		}
		seen := map[string]bool{}
		for _, c := range cards {
			if seen[c.key()] {
				t.Errorf("%s: %q twice", tp.id, c.key())
			}
			seen[c.key()] = true
			if len(c.forms) != 4 {
				t.Errorf("%s: %q has %d forms", tp.id, c.key(), len(c.forms))
			}
		}
	}

	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting(guideSeen, "1")
	tt := ui.NewTester(a.view, 420, 800)
	if err := tt.Click("专题页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("常见动词变位"); err != nil {
		t.Fatalf("%v: 专题 shows %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if a.nav.Path() != "/topic/pt-verbs" || !tt.HasText("ser") {
		t.Fatalf("topic page: path %q, texts %q", a.nav.Path(), tt.Texts())
	}
	n := len(topics[0].cards())
	decks := len(a.lib.Decks)
	if err := tt.Click("开始"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	d, ok := a.topicDeck(topics[0])
	if !ok || len(a.lib.Decks) != decks+1 || a.totals[d.ID] != n {
		t.Fatalf("added: %v, decks %d → %d, cards %d of %d", ok, decks, len(a.lib.Decks), a.totals[d.ID], n)
	}
	if a.nav.Path() != "/study" || a.card == nil || a.card.Card.DeckID != d.ID {
		t.Fatalf("not studying the topic: path %q", a.nav.Path())
	}
	a.back()
	tt.Advance(time.Second)
	a.addTopic(topics[0]) // again: studies the same deck
	if len(a.lib.Decks) != decks+1 || len(a.lib.Search(library.Query{Deck: &d})) != n {
		t.Fatalf("adding again made decks %d, cards %d", len(a.lib.Decks), len(a.lib.Search(library.Query{Deck: &d})))
	}
}

// The 词库 list builds only the rows in view, so that scrolling a deck of
// thousands of words costs what a screen of them does; the search box
// stays on top as it scrolls.
func TestWordListBuildsVisibleRows(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	tt := ui.NewTester(a.view, 420, 800)
	if err := tt.Click("词库页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("word000") || tt.HasText("word200") || !hasPrefix(tt, "308 个") {
		t.Fatalf("words tab shows %q", tt.Texts())
	}
	tt.Scroll(210, 600, 0, 4000)
	tt.Advance(time.Second)
	if tt.HasText("word000") {
		t.Fatalf("scrolled list still shows its first row")
	}
	if err := tt.Click("搜索单词"); err != nil {
		t.Fatalf("search box scrolled away: %v", err)
	}
	tt.Type("word299")
	tt.Advance(time.Second)
	if !tt.HasText("word299") || !hasPrefix(tt, "1 个") {
		t.Fatalf("searching after scrolling shows %q", tt.Texts())
	}
}

// saveShot writes the tester's frame to $FLICK_SHOTS, when it is set.
func saveShot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("FLICK_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// 暂停这张 while going through the starred words takes the card out of the
// pile, and the pile opens locked if the study page was left locked.
func TestCramSuspendAndLock(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting(guideSeen, "1")
	a.lib.SetSetting(settingLock, "1")
	all := a.lib.Search(library.Query{})
	for _, e := range all[:2] {
		a.lib.SetStarred(e.Card.ID, true)
	}
	a.changed()
	tt := ui.NewTester(a.view, 420, 900)
	a.startCram()
	tt.Advance(time.Second)
	if !a.locked {
		t.Fatal("the starred words opened unlocked, though the lock was on")
	}
	first := a.card.Card.ID
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("暂停这张（不再出现）"); err != nil {
		t.Fatalf("%v (%q)", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if a.card == nil || a.card.Card.ID == first || a.cramTotal != 1 || len(a.cram) != 1 {
		t.Fatalf("after 暂停: card %v (first %d), total %d, pile %v", a.card, first, a.cramTotal, a.cram)
	}
}

// The home page's figures are read again once a new study day begins, as
// when the app comes back to the front in the morning.
func TestNewDayRefreshes(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	if a.day.IsZero() {
		t.Fatal("refresh did not note the day")
	}
	d := a.lib.Decks[0]
	a.dues[d.ID] = library.QueueCounts{} // as read yesterday, all done
	a.newDay()
	if a.dues[d.ID].Total() != 0 {
		t.Fatal("read again on the same day")
	}
	a.day = a.day.AddDate(0, 0, -1)
	a.newDay()
	if a.dues[d.ID].Total() == 0 {
		t.Fatal("a new day left yesterday's figures")
	}
}

// 撤销 at the start of a session leaves the earlier sessions' answers.
func TestUndoKeepsEarlierSessions(t *testing.T) {
	a := sampleApp(t, "internal/anki/testdata/sample.apkg")
	a.lib.SetSetting(guideSeen, "1")
	tt := ui.NewTester(a.view, 420, 800)
	a.openDeck(a.lib.Decks[0])
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyUp)
	tt.Advance(2 * time.Second)
	if a.answered != 1 {
		t.Fatalf("answered %d", a.answered)
	}
	a.back()
	tt.Advance(time.Second)
	a.openDeck(a.lib.Decks[0])
	tt.Advance(time.Second)
	a.undo()
	if d := a.lib.Days(nil, time.Now(), 1)[0]; d.Answered != 1 {
		t.Fatalf("undo at the start of a session took back an earlier answer: %d answered today", d.Answered)
	}
}
