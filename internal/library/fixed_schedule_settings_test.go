package library

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFixedScheduleSettingsValidationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	l := openStudyLibrary(t, dir)
	var ladderFields []string
	for i := 1; i <= 20; i++ {
		ladderFields = append(ladderFields, fmt.Sprintf("%dm", i))
	}
	twentyGaps := strings.Join(ladderFields, " ")
	badLadders := []string{"", "，　", "2m 1m", "1m 60s", "59s 1h", "1m 366d", "1m foo", twentyGaps + " 365d"}
	badDurations := []string{"", "，　", "1m 2m", "59s", "0m", "-1d", "366d", "1.0001h", "1m30s", "foo"}
	tests := []struct {
		key, initial, input, canonical string
		invalid                        []string
	}{
		{"ebbinghaus_steps", "5m 30m 12h 1d 2d 4d 7d 15d 30d", twentyGaps, twentyGaps, badLadders},
		{"leitner_boxes", "1d 2d 4d 8d 16d", "60秒，24小时 365天", "1m 1d 365d", badLadders},
		{"fixed_again", "10m", " 60秒 ", "1m", badDurations},
		{"fixed_hard", "1d", "1.5分钟", "90s", badDurations},
		{"fixed_good", "3d", "48小时", "2d", badDurations},
		{"fixed_easy", "7d", "365日", "365d", badDurations},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := l.Setting(tt.key); got != tt.initial {
				t.Errorf("default for %s = %q, want %q", tt.key, got, tt.initial)
			}
			setStudySetting(t, l, tt.key, tt.input)
			if got := l.Setting(tt.key); got != tt.canonical {
				t.Errorf("stored %s = %q, want %q", tt.key, got, tt.canonical)
			}
			for _, bad := range tt.invalid {
				if err := l.SetSetting(tt.key, bad); err == nil || l.Setting(tt.key) != tt.canonical {
					t.Errorf("SetSetting(%q, %q) = %v, value = %q, want an error and %q",
						tt.key, bad, err, l.Setting(tt.key), tt.canonical)
				}
			}
		})
	}
	for _, algorithm := range []string{"ebbinghaus", "leitner", "fixed"} {
		setStudySetting(t, l, "algorithm", algorithm)
		if got := l.schedulerConfig().algorithm; got != algorithm {
			t.Errorf("scheduler algorithm = %q, want %q", got, algorithm)
		}
	}

	l = openStudyLibrary(t, dir)
	for _, tt := range tests {
		if got := l.Setting(tt.key); got != tt.canonical {
			t.Errorf("reopened %s = %q, want %q", tt.key, got, tt.canonical)
		}
	}
	wantGaps := [4]time.Duration{time.Minute, 90 * time.Second, 2 * intervalDay, 365 * intervalDay}
	if cfg := l.schedulerConfig(); cfg.algorithm != "fixed" || cfg.fixedGaps != wantGaps {
		t.Errorf("reopened scheduler uses %q with gaps %v, want fixed with %v", cfg.algorithm, cfg.fixedGaps, wantGaps)
	}
	if got := schedulerConfigFor(l.settings, "ebbinghaus").ladder; len(got) != 20 || FormatSteps(got) != twentyGaps {
		t.Errorf("Ebbinghaus scheduler gaps = %v, want %q", got, twentyGaps)
	}
	wantLadder := []time.Duration{time.Minute, intervalDay, 365 * intervalDay}
	if got := schedulerConfigFor(l.settings, "leitner").ladder; !slices.Equal(got, wantLadder) {
		t.Errorf("Leitner scheduler gaps = %v, want %v", got, wantLadder)
	}
}
