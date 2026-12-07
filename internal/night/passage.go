package night

import (
	"time"

	"planetarium/internal/astro"
)

// Track describes something that rises, crosses the meridian and sets: where
// it is on the sky of date at any moment.
type Track struct {
	// Position gives its right ascension and declination of date in degrees
	// as seen from the observer, at the UT Julian Date jd, and its angular
	// radius in degrees: zero for a point such as a star or planet, which
	// rises when it is seen on the horizon, refraction included, and the
	// radius of a disc such as the Moon, which rises when its upper edge is.
	Position func(jd float64) (ra, dec, radius float64)
}

// Transit is a crossing of the meridian, with the altitude the thing is seen
// at then, in degrees; it is negative when the crossing is below the horizon.
type Transit struct {
	Time time.Time
	Alt  float64
}

// Passage is what a Track does between noon on one day and noon on the next.
type Passage struct {
	Start, End time.Time
	// Rises and Sets are the times it crosses the horizon, in order.
	Rises, Sets []time.Time
	Transits    []Transit
	// UpAtStart says whether it is above the horizon at Start, which is all
	// there is to say about the horizon when it neither rises nor sets.
	UpAtStart bool
}

// passageStep is how finely the night is scanned for the thing crossing the
// horizon or the meridian; nothing seen from the ground moves fast enough to
// be missed by it.
const passageStep = 4 * time.Minute

// ComputePassage finds the rises, sets and meridian transits of tr during the
// night that t belongs to (noon to noon in loc), for an observer at site.
func ComputePassage(t time.Time, site astro.Site, loc *time.Location, tr Track) Passage {
	start, end := Window(t, loc)
	p := Passage{Start: start, End: end}

	var times []time.Time
	for s := start; s.Before(end); s = s.Add(passageStep) {
		times = append(times, s)
	}
	times = append(times, end)

	type sample struct{ margin, hour, alt, apparent float64 }
	at := func(t time.Time) sample {
		jd := astro.JulianDate(t)
		ra, dec, radius := tr.Position(jd)
		lst := astro.LST(jd, site.Lon)
		alt, _ := astro.Horizontal(ra, dec, lst, site.Lat)
		h := lst - ra
		for h >= 180 {
			h -= 360
		}
		for h < -180 {
			h += 360
		}
		if radius > 0 {
			return sample{alt + moonRefraction + radius, h, alt, astro.ApparentCentre(alt, radius)}
		}
		return sample{astro.Apparent(alt), h, alt, astro.Apparent(alt)}
	}
	samples := make([]sample, len(times))
	margin := make([]float64, len(times))
	hour := make([]float64, len(times))
	for i, tt := range times {
		samples[i] = at(tt)
		margin[i], hour[i] = samples[i].margin, samples[i].hour
	}
	p.UpAtStart = margin[0] >= 0

	for i := 0; i+1 < len(times); i++ {
		pair := times[i : i+2]
		if tt, ok := crossing(pair, margin[i:i+2], func(t time.Time) float64 { return at(t).margin }, false); ok {
			p.Rises = append(p.Rises, clamp(tt, start, end))
		}
		if tt, ok := crossing(pair, margin[i:i+2], func(t time.Time) float64 { return at(t).margin }, true); ok {
			p.Sets = append(p.Sets, clamp(tt, start, end))
		}
		// The hour angle runs up through zero at the transit; the jump from
		// +180° to -180° half a day later is a fall, so it isn't one.
		if tt, ok := crossing(pair, hour[i:i+2], func(t time.Time) float64 { return at(t).hour }, false); ok {
			tt = clamp(tt, start, end)
			p.Transits = append(p.Transits, Transit{tt, at(tt).apparent})
		}
	}
	return p
}
