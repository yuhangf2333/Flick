package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"douyin_word/internal/cardview"
)

const studyFixture = "../anki/testdata/sample.apkg"

func openStudyLibrary(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func importStudyFixture(t *testing.T, dir string) *Library {
	t.Helper()
	l := openStudyLibrary(t, dir)
	importSample(t, l, studyFixture)
	return l
}

func studyTime(day, hour, minute int) time.Time {
	return time.Date(2024, time.January, day, hour, minute, 0, 0, time.Local)
}

func studyDeck(t *testing.T, l *Library, name string) Deck {
	t.Helper()
	for _, d := range l.Decks {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("no deck %q", name)
	return Deck{}
}

func studyFixtureCard(t *testing.T, l *Library, front string, ord int) *Card {
	t.Helper()
	for i := range l.Cards {
		c := &l.Cards[i]
		note, ok := l.Note(c.NoteID)
		if ok && len(note.Fields) > 0 && note.Fields[0] == front && c.Ord == ord {
			return c
		}
	}
	t.Fatalf("no card with front %q and ordinal %d", front, ord)
	return nil
}

func nextStudyCard(t *testing.T, l *Library, deck Deck, now time.Time) *StudyCard {
	t.Helper()
	c, err := l.NextCard(deck, now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func requireStudyCard(t *testing.T, l *Library, deck Deck, now time.Time) *StudyCard {
	t.Helper()
	c := nextStudyCard(t, l, deck, now)
	if c == nil {
		t.Fatalf("no study card for %q at %v", deck.Name, now)
	}
	return c
}

func setStudySetting(t *testing.T, l *Library, key, value string) {
	t.Helper()
	if err := l.SetSetting(key, value); err != nil {
		t.Fatal(err)
	}
}

func answerStudyCard(t *testing.T, l *Library, id int64, rating Rating, now time.Time) {
	t.Helper()
	if err := l.Answer(id, rating, now, 1234*time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func undoStudyCard(t *testing.T, l *Library, wantID int64, wantOK bool) {
	t.Helper()
	id, ok, err := l.Undo()
	if err != nil || ok != wantOK || (ok && id != wantID) {
		t.Fatalf("Undo() = (%d, %t, %v), want (%d, %t, nil)", id, ok, err, wantID, wantOK)
	}
}

func TestStudyFixtureCounts(t *testing.T) {
	l := importStudyFixture(t, "")
	now := studyTime(15, 12, 0)
	english := studyDeck(t, l, "英语::四级")
	japanese := studyDeck(t, l, "日语")
	if got := l.Counts(english, now); got != (QueueCounts{New: 20}) {
		t.Fatalf("English counts = %+v", got)
	}
	if got := l.Counts(japanese, now); got != (QueueCounts{New: 1}) {
		t.Fatalf("Japanese counts = %+v", got)
	}
	apple := *studyFixtureCard(t, l, "apple", 0)
	if apple.State != ReviewState || apple.Interval != 3 || apple.Ease != 2.5 || apple.Due.IsZero() {
		t.Fatalf("imported review state = %+v", apple)
	}
	if got := l.Counts(english, apple.Due.AddDate(0, 0, -2)).Review; got != 0 {
		t.Fatalf("early reviews = %d, want 0", got)
	}
	setStudySetting(t, l, "new_per_day", "0")
	if got := l.Counts(english, apple.Due.AddDate(0, 0, 1)); got != (QueueCounts{Review: 1}) {
		t.Fatalf("due counts = %+v", got)
	}
	c := requireStudyCard(t, l, english, apple.Due)
	if c.Card.ID != apple.ID || cardview.PlainText(c.Question.Blocks) != "apple" {
		t.Fatalf("imported review = %+v", c)
	}
}

func TestStudyLearningGraduationAndReviewLapse(t *testing.T) {
	l := importStudyFixture(t, "")
	deck := studyDeck(t, l, "英语::四级")
	now := studyTime(15, 12, 0)
	setStudySetting(t, l, "new_per_day", "1")
	c := requireStudyCard(t, l, deck, now)
	id := c.Card.ID
	if c.Card.State != New {
		t.Fatalf("first card state = %v, want New", c.Card.State)
	}
	for i, rating := range Ratings {
		if c.Previews[i].Rating != rating {
			t.Fatalf("preview %d rating = %v, want %v", i, c.Previews[i].Rating, rating)
		}
	}
	if c.Previews[0].Label != "1分钟" || c.Previews[1].Interval != 330*time.Second || c.Previews[2].Label != "10分钟" {
		t.Fatalf("new previews = %+v", c.Previews)
	}
	answerStudyCard(t, l, id, Again, now)
	first := now.Add(time.Minute)
	for _, at := range []time.Time{now, first} {
		c = requireStudyCard(t, l, deck, at)
		if c.Card.ID != id || c.Card.State != Learning || !c.Card.Due.Equal(first) {
			t.Fatalf("first learning step = %+v", c.Card)
		}
	}
	answerStudyCard(t, l, id, Good, first)
	second := first.Add(10 * time.Minute)
	c = requireStudyCard(t, l, deck, second)
	if c.Card.ID != id || !c.Card.Due.Equal(second) || c.Previews[2].Interval != 24*time.Hour || c.Previews[2].Label != "1天" {
		t.Fatalf("second learning step = %+v", c)
	}
	answerStudyCard(t, l, id, Good, second)
	if c = nextStudyCard(t, l, deck, second); c != nil {
		t.Fatalf("graduated card left in the queue: %+v", c.Card)
	}
	setStudySetting(t, l, "new_per_day", "0")
	due := studyTime(16, 4, 0)
	c = requireStudyCard(t, l, deck, due)
	if c.Card.ID != id || c.Card.State != ReviewState || c.Card.Reps != 3 || c.Card.Interval != 1 || !c.Card.Due.Equal(due) || c.Previews[0].Label != "10分钟" {
		t.Fatalf("graduated card = %+v", c)
	}
	answerStudyCard(t, l, id, Again, due)
	retry := due.Add(10 * time.Minute)
	c = requireStudyCard(t, l, deck, retry)
	if c.Card.State != Relearning || c.Card.Lapses != 1 || !c.Card.Due.Equal(retry) || c.Previews[1].Label != "15分钟" {
		t.Fatalf("relearning card = %+v", c)
	}
	answerStudyCard(t, l, id, Good, retry)
	i := l.cardIndex(id)
	if i < 0 || l.Cards[i].State != ReviewState {
		t.Fatalf("card %d did not return to review", id)
	}
}

func TestStudyDailyLimitsRolloverAndUndo(t *testing.T) {
	l := importStudyFixture(t, "")
	deck := studyDeck(t, l, "英语::四级")
	before := studyTime(15, 3, 50)
	after := studyTime(15, 4, 0)
	setStudySetting(t, l, "new_per_day", "1")
	setStudySetting(t, l, "reviews_per_day", "1")
	oldest := studyFixtureCard(t, l, "word000", 0)
	latest := studyFixtureCard(t, l, "word001", 0)
	for _, c := range []*Card{oldest, latest} {
		c.State, c.Due, c.Interval = ReviewState, before.AddDate(0, 0, -1), 3
	}
	limits := QueueCounts{New: 1, Review: 1}
	if got := l.Counts(deck, before); got != limits {
		t.Fatalf("initial counts = %+v, want %+v", got, limits)
	}
	first := requireStudyCard(t, l, deck, before)
	if first.Card.ID != oldest.ID {
		t.Fatalf("first card = %d, want %d", first.Card.ID, oldest.ID)
	}
	answerStudyCard(t, l, first.Card.ID, Good, before)
	second := requireStudyCard(t, l, deck, before)
	if second.Card.State != New {
		t.Fatalf("second card state = %v, want New", second.Card.State)
	}
	answerStudyCard(t, l, second.Card.ID, Easy, before)
	if got := l.Counts(deck, before); got.Total() != 0 {
		t.Fatalf("counts after using both limits = %+v", got)
	}
	if c := nextStudyCard(t, l, deck, before); c != nil {
		t.Fatalf("card after hitting both limits = %+v", c.Card)
	}
	if got := l.Counts(deck, after); got != limits {
		t.Fatalf("counts after rollover = %+v, want %+v", got, limits)
	}
	if c := requireStudyCard(t, l, deck, after); c.Card.ID != latest.ID {
		t.Fatalf("first card after rollover = %d, want %d", c.Card.ID, latest.ID)
	}
	undoStudyCard(t, l, second.Card.ID, true)
	if got := l.Counts(deck, before); got != (QueueCounts{New: 1}) {
		t.Fatalf("counts after undoing new answer = %+v", got)
	}
	undoStudyCard(t, l, first.Card.ID, true)
	if got := l.Counts(deck, before); got != limits {
		t.Fatalf("counts after undoing review answer = %+v, want %+v", got, limits)
	}
}

func TestStudyQueuePriorityAndLearnAhead(t *testing.T) {
	l := importStudyFixture(t, "")
	deck := studyDeck(t, l, "英语::四级")
	now := studyTime(15, 12, 0)
	for i := range l.Cards {
		l.Cards[i].Suspended = true
	}
	featured := []struct {
		front    string
		state    State
		due      time.Time
		position int64
		interval int
	}{
		{"word006", Learning, now, 0, 0},
		{"word005", ReviewState, now.AddDate(0, 0, -2), 0, 3},
		{"word004", New, time.Time{}, 1, 0},
		{"word003", ReviewState, now.AddDate(0, 0, -1), 0, 3},
		{"word002", New, time.Time{}, 2, 0},
		{"word001", Relearning, now.Add(20 * time.Minute), 0, 1},
		{"word000", Learning, now.Add(20*time.Minute + time.Second), 0, 0},
	}
	var order []int64
	for _, f := range featured {
		c := studyFixtureCard(t, l, f.front, 0)
		c.Suspended, c.State, c.Due, c.Position, c.Interval = false, f.state, f.due, f.position, f.interval
		order = append(order, c.ID)
	}
	if got := l.Counts(deck, now); got != (QueueCounts{New: 2, Learning: 3, Review: 2}) {
		t.Fatalf("featured counts = %+v", got)
	}
	for _, id := range order[:len(order)-1] {
		c := requireStudyCard(t, l, deck, now)
		if c.Card.ID != id {
			t.Fatalf("next card = %d, want %d", c.Card.ID, id)
		}
		answerStudyCard(t, l, id, Easy, now)
	}
	if c := nextStudyCard(t, l, deck, now); c != nil {
		t.Fatalf("card beyond the learn-ahead cutoff = %+v", c.Card)
	}
	if got := l.Counts(deck, now); got != (QueueCounts{Learning: 1}) {
		t.Fatalf("counts with one card outside learn-ahead = %+v", got)
	}
	if c := requireStudyCard(t, l, deck, now.Add(time.Second)); c.Card.ID != order[len(order)-1] {
		t.Fatalf("first card inside learn-ahead = %d, want %d", c.Card.ID, order[len(order)-1])
	}
}

func TestStudyUndoRestoresProgressAcrossReopens(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	now := studyTime(15, 12, 0)
	id := studyFixtureCard(t, l, "word000", 0).ID
	cardJSON := func(l *Library) string {
		c := studyFixtureCard(t, l, "word000", 0)
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	original := cardJSON(l)
	answerStudyCard(t, l, id, Hard, now)
	answerStudyCard(t, l, id, Good, now.Add(330*time.Second))
	previous := cardJSON(l)
	answerStudyCard(t, l, id, Easy, now.Add(930*time.Second))
	answered := cardJSON(l)

	l = openStudyLibrary(t, dir)
	if got := cardJSON(l); got != answered {
		t.Fatalf("reopened answered card = %s, want %s", got, answered)
	}
	undoStudyCard(t, l, id, true)
	if got := cardJSON(l); got != previous {
		t.Fatalf("undone card = %s, want %s", got, previous)
	}
	l = openStudyLibrary(t, dir)
	if got := cardJSON(l); got != previous {
		t.Fatalf("reopened undone card = %s, want %s", got, previous)
	}
	undoStudyCard(t, l, id, true)
	undoStudyCard(t, l, id, true)
	if got := cardJSON(l); got != original {
		t.Fatalf("original card = %s, want %s", got, original)
	}
	undoStudyCard(t, l, 0, false)
}

func TestStudySettingsPersistAndAffectPreviews(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	for key, want := range map[string]string{
		"new_per_day": "20", "reviews_per_day": "200", "desired_retention": "0.9", "day_rollover_hour": "4", "guide_seen": "",
	} {
		if got := l.Setting(key); got != want {
			t.Errorf("Setting(%q) = %q, want %q", key, got, want)
		}
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	now := studyTime(15, 12, 0)
	deck := studyDeck(t, l, "日语")
	old := requireStudyCard(t, l, deck, now)
	setStudySetting(t, l, "guide_seen", "true")
	setStudySetting(t, l, "desired_retention", "0.95")
	setStudySetting(t, l, "day_rollover_hour", "5")
	l = openStudyLibrary(t, dir)
	for key, want := range map[string]string{"guide_seen": "true", "desired_retention": "0.95", "day_rollover_hour": "5"} {
		if got := l.Setting(key); got != want {
			t.Errorf("reopened Setting(%q) = %q, want %q", key, got, want)
		}
	}
	for key, bad := range map[string]string{"desired_retention": "NaN", "day_rollover_hour": "24", "new_per_day": "-1", "reviews_per_day": "1.5"} {
		old := l.Setting(key)
		if err := l.SetSetting(key, bad); err == nil || l.Setting(key) != old {
			t.Errorf("SetSetting(%q, %q) = %v, current value %q, want error and %q", key, bad, err, l.Setting(key), old)
		}
	}
	new := requireStudyCard(t, l, deck, now)
	if new.Card.ID != old.Card.ID || new.Previews[3].Interval >= old.Previews[3].Interval {
		t.Fatalf("retention 0.95 gave %+v, previous %+v", new.Previews, old.Previews)
	}
}

func TestStudyOpensOldJSON(t *testing.T) {
	dir := t.TempDir()
	const old = `{"version":1,"decks":[{"id":1,"name":"Old","imported":"2024-01-01T00:00:00Z"}],"notetypes":[{"ID":2,"Fields":[{"Name":"Front"}],"Templates":[{"QFmt":"{{Front}}","AFmt":"{{FrontSide}}"}]}],"notes":[{"ID":3,"NotetypeID":2,"Fields":["old word"]}],"cards":[{"id":4,"nid":3,"did":1,"ord":0,"state":2,"due":"2024-01-10T12:00:00Z","ivl":3,"ease":2.5,"reps":7}]}`
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	l := openStudyLibrary(t, dir)
	now := studyTime(15, 12, 0)
	if got := l.Counts(l.Decks[0], now); got != (QueueCounts{Review: 1}) {
		t.Fatalf("legacy counts = %+v", got)
	}
	if l.Setting("new_per_day") != "20" {
		t.Fatalf("legacy library default new-card limit = %q", l.Setting("new_per_day"))
	}
	answerStudyCard(t, l, 4, Good, now)
	l = openStudyLibrary(t, dir)
	if c := l.Cards[0]; c.Reps != 8 || c.Stability <= 0 || c.Difficulty <= 0 {
		t.Fatalf("legacy review after FSRS conversion = %+v", c)
	}
	undoStudyCard(t, l, 4, true)
	if c := l.Cards[0]; c.State != ReviewState || c.Interval != 3 || c.Ease != 2.5 || c.Stability != 0 || c.Difficulty != 0 || c.Reps != 7 {
		t.Fatalf("legacy review after undo = %+v", c)
	}
}

func TestStudyProgressByDeckAndUndo(t *testing.T) {
	l := importStudyFixture(t, "")
	if l.Persistent() {
		t.Fatal("Open with an empty directory returned a persistent library")
	}
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	now := studyTime(15, 12, 0)
	english := studyDeck(t, l, "英语::四级")
	japanese := studyDeck(t, l, "日语")
	initial := l.Progress(&english, now)
	word := studyFixtureCard(t, l, "word000", 0).ID
	verb := studyFixtureCard(t, l, "食べる", 0).ID
	answerStudyCard(t, l, word, Again, now.Add(-2*time.Minute))
	answerStudyCard(t, l, word, Good, now.Add(-time.Minute))
	answerStudyCard(t, l, verb, Good, now)

	englishStats := initial
	englishStats.StudiedToday, englishStats.StreakDays = 2, 1
	englishStats.Learned++
	whole := englishStats
	whole.StudiedToday++
	whole.Learned++
	for _, check := range []struct {
		deck *Deck
		want StudyStats
	}{
		{&english, englishStats},
		{&parent, englishStats},
		{&japanese, StudyStats{StudiedToday: 1, StreakDays: 1, Learned: 1}},
		{nil, whole},
	} {
		if got := l.Progress(check.deck, now); got != check.want {
			t.Errorf("Progress(%v) = %+v, want %+v", check.deck, got, check.want)
		}
	}

	undoStudyCard(t, l, verb, true)
	if got := l.Progress(&japanese, now); got != (StudyStats{}) {
		t.Fatalf("Japanese progress after undo = %+v", got)
	}
	if got := l.Progress(nil, now); got != englishStats {
		t.Fatalf("whole library progress after undo = %+v, want %+v", got, englishStats)
	}
	undoStudyCard(t, l, word, true)
	englishStats.StudiedToday--
	if got := l.Progress(nil, now); got != englishStats {
		t.Fatalf("whole library progress after two undos = %+v, want %+v", got, englishStats)
	}
	undoStudyCard(t, l, word, true)
	if got := l.Progress(nil, now); got != initial {
		t.Fatalf("restored progress = %+v, want %+v", got, initial)
	}
	if got := openStudyLibrary(t, "").Progress(nil, now); got != (StudyStats{}) {
		t.Fatalf("empty in-memory library progress = %+v", got)
	}
}

func TestStudyStreakAcrossRolloverAndGap(t *testing.T) {
	l := importStudyFixture(t, "")
	setStudySetting(t, l, "day_rollover_hour", "6")
	id := studyFixtureCard(t, l, "word000", 0).ID
	check := func(now time.Time, studied, streak int) {
		t.Helper()
		p := l.Progress(nil, now)
		if p.StudiedToday != studied || p.StreakDays != streak {
			t.Fatalf("at %v studied %d, streak %d, want %d and %d", now, p.StudiedToday, p.StreakDays, studied, streak)
		}
	}
	answerStudyCard(t, l, id, Again, studyTime(13, 12, 0))
	before := studyTime(14, 5, 59)
	answerStudyCard(t, l, id, Again, before)
	check(before, 2, 1)
	second := studyTime(14, 6, 0)
	check(second, 0, 1)
	answerStudyCard(t, l, id, Again, second)
	check(second, 1, 2)
	third := studyTime(15, 6, 0)
	answerStudyCard(t, l, id, Again, third)
	check(third, 1, 3)
	check(studyTime(16, 12, 0), 0, 3)
	afterGap := studyTime(17, 6, 0)
	check(afterGap, 0, 0)
	answerStudyCard(t, l, id, Again, afterGap)
	check(afterGap, 1, 1)
}

func TestStudyProgressMaturity(t *testing.T) {
	l := importStudyFixture(t, "")
	now := studyTime(15, 12, 0)
	want := l.Progress(nil, now)
	for _, check := range []struct {
		front     string
		state     State
		interval  int
		suspended bool
	}{
		{"word000", ReviewState, 20, false},
		{"word001", ReviewState, 21, false},
		{"word002", ReviewState, 22, true},
		{"word003", Relearning, 22, false},
		{"word004", Learning, 22, false},
	} {
		c := studyFixtureCard(t, l, check.front, 0)
		c.State, c.Interval, c.Suspended = check.state, check.interval, check.suspended
		want.Learned++
	}
	want.Mature += 2
	if got := l.Progress(nil, now); got != want {
		t.Fatalf("progress = %+v, want %+v", got, want)
	}
}

func TestStudyCoverUsesNextCardThenAvailableNoteImage(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	now := studyTime(15, 12, 0)
	english := studyDeck(t, l, "英语::四级")
	japanese := studyDeck(t, l, "日语")
	check := func(deck Deck, want string) {
		t.Helper()
		if got := l.Cover(deck, now); got != want {
			t.Fatalf("Cover(%q) = %q, want %q", deck.Name, got, want)
		}
	}
	setStudySetting(t, l, "reviews_per_day", "0")
	check(english, "apple.png")
	check(parent, "apple.png")
	check(japanese, "")

	featured := studyFixtureCard(t, l, "ephemeral", 0)
	featured.Position = -1
	note, _ := l.Note(featured.NoteID)
	note.Fields[0] += `<img src="missing.png"><img src="practice.png">`
	data, err := l.Media().Get("apple.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Media().Put("practice.png", data); err != nil {
		t.Fatal(err)
	}
	check(english, "practice.png")
	setStudySetting(t, l, "new_per_day", "0")
	check(english, "apple.png")
	if err := os.Remove(filepath.Join(dir, "media", "apple.png")); err != nil {
		t.Fatal(err)
	}
	check(english, "practice.png")
	if err := os.Remove(filepath.Join(dir, "media", "practice.png")); err != nil {
		t.Fatal(err)
	}
	check(english, "")
}

func TestStudyDeleteDeckPersistsDescendantsAndHistory(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	orphan := l.Notes[0]
	orphan.ID, orphan.GUID = 100, "unrelated orphan"
	l.Notes = append(l.Notes, orphan)
	child := studyDeck(t, l, "英语::四级")
	japanese := studyDeck(t, l, "日语")
	shared := studyFixtureCard(t, l, "ephemeral", 1)
	shared.DeckID = japanese.ID
	sharedNoteID := shared.NoteID
	word := studyFixtureCard(t, l, "word000", 0)
	wordNoteID := word.NoteID
	verb := studyFixtureCard(t, l, "食べる", 0).ID
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	now := studyTime(15, 12, 0)
	if got, want := l.Counts(parent, now), l.Counts(child, now); got != want {
		t.Fatalf("parent counts = %+v, child counts = %+v", got, want)
	}
	answerStudyCard(t, l, verb, Good, now)
	answerStudyCard(t, l, word.ID, Good, now)
	if err := l.DeleteDeck(parent.ID); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if len(l.Decks) != 1 || l.Decks[0].ID != japanese.ID || len(l.Cards) != 2 || len(l.Notes) != 3 {
		t.Fatalf("remaining decks = %v, cards = %d, notes = %d", l.Decks, len(l.Cards), len(l.Notes))
	}
	if l.Counts(child, now) != (QueueCounts{}) {
		t.Fatalf("deleted deck still has cards: %+v", l.Counts(child, now))
	}
	if _, ok := l.Note(wordNoteID); ok {
		t.Fatal("deletion retained a note with no remaining cards")
	}
	if _, ok := l.Note(sharedNoteID); !ok {
		t.Fatal("deletion removed a note with a surviving card")
	}
	if note, ok := l.Note(orphan.ID); !ok || note.GUID != orphan.GUID {
		t.Fatal("deletion removed an unrelated note")
	}
	if got := l.Progress(nil, now).StudiedToday; got != 1 {
		t.Fatalf("studied count after deletion = %d, want 1", got)
	}
	undoStudyCard(t, l, verb, true)
	undoStudyCard(t, l, 0, false)
}
