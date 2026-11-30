package library

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	maxLearningSteps = 10
	maxLadderGaps    = 20
	maxStep          = 365 * intervalDay
)

// ParseSteps reads a list of learning steps, as the settings hold them.
func ParseSteps(s string) ([]time.Duration, error) {
	fields := splitSteps(s)
	if len(fields) > maxLearningSteps {
		return nil, fmt.Errorf("at most %d learning steps are allowed", maxLearningSteps)
	}
	var steps []time.Duration
	for _, field := range fields {
		step, ok := parseStep(field)
		if !ok {
			return nil, fmt.Errorf("invalid learning step %q: use s, m, h or d for a duration of 1 second to 365 days in whole seconds", field)
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func parseScheduleGaps(s string, limit int) ([]time.Duration, bool) {
	fields := splitSteps(s)
	if len(fields) == 0 || len(fields) > limit {
		return nil, false
	}
	gaps := make([]time.Duration, len(fields))
	var previous time.Duration
	for i, field := range fields {
		gap, ok := parseStep(field)
		if !ok || gap < time.Minute || gap <= previous {
			return nil, false
		}
		gaps[i] = gap
		previous = gap
	}
	return gaps, true
}

func splitSteps(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，'
	})
}

func parseStep(s string) (time.Duration, bool) {
	unitStart := strings.IndexFunc(s, func(r rune) bool {
		return r != '.' && (r < '0' || r > '9')
	})
	if unitStart <= 0 {
		return 0, false
	}
	var unitSeconds time.Duration
	switch s[unitStart:] {
	case "s", "秒":
		unitSeconds = 1
	case "m", "分", "分钟":
		unitSeconds = 60
	case "h", "时", "小时":
		unitSeconds = 60 * 60
	case "d", "天", "日":
		unitSeconds = 24 * 60 * 60
	default:
		return 0, false
	}
	quantity := s[:unitStart]
	if dot := strings.IndexByte(quantity, '.'); dot >= 0 {
		quantity = strings.TrimRight(quantity, "0")
		if len(quantity)-dot-1 > 9 {
			// ParseDuration would silently truncate digits beyond nanosecond precision.
			return 0, false
		}
	}
	// Parse the quantity using fixed-point nanoseconds before scaling by its unit.
	number, err := time.ParseDuration(quantity + "s")
	if err != nil || number > maxStep/unitSeconds {
		return 0, false
	}
	step := number * unitSeconds
	return step, step >= time.Second && step%time.Second == 0
}

// FormatSteps writes whole-second steps in the canonical form, "1m 10m 1d".
func FormatSteps(steps []time.Duration) string {
	fields := make([]string, len(steps))
	for i, step := range steps {
		switch {
		case step%intervalDay == 0:
			fields[i] = strconv.FormatInt(int64(step/intervalDay), 10) + "d"
		case step%time.Hour == 0:
			fields[i] = strconv.FormatInt(int64(step/time.Hour), 10) + "h"
		case step%time.Minute == 0:
			fields[i] = strconv.FormatInt(int64(step/time.Minute), 10) + "m"
		default:
			fields[i] = strconv.FormatInt(int64(step/time.Second), 10) + "s"
		}
	}
	return strings.Join(fields, " ")
}

type schedulerConfig struct {
	algorithm          string
	ladder             []time.Duration
	fixedGaps          [4]time.Duration
	learnSteps         []time.Duration
	relearnSteps       []time.Duration
	maxInterval        int
	graduatingInterval int
	easyInterval       int
	startingEase       float64
	easyBonus          float64
	hardInterval       float64
	intervalModifier   float64
	newInterval        float64
}

var scheduleFloatRanges = map[string]struct{ min, max float64 }{
	"starting_ease":     {1.31, 5},
	"easy_bonus":        {1, 5},
	"hard_interval":     {0.5, 1.3},
	"interval_modifier": {0.5, 2},
	"new_interval":      {0, 1},
}

func validAlgorithm(value string) bool {
	switch value {
	case "fsrs", "sm2", "ebbinghaus", "leitner", "fixed":
		return true
	}
	return false
}

func parseScheduleDays(value string) (int, bool) {
	days, err := strconv.Atoi(value)
	return days, err == nil && days >= 1 && days <= maxReviewInterval
}

func parseScheduleFloat(key, value string) (float64, bool) {
	rangeLimit := scheduleFloatRanges[key]
	number, err := strconv.ParseFloat(value, 64)
	return number, err == nil && number >= rangeLimit.min && number <= rangeLimit.max
}

func (l *Library) schedulerConfig() schedulerConfig {
	return schedulerConfigFrom(l.settings)
}

func schedulerConfigFrom(settings map[string]string) schedulerConfig {
	return schedulerConfigFor(settings, "")
}

func schedulerConfigFor(settings map[string]string, algorithm string) schedulerConfig {
	if !validAlgorithm(algorithm) {
		algorithm = settings["algorithm"]
	}
	if !validAlgorithm(algorithm) {
		algorithm = defaultSettings["algorithm"]
	}
	days := func(key string) int {
		if value, valid := parseScheduleDays(settings[key]); valid {
			return value
		}
		value, _ := parseScheduleDays(defaultSettings[key])
		return value
	}
	base := schedulerConfig{algorithm: algorithm, maxInterval: days("max_interval")}

	gaps := func(key string, limit int) []time.Duration {
		if value, valid := parseScheduleGaps(settings[key], limit); valid {
			return value
		}
		value, _ := parseScheduleGaps(defaultSettings[key], limit)
		return value
	}
	switch algorithm {
	case "ebbinghaus":
		base.ladder = gaps("ebbinghaus_steps", maxLadderGaps)
	case "leitner":
		base.ladder = gaps("leitner_boxes", maxLadderGaps)
	case "fixed":
		for i, key := range [...]string{"fixed_again", "fixed_hard", "fixed_good", "fixed_easy"} {
			base.fixedGaps[i] = gaps(key, 1)[0]
		}
	}
	if base.ladder != nil || algorithm == "fixed" {
		base.startingEase, _ = parseScheduleFloat("starting_ease", defaultSettings["starting_ease"])
		return base
	}

	steps := func(key string) []time.Duration {
		if value, exists := settings[key]; exists {
			if parsed, err := ParseSteps(value); err == nil {
				return parsed
			}
		}
		parsed, _ := ParseSteps(defaultSettings[key])
		return parsed
	}
	number := func(key string) float64 {
		if value, valid := parseScheduleFloat(key, settings[key]); valid {
			return value
		}
		value, _ := parseScheduleFloat(key, defaultSettings[key])
		return value
	}
	base.learnSteps = steps("learn_steps")
	base.relearnSteps = steps("relearn_steps")
	base.graduatingInterval = days("graduating_interval")
	base.easyInterval = days("easy_interval")
	base.startingEase = number("starting_ease")
	base.easyBonus = number("easy_bonus")
	base.hardInterval = number("hard_interval")
	base.intervalModifier = number("interval_modifier")
	base.newInterval = number("new_interval")
	return base
}
