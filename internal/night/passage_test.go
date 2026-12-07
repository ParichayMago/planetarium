package night

import (
	"math"
	"testing"
	"time"

	"planetarium/internal/astro"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f ± %.4f", name, got, want, tol)
	}
}

func fixedStar(ra, dec float64) Track {
	return Track{Position: func(float64) (float64, float64, float64) { return ra, dec, 0 }}
}

func moonTrack(site astro.Site) Track {
	return Track{Position: func(jd float64) (float64, float64, float64) {
		ra, dec, dist := astro.MoonEquatorial(jd)
		ra, dec = astro.Topocentric(ra, dec, dist, astro.LST(jd, site.Lon), site.Lat)
		return ra, dec, astro.MoonRadius(dist)
	}}
}

func TestStarOnTheEquatorRisesTransitsAndSetsInOrder(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	p := ComputePassage(when, hexham, time.UTC, fixedStar(120, 0)) // RA 8h
	if len(p.Rises) != 1 || len(p.Sets) != 1 || len(p.Transits) != 1 {
		t.Fatalf("rises %v sets %v transits %v, want one of each", p.Rises, p.Sets, p.Transits)
	}
	rise, set, tr := p.Rises[0], p.Sets[0], p.Transits[0]
	if !(rise.Before(tr.Time) && tr.Time.Before(set)) {
		t.Errorf("rise %v, transit %v, set %v out of order", rise, tr.Time, set)
	}
	// On the equator of the sky it is up for about 12 hours, less a few
	// minutes of refraction either side, so the transit is the middle.
	up := set.Sub(rise)
	if up < 12*time.Hour || up > 12*time.Hour+10*time.Minute {
		t.Errorf("up for %v, want a little over 12h", up)
	}
	near(t, "transit altitude", tr.Alt, 90-hexham.Lat+astro.Refraction(90-hexham.Lat), 0.01)
	// At the transit the sidereal time is the star's right ascension.
	lst := astro.LST(astro.JulianDate(tr.Time), hexham.Lon)
	near(t, "sidereal time at transit", lst, 120, 0.2)
	// A star on the horizon is seen there, refraction and all.
	for _, e := range []time.Time{rise, set} {
		jd := astro.JulianDate(e)
		alt, _ := astro.Horizontal(120, 0, astro.LST(jd, hexham.Lon), hexham.Lat)
		near(t, "apparent altitude at "+e.Format("15:04"), astro.Apparent(alt), 0, 0.1)
	}
	if !p.Start.Equal(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)) || !p.End.Equal(p.Start.Add(24*time.Hour)) {
		t.Errorf("window %v to %v", p.Start, p.End)
	}
}

func TestCircumpolarAndNeverRisingStars(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	pole := ComputePassage(when, hexham, time.UTC, fixedStar(37.95, 89.26))
	if len(pole.Rises)+len(pole.Sets) != 0 || !pole.UpAtStart {
		t.Errorf("Polaris rises %v sets %v up %v, want up all night", pole.Rises, pole.Sets, pole.UpAtStart)
	}
	if len(pole.Transits) != 1 || pole.Transits[0].Alt < 54 || pole.Transits[0].Alt > 56 {
		t.Errorf("Polaris transits %v, want one at about 55°", pole.Transits)
	}
	south := ComputePassage(when, hexham, time.UTC, fixedStar(200, -75))
	if len(south.Rises)+len(south.Sets) != 0 || south.UpAtStart {
		t.Errorf("southern star rises %v sets %v up %v, want never up", south.Rises, south.Sets, south.UpAtStart)
	}
	if len(south.Transits) != 1 || south.Transits[0].Alt > 0 {
		t.Errorf("southern star transits %v, want one below the horizon", south.Transits)
	}
}

func TestMoonPassageMatchesTheNightList(t *testing.T) {
	loc := zone(t, "Europe/London")
	for day := 1; day <= 28; day++ {
		when := time.Date(2026, 12, day, 21, 0, 0, 0, loc)
		n := Compute(when, hexham, loc)
		p := ComputePassage(when, hexham, loc, moonTrack(hexham))
		var rises, sets []time.Time
		for _, e := range n.Moon {
			if e.Name == "Moonrise" {
				rises = append(rises, e.Time)
			} else {
				sets = append(sets, e.Time)
			}
		}
		if !sameTimes(p.Rises, rises) || !sameTimes(p.Sets, sets) {
			t.Errorf("%d Dec: rises %v sets %v, night list has rises %v sets %v", day, p.Rises, p.Sets, rises, sets)
		}
		for _, tr := range p.Transits {
			// A transit is the Moon's highest point of the day.
			before := moonAlt(tr.Time.Add(-30*time.Minute), loc)
			after := moonAlt(tr.Time.Add(30*time.Minute), loc)
			if tr.Alt < before-0.01 || tr.Alt < after-0.01 {
				t.Errorf("%d Dec: transit at %v is %.2f° but %.2f° half an hour either side", day, tr.Time, tr.Alt, math.Max(before, after))
			}
		}
	}
}

func moonAlt(t time.Time, _ *time.Location) float64 {
	jd := astro.JulianDate(t)
	alt, _, dist := astro.MoonHorizontal(jd, hexham)
	return astro.ApparentCentre(alt, astro.MoonRadius(dist))
}

func sameTimes(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func TestJupiterIsStillDownAtNineAndRisesLater(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	track := Track{Position: func(jd float64) (float64, float64, float64) {
		st := astro.PlanetPosition(astro.Jupiter, jd)
		return st.RA, st.Dec, 0
	}}
	p := ComputePassage(when, hexham, time.UTC, track)
	if len(p.Rises) != 1 || !p.Rises[0].After(when) || p.Rises[0].After(when.Add(3*time.Hour)) {
		t.Errorf("Jupiter rises %v, want within a few hours after 21:00", p.Rises)
	}
	// It is just about to set at noon, and is up again by the end of the night.
	if !p.UpAtStart || len(p.Sets) != 1 || p.Sets[0].After(when.Add(-8*time.Hour)) {
		t.Errorf("Jupiter up at noon %v, sets %v, want setting shortly after noon", p.UpAtStart, p.Sets)
	}
}

func TestPeakIsTheTransitWhenItFallsInTheDark(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	p := ComputePassage(when, hexham, time.UTC, fixedStar(80, 10)) // RA 5h20m: transits about 00:30
	if len(p.Transits) != 1 {
		t.Fatalf("transits %v", p.Transits)
	}
	if p.Peak.Where != Inside || !p.Peak.Time.Equal(p.Transits[0].Time) || math.Abs(p.Peak.Alt-p.Transits[0].Alt) > 0.01 {
		t.Errorf("peak %+v, want the transit %+v", p.Peak, p.Transits[0])
	}
	// The span is from the end of civil twilight to its start: about 16:25 to 07:35.
	n := Compute(when, hexham, time.UTC)
	var dusk, dawn time.Time
	for _, e := range append(n.Evening, n.Morning...) {
		switch e.Name {
		case "Civil twilight ends":
			dusk = e.Time
		case "Civil twilight begins":
			dawn = e.Time
		}
	}
	if !p.DarkStart.Equal(dusk) || !p.DarkEnd.Equal(dawn) {
		t.Errorf("dark from %v to %v, want %v to %v", p.DarkStart, p.DarkEnd, dusk, dawn)
	}
}

func TestSomethingAlreadyGoingDownAtDuskIsBestAtDusk(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	// RA 17h20m transits in the early afternoon, in daylight, and is lower every
	// minute after dusk.
	p := ComputePassage(when, hexham, time.UTC, fixedStar(260, 30))
	if len(p.Transits) != 1 || !p.Transits[0].Time.Before(p.DarkStart) {
		t.Fatalf("transits %v, want one before dusk %v", p.Transits, p.DarkStart)
	}
	if p.Peak.Where != AtStart || !p.Peak.Time.Equal(p.DarkStart) {
		t.Errorf("peak %+v, want at dusk %v", p.Peak, p.DarkStart)
	}
	if p.Peak.Alt >= p.Transits[0].Alt || p.Peak.Alt < 0 {
		t.Errorf("peak %.1f° against %.1f° at the transit", p.Peak.Alt, p.Transits[0].Alt)
	}
	// Nothing later in the dark is higher.
	for m := 0; m < 15*60; m += 7 {
		tt := p.DarkStart.Add(time.Duration(m) * time.Minute)
		if tt.After(p.DarkEnd) {
			break
		}
		jd := astro.JulianDate(tt)
		alt, _ := astro.Horizontal(260, 30, astro.LST(jd, hexham.Lon), hexham.Lat)
		if a := astro.Apparent(alt); a > p.Peak.Alt+1e-6 {
			t.Fatalf("%.2f° at %v beats the peak %.2f°", a, tt, p.Peak.Alt)
		}
	}
}

func TestSomethingStillRisingAtDawnIsBestAtDawn(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	p := ComputePassage(when, hexham, time.UTC, fixedStar(195, 20)) // RA 13h transits after dawn
	if p.Peak.Where != AtEnd || !p.Peak.Time.Equal(p.DarkEnd) {
		t.Errorf("peak %+v, want at dawn %v", p.Peak, p.DarkEnd)
	}
}

func TestNothingToSeeWhenItNeverGetsUpInTheDark(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	p := ComputePassage(when, hexham, time.UTC, fixedStar(200, -75))
	if p.Peak.Alt >= 0 {
		t.Errorf("peak %+v for a star that never rises", p.Peak)
	}
}

func TestPeakWithNoSunsetOrNoTwilightUsesWhatThereIs(t *testing.T) {
	// Midsummer at Hexham has civil twilight at the ends of the night; at
	// 78°N the Sun does not set, so the whole night is searched.
	when := time.Date(2026, 6, 21, 21, 0, 0, 0, time.UTC)
	svalbard := astro.Site{Lat: 78.2, Lon: 15.6}
	p := ComputePassage(when, svalbard, time.UTC, fixedStar(80, 10))
	if !p.DarkStart.Equal(p.Start) || !p.DarkEnd.Equal(p.End) {
		t.Errorf("polar day: dark %v to %v, want the whole night %v to %v", p.DarkStart, p.DarkEnd, p.Start, p.End)
	}
}

func TestPeakIsLookedForOnlyInTheSpanGiven(t *testing.T) {
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	tr := fixedStar(120, 0) // RA 8h, transits in the small hours
	whole := ComputePassage(when, hexham, time.UTC, tr)

	from, to := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 0, 30, 0, 0, time.UTC)
	p := ComputePassageIn(when, hexham, time.UTC, tr, from, to)
	if !p.DarkStart.Equal(from) || !p.DarkEnd.Equal(to) {
		t.Errorf("span %v to %v, want %v to %v", p.DarkStart, p.DarkEnd, from, to)
	}
	if p.Peak.Where != AtEnd || !p.Peak.Time.Equal(to) {
		t.Errorf("peak %+v, want the end of the span, still rising", p.Peak)
	}
	if p.Peak.Alt >= whole.Peak.Alt {
		t.Errorf("peak %.1f° in the span is not lower than %.1f° over the night", p.Peak.Alt, whole.Peak.Alt)
	}
	if len(p.Rises) != len(whole.Rises) || len(p.Transits) != len(whole.Transits) {
		t.Error("rises and transits depend on the span")
	}

	// A span with nothing in it, or outside the night, falls back to the night.
	for _, span := range [][2]time.Time{{to, from}, {from, from}} {
		q := ComputePassageIn(when, hexham, time.UTC, tr, span[0], span[1])
		if q.DarkEnd.Sub(q.DarkStart) != 24*time.Hour {
			t.Errorf("empty span gave %v to %v", q.DarkStart, q.DarkEnd)
		}
	}
}
