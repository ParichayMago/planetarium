// Package night works out when the Sun and Moon cross the horizon and the
// twilight limits during a night, for an observer at a place.
package night

import (
	"fmt"
	"math"
	"time"

	"planetarium/internal/astro"
)

const (
	// RiseSetAlt is the altitude of the Sun's centre at sunrise and sunset:
	// its semi-diameter (16') plus the usual allowance for refraction at the
	// horizon (34'), which is how published tables define them. The sky drawn
	// by the program has no refraction, so at the time listed the Sun's disc is
	// about 0.8° below the drawn horizon.
	RiseSetAlt = -0.8333

	// moonRefraction is the refraction allowance at the horizon, in degrees.
	// The Moon rises and sets when its upper limb is on the horizon, so its
	// centre is at -(moonRefraction + angular radius).
	moonRefraction = 34.0 / 60

	step = 2 * time.Minute // how finely the night is scanned for crossings
)

// Event is something that happens at an instant.
type Event struct {
	Name string
	Time time.Time // rounded to the minute
}

// Night is what happens between noon on one day and noon on the next.
type Night struct {
	Start, End time.Time
	// Evening has sunset and the ends of civil, nautical and astronomical
	// twilight, in that order; Morning has the starts of astronomical, nautical
	// and civil twilight and then sunrise. Any that don't happen are left out.
	Evening, Morning []Event
	// Moon has the moonrises and moonsets in time order.
	Moon []Event
	// Notes explains what is missing, e.g. no astronomical darkness in June.
	Notes []string
}

// Window returns the noon-to-noon span that the night belonging to t falls in:
// from local noon on the day of the evening to local noon the next day. Before
// noon t belongs to the night that began the evening before.
func Window(t time.Time, loc *time.Location) (start, end time.Time) {
	lt := t.In(loc)
	y, m, d := lt.Date()
	if lt.Hour() < 12 {
		d--
	}
	return time.Date(y, m, d, 12, 0, 0, 0, loc), time.Date(y, m, d+1, 12, 0, 0, 0, loc)
}

type slot struct {
	name string
	alt  float64
	down bool // the Sun is going down through alt
}

var eveningSlots = []slot{
	{"Sunset", RiseSetAlt, true},
	{"Civil twilight ends", -6, true},
	{"Nautical twilight ends", -12, true},
	{"Astronomical twilight ends", -18, true},
}

var morningSlots = []slot{
	{"Astronomical twilight begins", -18, false},
	{"Nautical twilight begins", -12, false},
	{"Civil twilight begins", -6, false},
	{"Sunrise", RiseSetAlt, false},
}

// Compute finds the events of the night that t belongs to, for an observer at
// site, with times in loc's calendar.
func Compute(t time.Time, site astro.Site, loc *time.Location) Night {
	start, end := Window(t, loc)
	n := Night{Start: start, End: end}

	var times []time.Time
	for s := start; s.Before(end); s = s.Add(step) {
		times = append(times, s)
	}
	times = append(times, end)

	sun := func(t time.Time) float64 {
		a, _ := astro.SunHorizontal(astro.JulianDate(t), site)
		return a
	}
	sunAlts := make([]float64, len(times))
	sunMin, sunMax := math.Inf(1), math.Inf(-1)
	for i, tt := range times {
		sunAlts[i] = sun(tt)
		sunMin, sunMax = math.Min(sunMin, sunAlts[i]), math.Max(sunMax, sunAlts[i])
	}

	find := func(slots []slot) []Event {
		var out []Event
		for _, sl := range slots {
			f := func(t time.Time) float64 { return sun(t) - sl.alt }
			vals := make([]float64, len(times))
			for i := range vals {
				vals[i] = sunAlts[i] - sl.alt
			}
			if tt, ok := crossing(times, vals, f, sl.down); ok {
				out = append(out, Event{sl.name, clamp(tt, start, end)})
			}
		}
		return out
	}
	n.Evening, n.Morning = find(eveningSlots), find(morningSlots)

	// A limit the Sun doesn't cross all night, in either direction.
	for i, ev := range eveningSlots {
		morning := morningSlots[len(morningSlots)-1-i]
		if !has(n.Evening, ev.name) && !has(n.Morning, morning.name) {
			n.Notes = append(n.Notes, sunNote(ev.alt, sunMin, sunMax))
		}
	}

	// The Moon: its centre is at -(refraction + radius) when it rises or sets,
	// and the radius changes with distance, so the threshold is part of the
	// function being searched.
	moon := func(t time.Time) float64 {
		a, _, dist := astro.MoonHorizontal(astro.JulianDate(t), site)
		return a + moonRefraction + astro.MoonRadius(dist)
	}
	moonVals := make([]float64, len(times))
	for i, tt := range times {
		moonVals[i] = moon(tt)
	}
	for i := 0; i+1 < len(times); i++ {
		for _, down := range []bool{false, true} {
			if tt, ok := crossing(times[i:i+2], moonVals[i:i+2], moon, down); ok {
				name := "Moonrise"
				if down {
					name = "Moonset"
				}
				n.Moon = append(n.Moon, Event{name, clamp(tt, start, end)})
			}
		}
	}
	if len(n.Moon) == 0 {
		if moonVals[0] > 0 {
			n.Notes = append(n.Notes, "The Moon is above the horizon all night: no moonrise or moonset.")
		} else {
			n.Notes = append(n.Notes, "The Moon is below the horizon all night: no moonrise or moonset.")
		}
	}
	return n
}

func has(es []Event, name string) bool {
	for _, e := range es {
		if e.Name == name {
			return true
		}
	}
	return false
}

func sunNote(alt, min, max float64) string {
	switch {
	case alt == RiseSetAlt && min > alt:
		return "The Sun does not set tonight."
	case alt == RiseSetAlt && max < alt:
		return "The Sun does not rise today."
	case min > alt:
		what := map[float64]string{
			-6:  "it never gets as dark as the end of civil twilight",
			-12: "it never gets as dark as the end of nautical twilight",
			-18: "it never gets astronomically dark",
		}[alt]
		return fmt.Sprintf("The Sun stays above %.0f° all night: %s.", alt, what)
	}
	return fmt.Sprintf("The Sun stays below %.0f° throughout.", alt)
}

// crossing finds the first time in times where vals goes from the wrong side
// of zero to the right one (down: positive to negative), refining the time
// with f to the second.
func crossing(times []time.Time, vals []float64, f func(time.Time) float64, down bool) (time.Time, bool) {
	for i := 0; i+1 < len(times); i++ {
		a, b := vals[i], vals[i+1]
		if (down && a >= 0 && b < 0) || (!down && a < 0 && b >= 0) {
			lo, hi := times[i], times[i+1]
			for hi.Sub(lo) > time.Second {
				mid := lo.Add(hi.Sub(lo) / 2)
				if (f(mid) >= 0) == (a >= 0) {
					lo = mid
				} else {
					hi = mid
				}
			}
			return hi.Round(time.Minute), true
		}
	}
	return time.Time{}, false
}

// clamp keeps a rounded time inside the window, so that an event a few
// seconds before noon doesn't round into the next night.
func clamp(t, start, end time.Time) time.Time {
	if !t.Before(end) {
		return end.Add(-time.Minute)
	}
	if t.Before(start) {
		return start
	}
	return t
}
