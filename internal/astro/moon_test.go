package astro

import (
	"math"
	"testing"
	"time"
)

func TestMoonArgumentsMeeus(t *testing.T) {
	// Meeus example 47.a: 1992 April 12, 0h TD.
	const tt = -0.077221081451
	l, d, m, mp, f, _ := moonArgs(tt)
	near(t, "L'", norm360(l), 134.290182, 1e-5)
	near(t, "D", norm360(d), 113.842304, 1e-5)
	near(t, "M", norm360(m), 97.643514, 1e-5)
	near(t, "M'", norm360(mp), 5.150833, 1e-5)
	near(t, "F", norm360(f), 219.889726, 1e-5)
}

func TestMoonPositionMeeus(t *testing.T) {
	// Meeus example 47.a: lon 133.162655, lat -3.229126, distance 368409.7 km,
	// apparent RA 134.688470, Dec 13.768368. Only the larger terms of the
	// series are kept, which leaves it about 0.005° out, so allow 0.01°.
	const jde = 2448724.5
	lon, lat, dist := moonEcliptic(jde)
	near(t, "longitude", lon, 133.162655, 0.01)
	near(t, "latitude", lat, -3.229126, 0.01)
	near(t, "distance", dist, 368409.7, 30)
	_, eps := sunApparent(jde)
	ra, dec := equatorial(lon*rad, lat*rad, eps)
	near(t, "RA", ra, 134.688470, 0.01)
	near(t, "Dec", dec, 13.768368, 0.01)
}

func TestMoonPhaseMeeus(t *testing.T) {
	// Meeus example 48.a: same moment, phase angle 69.0756°, 0.6786 lit.
	jd := 2448724.5 - deltaT/86400
	lit, i, waxing := MoonPhase(jd)
	near(t, "phase angle", i, 69.0756, 0.1)
	near(t, "lit", lit, 0.6786, 0.002)
	if !waxing {
		t.Error("the Moon of 1992-04-12 was waxing")
	}
}

func TestMoonPhaseKnownDates(t *testing.T) {
	for _, c := range []struct {
		name      string
		when      time.Time
		lo, hi    float64
		checkWax  bool
		wantWaxes bool
	}{
		{"solar eclipse, new moon", time.Date(2026, 8, 12, 17, 46, 0, 0, time.UTC), 0, 0.001, false, false},
		{"lunar eclipse, full moon", time.Date(2026, 3, 3, 11, 33, 0, 0, time.UTC), 0.999, 1, false, false},
		{"a week after new moon", time.Date(2026, 8, 19, 17, 46, 0, 0, time.UTC), 0.4, 0.6, true, true},
		{"a week after full moon", time.Date(2026, 3, 10, 11, 33, 0, 0, time.UTC), 0.4, 0.6, true, false},
	} {
		lit, _, waxing := MoonPhase(JulianDate(c.when))
		if lit < c.lo || lit > c.hi {
			t.Errorf("%s: lit %.4f, want %.3f-%.3f", c.name, lit, c.lo, c.hi)
		}
		if c.checkWax && waxing != c.wantWaxes {
			t.Errorf("%s: waxing = %v", c.name, waxing)
		}
	}
}

func TestMoonNearSunAtNewMoonAndOppositeAtFull(t *testing.T) {
	// During the 2026-08-12 eclipse the Moon is in front of the Sun.
	jd := JulianDate(time.Date(2026, 8, 12, 17, 46, 0, 0, time.UTC))
	mra, mdec, _ := MoonEquatorial(jd)
	sra, sdec := Sun(jd)
	sep := math.Acos(math.Sin(mdec*rad)*math.Sin(sdec*rad)+math.Cos(mdec*rad)*math.Cos(sdec*rad)*math.Cos((mra-sra)*rad)) / rad
	if sep > 1.0 {
		t.Errorf("Moon %.2f° from the Sun at the eclipse", sep)
	}
}

func TestTopocentricLowersTheMoon(t *testing.T) {
	// Parallax pushes the Moon down by about 0.95° x cos(altitude).
	site := Site{Lat: 54.97, Lon: -2.10}
	when := JulianDate(time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC))
	ra, dec, dist := MoonEquatorial(when)
	lst := LST(when, site.Lon)
	geo, _ := Horizontal(ra, dec, lst, site.Lat)
	tra, tdec := Topocentric(ra, dec, dist, lst, site.Lat)
	topo, _ := Horizontal(tra, tdec, lst, site.Lat)
	sinPi := math.Asin(earthRadiusKm/dist) / rad
	near(t, "drop", geo-topo, sinPi*math.Cos(geo*rad), 0.06)
	if geo-topo < 0.3 {
		t.Errorf("parallax only %.3f°", geo-topo)
	}
}

func TestTopocentricOnTheMeridianOnlyMovesDeclination(t *testing.T) {
	ra, dec := 100.0, 20.0
	tra, tdec := Topocentric(ra, dec, 384400, 100.0, 50)
	near(t, "RA unchanged on the meridian", tra, ra, 1e-9)
	if tdec >= dec {
		t.Errorf("declination went from %v to %v; a northern observer sees the Moon further south", dec, tdec)
	}
}

func TestMoonPhaseName(t *testing.T) {
	for _, c := range []struct {
		lit    float64
		waxing bool
		want   string
	}{
		{0.005, true, "new moon"}, {0.1, true, "waxing crescent"}, {0.1, false, "waning crescent"},
		{0.5, true, "first quarter"}, {0.51, false, "last quarter"},
		{0.7, true, "waxing gibbous"}, {0.9, false, "waning gibbous"}, {0.995, true, "full moon"},
	} {
		if got := MoonPhaseName(c.lit, c.waxing); got != c.want {
			t.Errorf("MoonPhaseName(%v, %v) = %q, want %q", c.lit, c.waxing, got, c.want)
		}
	}
}

func TestMoonRadiusAndHorizontal(t *testing.T) {
	near(t, "radius at the mean distance", MoonRadius(384400), 0.2589, 0.001)
	near(t, "radius at perigee", MoonRadius(357000), 0.2788, 0.001)

	// The helpers agree with doing the steps by hand.
	site := Site{Lat: 54.97, Lon: -2.10}
	jd := JulianDate(time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC))
	alt, az, dist := MoonHorizontal(jd, site)
	lst := LST(jd, site.Lon)
	ra, dec, d := MoonEquatorial(jd)
	ra, dec = Topocentric(ra, dec, d, lst, site.Lat)
	wantAlt, wantAz := Horizontal(ra, dec, lst, site.Lat)
	near(t, "alt", alt, wantAlt, 1e-9)
	near(t, "az", az, wantAz, 1e-9)
	near(t, "dist", dist, d, 1e-9)

	sra, sdec := Sun(jd)
	sAlt, sAz := Horizontal(sra, sdec, lst, site.Lat)
	gotAlt, gotAz := SunHorizontal(jd, site)
	near(t, "sun alt", gotAlt, sAlt, 1e-9)
	near(t, "sun az", gotAz, sAz, 1e-9)
}
