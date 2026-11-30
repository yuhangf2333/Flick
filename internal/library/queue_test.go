package library

import (
	"testing"
	"time"
)

func TestStudyDayCutoffAtClockChanges(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	local := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = local })

	for _, tc := range []struct {
		month    time.Month
		day      int
		rollover int
		utcHour  int
	}{
		{time.March, 10, 2, 7},   // 02:00 is skipped
		{time.November, 3, 1, 5}, // 01:00 occurs twice
	} {
		date := time.Date(2024, tc.month, tc.day, 0, 0, 0, 0, time.UTC)
		want := date.Add(time.Duration(tc.utcHour) * time.Hour)
		if got := dayStart(date, tc.rollover); !got.Equal(want) {
			t.Errorf("cutoff on %s = %s, want %s", date.Format(time.DateOnly), got, want)
		}
		if got := studyDate(want.Add(-time.Second), tc.rollover); got != date.AddDate(0, 0, -1) {
			t.Errorf("study date at %s = %s, want previous day", want.Add(-time.Second), got)
		}
		if got := studyDate(want.Add(time.Hour), tc.rollover); got != date {
			t.Errorf("study date at %s = %s, want %s", want.Add(time.Hour), got, date)
		}
	}
}
