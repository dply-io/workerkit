// Package cron parses the five-field cron expressions Workers Cron Triggers use (UTC).
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec is a parsed expression.
type Spec struct {
	min, hour, dom, month, dow uint64 // bit sets
	domAny, dowAny             bool   // the field was * (or ?): decides the day-of-month/week rule
}

var names = map[string]int{"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6}

// Parse reads "min hour day-of-month month day-of-week": *, ?, lists, ranges, steps
// (*/5, 1-30/10), and month and weekday names. Weekday 7 is Sunday.
func Parse(expr string) (*Spec, error) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return nil, fmt.Errorf("cron %q: want 5 fields", expr)
	}
	var s Spec
	var err error
	for i, p := range []struct {
		dst     *uint64
		lo, hi  int
		isNamed bool
	}{{&s.min, 0, 59, false}, {&s.hour, 0, 23, false}, {&s.dom, 1, 31, false}, {&s.month, 1, 12, true}, {&s.dow, 0, 7, true}} {
		if *p.dst, err = field(f[i], p.lo, p.hi, p.isNamed); err != nil {
			return nil, fmt.Errorf("cron %q: %w", expr, err)
		}
	}
	if s.dow&(1<<7) != 0 {
		s.dow |= 1
	}
	s.domAny = f[2] == "*" || f[2] == "?"
	s.dowAny = f[4] == "*" || f[4] == "?"
	return &s, nil
}

func field(f string, lo, hi int, named bool) (uint64, error) {
	var set uint64
	for _, part := range strings.Split(f, ",") {
		rng, stepS, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			var err error
			if step, err = strconv.Atoi(stepS); err != nil || step < 1 {
				return 0, fmt.Errorf("bad step %q", stepS)
			}
		}
		a, b := lo, hi
		if rng != "*" && rng != "?" {
			x, y, isRange := strings.Cut(rng, "-")
			var err error
			if a, err = num(x, named); err != nil {
				return 0, err
			}
			b = a
			if isRange {
				if b, err = num(y, named); err != nil {
					return 0, err
				}
			} else if hasStep {
				b = hi
			}
		}
		if a < lo || b > hi || a > b {
			return 0, fmt.Errorf("%q out of range %d-%d", part, lo, hi)
		}
		for v := a; v <= b; v += step {
			set |= 1 << v
		}
	}
	return set, nil
}

func num(s string, named bool) (int, error) {
	if named {
		if v, ok := names[strings.ToUpper(s)]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("bad value %q", s)
	}
	return v, nil
}

// Match reports whether t (taken in UTC, to the minute) is a firing time. When both day
// fields are restricted either may match, as in Vixie cron.
func (s *Spec) Match(t time.Time) bool {
	t = t.UTC()
	if s.min&(1<<t.Minute()) == 0 || s.hour&(1<<t.Hour()) == 0 || s.month&(1<<int(t.Month())) == 0 {
		return false
	}
	dom, dow := s.dom&(1<<t.Day()) != 0, s.dow&(1<<int(t.Weekday())) != 0
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return dow
	case s.dowAny:
		return dom
	}
	return dom || dow
}
