package timeinput

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	cases := []struct {
		date, clock string
		want        time.Time
		bad         bool
	}{
		{"2026-12-07", "21:00", time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC), false},
		{" 2026-12-07 ", " 9:05 ", time.Date(2026, 12, 7, 9, 5, 0, 0, time.UTC), false},
		// BST: 21:00 local is 20:00 UTC.
		{"2026-07-01", "21:00", time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC), false},
		{"2026-12-07", "24:00", time.Time{}, true},
		{"2026-12-07", "9pm", time.Time{}, true},
		{"07/12/2026", "21:00", time.Time{}, true},
		{"2026-02-30", "21:00", time.Time{}, true},
		// 2026-03-29 01:30 does not exist in the UK.
		{"2026-03-29", "01:30", time.Time{}, true},
	}
	for _, c := range cases {
		got, err := Parse(c.date, c.clock, london)
		if c.bad {
			if err == nil {
				t.Errorf("Parse(%q, %q) = %v, want error", c.date, c.clock, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q, %q): %v", c.date, c.clock, err)
		} else if !got.Equal(c.want) {
			t.Errorf("Parse(%q, %q) = %v, want %v", c.date, c.clock, got, c.want)
		}
	}
}
