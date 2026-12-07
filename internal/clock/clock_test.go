package clock

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)

func TestAdvanceForwardsAndBackwards(t *testing.T) {
	real := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c := New(t0)
	c.Run(60, false, real)
	if got, want := c.Advance(real.Add(500*time.Millisecond)), t0.Add(30*time.Second); !got.Equal(want) {
		t.Errorf("forwards: got %v, want %v", got, want)
	}
	c.Run(3600, true, real)
	if got, want := c.Advance(real.Add(time.Second)), t0.Add(30*time.Second-time.Hour); !got.Equal(want) {
		t.Errorf("backwards: got %v, want %v", got, want)
	}
}

func TestAdvanceCountsFromLastAdvance(t *testing.T) {
	real := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c := New(t0)
	c.Run(10, false, real)
	c.Advance(real.Add(200 * time.Millisecond))
	got := c.Advance(real.Add(400 * time.Millisecond))
	if want := t0.Add(4 * time.Second); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStoppedClockStaysPut(t *testing.T) {
	real := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c := New(t0)
	c.Run(100, false, real)
	c.Stop()
	if c.Running() {
		t.Error("still running after Stop")
	}
	if got := c.Advance(real.Add(time.Second)); !got.Equal(t0) {
		t.Errorf("moved while stopped: %v", got)
	}
	// Starting again counts from the restart, not from the pause.
	c.Run(100, false, real.Add(time.Hour))
	if got, want := c.Advance(real.Add(time.Hour+time.Second)), t0.Add(100*time.Second); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLongStallIsLimited(t *testing.T) {
	real := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c := New(t0)
	c.Run(60, false, real)
	if got, want := c.Advance(real.Add(24*time.Hour)), t0.Add(60*time.Second); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestClockGoingBackwardsInRealTimeDoesNothing(t *testing.T) {
	real := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	c := New(t0)
	c.Run(60, false, real)
	if got := c.Advance(real.Add(-time.Second)); !got.Equal(t0) {
		t.Errorf("got %v", got)
	}
}

func TestRunRejectsBadSpeed(t *testing.T) {
	real := time.Now()
	for _, v := range []float64{0, -5, MaxSpeed * 2} {
		c := New(t0)
		c.Run(1, false, real)
		c.Run(v, false, real)
		if c.Running() {
			t.Errorf("speed %v: still running", v)
		}
	}
}

func TestNudge(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	cases := []struct {
		name string
		from time.Time
		step Step
		n    int
		want time.Time
	}{
		{"minute", t0, Minute, 1, t0.Add(time.Minute)},
		{"back minute", t0, Minute, -1, t0.Add(-time.Minute)},
		{"hour", t0, Hour, 1, t0.Add(time.Hour)},
		{"back hour", t0, Hour, -1, t0.Add(-time.Hour)},
		{"day", t0, Day, 1, time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)},
		{"back day", t0, Day, -1, time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC)},
		// Clocks go forward at 01:00 UTC on 2026-03-29: a day keeps 21:00 local.
		{"day over spring change", time.Date(2026, 3, 28, 21, 0, 0, 0, london), Day, 1, time.Date(2026, 3, 29, 21, 0, 0, 0, london)},
		{"day over autumn change", time.Date(2026, 10, 24, 21, 0, 0, 0, london), Day, 2, time.Date(2026, 10, 26, 21, 0, 0, 0, london)},
		// An hour is always an hour.
		{"hour over spring change", time.Date(2026, 3, 29, 0, 30, 0, 0, london), Hour, 1, time.Date(2026, 3, 29, 0, 30, 0, 0, london).Add(time.Hour)},
	}
	for _, c := range cases {
		k := New(c.from)
		k.Nudge(c.step, c.n, london)
		if !k.Time().Equal(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, k.Time(), c.want)
		}
	}
	spring := New(time.Date(2026, 3, 28, 21, 0, 0, 0, london))
	spring.Nudge(Day, 1, london)
	if d := spring.Time().Sub(time.Date(2026, 3, 28, 21, 0, 0, 0, london)); d != 23*time.Hour {
		t.Errorf("day over spring change lasted %v, want 23h", d)
	}
}

func TestNudgeKeepsRunning(t *testing.T) {
	c := New(t0)
	c.Run(60, true, time.Now())
	c.Nudge(Hour, 1, time.UTC)
	if !c.Running() || c.Rate() != -60 {
		t.Errorf("running=%v rate=%v", c.Running(), c.Rate())
	}
}

func TestParseSpeed(t *testing.T) {
	good := map[string]float64{"60": 60, " 0.5 ": 0.5, "3600x": 3600, "10 ×": 10, "1e3": 1000}
	for in, want := range good {
		if got, err := ParseSpeed(in); err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "fast", "0", "-5", "NaN", "Inf", "2000000", "x"} {
		if _, err := ParseSpeed(in); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}

func TestFormatSpeed(t *testing.T) {
	for in, want := range map[float64]string{1: "1×", 0.5: "0.5×", 3600: "3600×"} {
		if got := FormatSpeed(in); got != want {
			t.Errorf("%v: got %q, want %q", in, got, want)
		}
	}
}
