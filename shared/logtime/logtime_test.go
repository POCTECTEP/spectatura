package logtime

import (
	"regexp"
	"testing"
	"time"
)

func TestNowReturnsLogTimestamp(t *testing.T) {
	s := Now()

	// Должно парситься тем же парсером, которым таймстампы читает audit-log.
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("Now() = %q: не валидный RFC3339: %v", s, err)
	}

	// Значение должно быть близко к текущему моменту.
	if d := time.Since(ts); d < -time.Second || d > time.Minute {
		t.Errorf("Now() = %q: слишком далеко от текущего момента (%v)", s, d)
	}

	// Фиксированная микросекундная точность и смещение таймзоны в конце.
	if !regexp.MustCompile(`\.\d{6}(Z|[+-]\d{2}:\d{2})$`).MatchString(s) {
		t.Errorf("Now() = %q: нет микросекундной точности в таймстампе", s)
	}
}
