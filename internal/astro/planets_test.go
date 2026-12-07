package astro

import (
	"math"
	"testing"
	"time"
)

func TestVenusMeeus(t *testing.T) {
	// Meeus example 33.a: Venus on 1992 December 20 at 0h TD. VSOP87 gives
	// R = 0.724603 and distance 0.910845 AU, and the apparent place is RA
	// 21h04m41.5s = 316.1727°, Dec −18°53′17″ = −18.8881°.
	jd := 2448976.5 - deltaT/86400
	st := PlanetPosition(Venus, jd)
	near(t, "sun distance", st.SunDist, 0.724603, 0.0005)
	near(t, "distance", st.Distance, 0.910845, 0.0005)
	// Precession to the date gives the mean place; the example's is apparent.
	near(t, "RA", st.RA, 316.1727, 0.02)
	near(t, "Dec", st.Dec, -18.8881, 0.02)
}

func TestSaturnIsHighInTheSouthAtNineInTheEvening(t *testing.T) {
	// Saturn was in Pisces in December 2026, near the meridian in the
	// evening.
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	jd := JulianDate(when)
	st := PlanetPosition(Saturn, jd)
	if st.RA < 5 || st.RA > 15 || st.Dec < -5 || st.Dec > 5 {
		t.Errorf("Saturn at RA %.2f° Dec %.2f°, want in Pisces near RA 0h 20m (about 5°), Dec about 0°", st.RA, st.Dec)
	}
	alt, az := PlanetHorizontal(st, jd, Site{Lat: 54.97, Lon: -2.10})
	if alt < 30 || alt > 45 || az < 160 || az > 240 {
		t.Errorf("Saturn at altitude %.1f° azimuth %.1f°, want high in the south", alt, az)
	}
	if st.Magnitude < 0 || st.Magnitude > 1.5 {
		t.Errorf("Saturn magnitude %.2f, want about +1", st.Magnitude)
	}
}

func TestPlanetsStayNearTheEcliptic(t *testing.T) {
	jd := JulianDate(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	for p := Mercury; p < NumPlanets; p++ {
		st := PlanetPosition(p, jd)
		if math.Abs(st.Dec) > 29 {
			t.Errorf("%v at declination %.1f°", p, st.Dec)
		}
		if st.Distance <= 0 || st.SunDist <= 0 {
			t.Errorf("%v at distances %.3f, %.3f AU", p, st.Distance, st.SunDist)
		}
	}
}

func TestPlanetMagnitudesAreAboutRight(t *testing.T) {
	// Typical brightness at opposition or greatest brightness.
	cases := []struct {
		p       Planet
		r, d, i float64
		lo, hi  float64
	}{
		{Venus, 0.72, 0.45, 110, -4.9, -4.0},
		{Jupiter, 5.2, 4.2, 0, -3.0, -2.5},
		{Mars, 1.38, 0.38, 0, -3.0, -2.5},
		{Uranus, 19.2, 18.2, 0, 5.4, 5.9},
		{Neptune, 30.0, 29.0, 0, 7.7, 8.0},
	}
	for _, c := range cases {
		m := planetMagnitude(c.p, c.r, c.d, c.i, vec{1, 0, 0})
		if m < c.lo || m > c.hi {
			t.Errorf("%v magnitude %.2f, want %.1f to %.1f", c.p, m, c.lo, c.hi)
		}
	}
}
