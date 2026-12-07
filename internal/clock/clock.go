// Package clock keeps the moment the sky is shown at and moves it on: run
// forwards or backwards at a chosen speed, stop, or step by a fixed amount.
package clock

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// MaxSpeed is the fastest speed accepted, in seconds of sky time per second
// of real time (about 11 days a second).
const MaxSpeed = 1e6

// maxElapsed limits how much real time a single Advance counts, so that a
// stalled program (a suspended laptop, say) doesn't throw the sky far away
// when it wakes.
const maxElapsed = time.Second

// Step is a size of nudge.
type Step int

const (
	Minute Step = iota
	Hour
	Day
)

func (s Step) String() string {
	switch s {
	case Minute:
		return "minute"
	case Hour:
		return "hour"
	case Day:
		return "day"
	}
	return "step"
}

// Clock is a moment that can run on its own. It is not safe for concurrent
// use.
type Clock struct {
	when  time.Time
	rate  float64 // seconds of sky time per real second; negative runs backwards
	since time.Time
}

// New returns a stopped clock showing t.
func New(t time.Time) *Clock { return &Clock{when: t} }

// Time returns the moment shown.
func (c *Clock) Time() time.Time { return c.when }

// Set moves the clock to t without changing whether it is running.
func (c *Clock) Set(t time.Time) { c.when = t }

// Running reports whether the clock is moving by itself.
func (c *Clock) Running() bool { return c.rate != 0 }

// Rate returns the signed speed, in seconds of sky time per real second, or
// zero when stopped.
func (c *Clock) Rate() float64 { return c.rate }

// Run starts the clock at speed seconds of sky time per real second, going
// forwards, or backwards if reverse is set. now is the real time it starts at.
// A speed that is not positive, or is beyond MaxSpeed, stops the clock.
func (c *Clock) Run(speed float64, reverse bool, now time.Time) {
	if !(speed > 0) || speed > MaxSpeed {
		c.Stop()
		return
	}
	c.rate, c.since = speed, now
	if reverse {
		c.rate = -speed
	}
}

// Stop stops the clock where it is.
func (c *Clock) Stop() { c.rate = 0 }

// Advance moves a running clock on by the real time since it was last
// advanced, and returns the new moment. A stopped clock doesn't move.
func (c *Clock) Advance(now time.Time) time.Time {
	if c.rate == 0 {
		return c.when
	}
	elapsed := now.Sub(c.since)
	c.since = now
	if elapsed <= 0 {
		return c.when
	}
	if elapsed > maxElapsed {
		elapsed = maxElapsed
	}
	c.when = c.when.Add(time.Duration(elapsed.Seconds() * c.rate * float64(time.Second)))
	return c.when
}

// Nudge moves the clock by n steps (negative goes back). Minutes and hours
// are exact; a day keeps the same wall-clock time in loc, so it is 23 or 25
// hours long when the clocks change. A wall-clock time that doesn't exist
// after a day step comes out an hour later, as time.Time does.
func (c *Clock) Nudge(s Step, n int, loc *time.Location) {
	switch s {
	case Minute:
		c.when = c.when.Add(time.Duration(n) * time.Minute)
	case Hour:
		c.when = c.when.Add(time.Duration(n) * time.Hour)
	case Day:
		c.when = c.when.In(loc).AddDate(0, 0, n)
	}
}

// ParseSpeed reads a speed typed as a number of times real time, such as
// "60", "0.5" or "3600x". It must be above zero and at most MaxSpeed.
func ParseSpeed(s string) (float64, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(t, "x"), "×"))
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("speed %q: use a number of times real time, e.g. 60", strings.TrimSpace(s))
	}
	if v <= 0 {
		return 0, fmt.Errorf("speed %q: must be above 0 (use Reverse to run backwards)", strings.TrimSpace(s))
	}
	if v > MaxSpeed {
		return 0, fmt.Errorf("speed %q: the most is %s times real time", strings.TrimSpace(s), FormatSpeed(MaxSpeed))
	}
	return v, nil
}

// FormatSpeed writes a speed as a number of times real time, e.g. "3600×".
func FormatSpeed(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + "×"
}
