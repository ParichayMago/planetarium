// Package timeinput parses a date and time typed by the user.
package timeinput

import (
	"fmt"
	"strings"
	"time"
)

// Parse reads a date as YYYY-MM-DD and a time as HH:MM (24-hour) and returns
// that wall-clock moment in loc. A time that doesn't exist because the clocks
// go forward is rejected; one that occurs twice when they go back resolves to
// the first occurrence.
func Parse(date, clock string, loc *time.Location) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("date %q: use YYYY-MM-DD, e.g. 2026-12-07", strings.TrimSpace(date))
	}
	c, err := time.Parse("15:04", strings.TrimSpace(clock))
	if err != nil {
		return time.Time{}, fmt.Errorf("time %q: use HH:MM in 24-hour form, e.g. 21:00", strings.TrimSpace(clock))
	}
	t := time.Date(d.Year(), d.Month(), d.Day(), c.Hour(), c.Minute(), 0, 0, loc)
	if t.Hour() != c.Hour() || t.Minute() != c.Minute() {
		return time.Time{}, fmt.Errorf("%s %s does not exist in %s (clocks go forward)", d.Format("2006-01-02"), c.Format("15:04"), loc)
	}
	return t, nil
}

// ParseClock reads a time of day as HH:MM (24-hour) and returns its hour and
// minute.
func ParseClock(clock string) (hour, minute int, err error) {
	c, err := time.Parse("15:04", strings.TrimSpace(clock))
	if err != nil {
		return 0, 0, fmt.Errorf("time %q: use HH:MM in 24-hour form, e.g. 21:00", strings.TrimSpace(clock))
	}
	return c.Hour(), c.Minute(), nil
}
