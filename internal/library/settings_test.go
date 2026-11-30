package library

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseAndFormatSteps(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		canonical string
		want      []time.Duration
	}{
		{"empty", " \t　", "", nil},
		{"English", "30s 1m 10m 1h 1d", "30s 1m 10m 1h 1d",
			[]time.Duration{30 * time.Second, time.Minute, 10 * time.Minute, time.Hour, intervalDay}},
		{"Chinese", "30秒，1分　10分钟,1时\t2小时 1天 2日", "30s 1m 10m 1h 2h 1d 2d",
			[]time.Duration{30 * time.Second, time.Minute, 10 * time.Minute, time.Hour, 2 * time.Hour, intervalDay, 2 * intervalDay}},
		{"canonical units", "60s 60m 24h 90s", "1m 1h 1d 90s",
			[]time.Duration{time.Minute, time.Hour, intervalDay, 90 * time.Second}},
		{"decimal quantities", "0.5000000000000000000m 1.5小时 0.03125d", "30s 90m 45m",
			[]time.Duration{30 * time.Second, 90 * time.Minute, 45 * time.Minute}},
		{"bounds", "1s 365d", "1s 365d", []time.Duration{time.Second, 365 * intervalDay}},
		{"ten steps", strings.Repeat("1s ", 9) + "1s", strings.Repeat("1s ", 9) + "1s",
			[]time.Duration{time.Second, time.Second, time.Second, time.Second, time.Second, time.Second, time.Second, time.Second, time.Second, time.Second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps, err := ParseSteps(tt.input)
			if err != nil || !slices.Equal(steps, tt.want) {
				t.Fatalf("ParseSteps(%q) = %v, %v, want %v", tt.input, steps, err, tt.want)
			}
			if got := FormatSteps(steps); got != tt.canonical {
				t.Errorf("FormatSteps(%v) = %q, want %q", steps, got, tt.canonical)
			}
			roundTrip, err := ParseSteps(tt.canonical)
			if err != nil || !slices.Equal(roundTrip, steps) {
				t.Errorf("ParseSteps(%q) = %v, %v, want %v", tt.canonical, roundTrip, err, steps)
			}
		})
	}
	for _, bad := range []string{
		"0s", "0.5s", "1.5s", "1.0000000001s", "-1s", "366d", "8761h",
		"999999999999999999999999999d", "foo", "10", "1ms", "2w", "1m30s",
		"1分 2.3.4秒", strings.Repeat("1m ", 11),
	} {
		if steps, err := ParseSteps(bad); err == nil {
			t.Errorf("ParseSteps(%q) accepted %v", bad, steps)
		}
	}
}

func TestSchedulerSettingsValidationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	l := openStudyLibrary(t, dir)
	tests := []struct {
		key, initial, input, stored string
		invalid                     []string
	}{
		{"algorithm", "fsrs", "sm2", "sm2", []string{"SM2", "other", ""}},
		{"learn_steps", "1m 10m", "30秒，　1分钟", "30s 1m", []string{"0m", "soon"}},
		{"relearn_steps", "10m", "　", "", []string{"2w", strings.Repeat("1m ", 11)}},
		{"max_interval", "36500", "1", "1", []string{"0", "36501", "1.5"}},
		{"graduating_interval", "1", "36500", "36500", []string{"0", "36501", "1e1"}},
		{"easy_interval", "4", "1", "1", []string{"0", "36501", "junk"}},
		{"starting_ease", "2.5", "1.31", "1.31", []string{"1.30", "5.01", "NaN"}},
		{"easy_bonus", "1.3", "5", "5", []string{"0.99", "5.01", "+Inf"}},
		{"hard_interval", "1.2", "0.5", "0.5", []string{"0.49", "1.31", "NaN"}},
		{"interval_modifier", "1", "2", "2", []string{"0.49", "2.01", "Inf"}},
		{"new_interval", "0", "1", "1", []string{"-0.01", "1.01", "-Inf"}},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := l.Setting(tt.key); got != tt.initial {
				t.Errorf("initial Setting(%q) = %q, want %q", tt.key, got, tt.initial)
			}
			setStudySetting(t, l, tt.key, tt.input)
			for _, bad := range tt.invalid {
				err := l.SetSetting(tt.key, bad)
				if got := l.Setting(tt.key); err == nil || got != tt.stored {
					t.Errorf("SetSetting(%q, %q) = %v, setting = %q, want an error and %q",
						tt.key, bad, err, got, tt.stored)
				}
			}
		})
	}

	l = openStudyLibrary(t, dir)
	for _, tt := range tests {
		if got := l.Setting(tt.key); got != tt.stored {
			t.Errorf("reopened Setting(%q) = %q, want %q", tt.key, got, tt.stored)
		}
	}
	cfg := l.schedulerConfig()
	if len(cfg.relearnSteps) != 0 || !slices.Equal(cfg.learnSteps, []time.Duration{30 * time.Second, time.Minute}) {
		t.Errorf("reopened scheduler steps = %v and %v, want 30s 1m and no relearning steps", cfg.learnSteps, cfg.relearnSteps)
	}
}
