package library

import (
	"testing"
	"time"
)

func answerActivityCard(t *testing.T, l *Library, id int64, at time.Time, taken time.Duration) {
	t.Helper()
	if err := l.Answer(id, Again, at, taken); err != nil {
		t.Fatal(err)
	}
}

func requireActivity(t *testing.T, got, want Activity) {
	t.Helper()
	if !got.Start.Equal(want.Start) || got.Answered != want.Answered || got.Taken != want.Taken {
		t.Errorf("activity = %+v, want %+v", got, want)
	}
}

func TestActivityDays(t *testing.T) {
	l := importStudyFixture(t, "")
	setStudySetting(t, l, "day_rollover_hour", "6")
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	english := studyDeck(t, l, "英语::四级")
	japanese := studyDeck(t, l, "日语")
	word := studyFixtureCard(t, l, "word000", 0).ID
	verb := studyFixtureCard(t, l, "食べる", 0).ID
	now := studyTime(16, 9, 30)

	answerActivityCard(t, l, word, studyTime(13, 5, 59), time.Second)
	answerActivityCard(t, l, word, studyTime(13, 12, 0), 2500*time.Millisecond)
	answerActivityCard(t, l, word, studyTime(14, 5, 59), 75*time.Second)
	answerActivityCard(t, l, word, studyTime(15, 12, 0), time.Second)
	l.reviews[len(l.reviews)-1].TakenMS = -1000 // Answer clamps negatives before logging.
	answerActivityCard(t, l, word, studyTime(16, 5, 59), 4*time.Second)
	answerActivityCard(t, l, word, studyTime(16, 6, 0), time.Second)
	answerActivityCard(t, l, word, now.Add(time.Minute), time.Second)
	answerActivityCard(t, l, verb, now, 9*time.Second)

	want := []Activity{
		{Start: studyTime(13, 6, 0), Answered: 2, Taken: 62500 * time.Millisecond},
		{Start: studyTime(14, 6, 0)},
		{Start: studyTime(15, 6, 0), Answered: 2, Taken: 4 * time.Second},
		{Start: studyTime(16, 6, 0), Answered: 2, Taken: 10 * time.Second},
	}
	got := l.Days(nil, now, len(want))
	if len(got) != len(want) {
		t.Fatalf("Days returned %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		requireActivity(t, got[i], want[i])
	}
	for _, n := range []int{0, -1} {
		if got := l.Days(nil, now, n); got != nil {
			t.Errorf("Days(..., %d) = %+v, want nil", n, got)
		}
	}
	if got, want := l.Days(nil, now, 1)[0].Answered, l.Progress(nil, now).StudiedToday; got != want {
		t.Errorf("today's activity counts %d answers, Progress counts %d", got, want)
	}
	for _, check := range []struct {
		deck  Deck
		taken time.Duration
	}{
		{parent, time.Second},
		{english, time.Second},
		{japanese, 9 * time.Second},
	} {
		t.Run(check.deck.Name, func(t *testing.T) {
			requireActivity(t, l.Days(&check.deck, now, 1)[0], Activity{
				Start: studyTime(16, 6, 0), Answered: 1, Taken: check.taken,
			})
		})
	}
}

func TestActivityHours(t *testing.T) {
	l := importStudyFixture(t, "")
	setStudySetting(t, l, "day_rollover_hour", "6")
	parent := Deck{ID: 100, Name: "英语"}
	l.Decks = append(l.Decks, parent)
	word := studyFixtureCard(t, l, "word000", 0).ID
	verb := studyFixtureCard(t, l, "食べる", 0).ID
	now := studyTime(16, 1, 10)
	start := studyTime(15, 6, 0)

	answerActivityCard(t, l, word, start.Add(-time.Minute), time.Second)
	answerActivityCard(t, l, word, start, 70*time.Second)
	answerActivityCard(t, l, word, start.Add(59*time.Minute), 4*time.Second)
	answerActivityCard(t, l, word, studyTime(16, 0, 0), 5*time.Second)
	answerActivityCard(t, l, verb, now, 6*time.Second)
	answerActivityCard(t, l, verb, now.Add(time.Minute), time.Second)
	answerActivityCard(t, l, word, studyTime(16, 2, 0), time.Second)

	hours := l.Hours(nil, now)
	if len(hours) != 24 {
		t.Fatalf("Hours returned %d entries, want 24", len(hours))
	}
	want := map[int]Activity{
		0:  {Answered: 2, Taken: 64 * time.Second},
		18: {Answered: 1, Taken: 5 * time.Second},
		19: {Answered: 1, Taken: 6 * time.Second},
	}
	for i, got := range hours {
		bucket := want[i]
		bucket.Start = start.Add(time.Duration(i) * time.Hour)
		requireActivity(t, got, bucket)
	}
	filtered := l.Hours(&parent, now)
	requireActivity(t, filtered[0], hours[0])
	requireActivity(t, filtered[19], Activity{Start: studyTime(16, 1, 0)})
}

func TestActivityAcrossClockChanges(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	local := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = local })

	l := importStudyFixture(t, "")
	setStudySetting(t, l, "day_rollover_hour", "4")
	for _, check := range []struct {
		month   time.Month
		day     int
		elapsed time.Duration
	}{
		{time.March, 10, 23 * time.Hour},
		{time.November, 3, 25 * time.Hour},
	} {
		now := time.Date(2024, check.month, check.day, 12, 0, 0, 0, loc)
		got := l.Days(nil, now, 2)
		if len(got) != 2 {
			t.Fatalf("Days returned %d entries, want 2", len(got))
		}
		start := time.Date(2024, check.month, check.day, 4, 0, 0, 0, loc)
		requireActivity(t, got[0], Activity{Start: start.Add(-check.elapsed)})
		requireActivity(t, got[1], Activity{Start: start})
	}

	// The last bucket also covers the extra elapsed hour before rollover.
	now := time.Date(2024, time.November, 3, 3, 30, 0, 0, loc)
	word := studyFixtureCard(t, l, "word000", 0).ID
	answerActivityCard(t, l, word, now, 3*time.Second)
	hours := l.Hours(nil, now)
	if len(hours) != 24 {
		t.Fatalf("Hours returned %d entries, want 24", len(hours))
	}
	requireActivity(t, hours[23], Activity{
		Start:    time.Date(2024, time.November, 3, 2, 0, 0, 0, loc),
		Answered: 1,
		Taken:    3 * time.Second,
	})
}

func TestActivityRatings(t *testing.T) {
	l := importStudyFixture(t, "")
	id := studyFixtureCard(t, l, "word000", 0).ID
	now := studyTime(16, 6, 30)
	answerStudyCard(t, l, id, Easy, studyTime(16, 3, 59))
	for _, rating := range []Rating{Again, Hard, Good, Good, Easy} {
		answerStudyCard(t, l, id, rating, now)
	}
	for _, invalid := range []Rating{0, 5} {
		answerStudyCard(t, l, id, Again, now)
		l.reviews[len(l.reviews)-1].Rating = invalid
	}

	days := l.Days(nil, now, 2)
	if got, want := days[0].Ratings, ([4]int{0, 0, 0, 1}); got != want {
		t.Errorf("yesterday's ratings = %v, want %v", got, want)
	}
	if got, want := days[1].Ratings, ([4]int{1, 1, 2, 1}); got != want {
		t.Errorf("today's ratings = %v, want %v", got, want)
	}
	hour := l.Hours(nil, now)[2]
	if hour.Ratings != days[1].Ratings || hour.Answered != 7 {
		t.Errorf("06:00 hour = %+v, want ratings %v and 7 answers", hour, days[1].Ratings)
	}
}
