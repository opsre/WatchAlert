package process

import (
	"testing"
	"time"
	"watchAlert/internal/models"
)

func TestInEffectiveTime(t *testing.T) {
	const hour = 3600
	overnight := models.EffectiveTime{Week: []string{"Monday"}, StartTime: 22 * hour, EndTime: 6 * hour}
	daytime := models.EffectiveTime{Week: []string{"Monday"}, StartTime: 9 * hour, EndTime: 18 * hour}
	untilMidnight := models.EffectiveTime{Week: []string{"Monday"}, StartTime: 18 * hour, EndTime: 0}

	// 2026-12-21 是星期一
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local)
	}

	for _, tc := range []struct {
		name string
		et   models.EffectiveTime
		now  time.Time
		want bool
	}{
		{"no week", models.EffectiveTime{StartTime: 9 * hour, EndTime: 18 * hour}, at(21, 3, 0), true},
		{"whole day", models.EffectiveTime{Week: []string{"Monday"}}, at(21, 3, 0), true},
		{"whole day, other day", models.EffectiveTime{Week: []string{"Monday"}}, at(22, 3, 0), false},
		{"daytime, inside", daytime, at(21, 12, 0), true},
		{"daytime, before", daytime, at(21, 8, 59), false},
		{"daytime, after", daytime, at(21, 18, 1), false},
		{"daytime, other day", daytime, at(22, 12, 0), false},
		{"overnight, before start", overnight, at(21, 21, 59), false},
		{"overnight, evening", overnight, at(21, 23, 0), true},
		{"overnight, next morning", overnight, at(22, 5, 59), true},
		{"overnight, next morning after end", overnight, at(22, 6, 1), false},
		{"overnight, next evening", overnight, at(22, 23, 0), false},
		{"overnight, morning of the first day", overnight, at(21, 5, 0), false},
		{"until midnight, evening", untilMidnight, at(21, 23, 59), true},
		{"until midnight, morning", untilMidnight, at(21, 10, 0), false},
	} {
		if got := inEffectiveTime(tc.et, tc.now); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
