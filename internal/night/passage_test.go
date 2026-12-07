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
