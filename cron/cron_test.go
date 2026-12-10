package cron

import (
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse("2006-01-02 15:04", s); return v }
	for _, c := range []struct {
		expr, when string
		want       bool
	}{
		{"* * * * *", "2026-12-08 15:04", true},
		{"*/15 * * * *", "2026-12-08 15:30", true},
		{"*/15 * * * *", "2026-12-08 15:31", false},
		{"0 9 * * MON-FRI", "2026-12-08 09:00", true},  // a Tuesday
		{"0 9 * * MON-FRI", "2026-12-12 09:00", false}, // a Saturday
		{"0 9 * * 7", "2026-12-13 09:00", true},        // 7 = Sunday
		{"30 2 1 * *", "2026-12-01 02:30", true},
		{"30 2 1 * *", "2026-12-02 02:30", false},
		{"0 0 13 * FRI", "2026-12-13 00:00", true}, // day-of-month OR weekday: the 13th (a Sunday)
		{"0 0 13 * FRI", "2026-12-11 00:00", true}, // a Friday
		{"0 0 13 * FRI", "2026-12-10 00:00", false},
		{"5,10-12 */6 * JAN,DEC ?", "2026-12-08 12:11", true},
		{"5,10-12 */6 * JAN,DEC ?", "2026-12-08 13:11", false},
	} {
		s, err := Parse(c.expr)
		if err != nil {
			t.Fatal(c.expr, err)
		}
		if got := s.Match(at(c.when)); got != c.want {
			t.Errorf("%q at %s: got %v", c.expr, c.when, got)
		}
	}
	for _, bad := range []string{"* * * *", "61 * * * *", "*/0 * * * *", "a * * * *", "5-1 * * * *"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
