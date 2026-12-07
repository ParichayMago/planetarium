package astro

import (
	"math"
	"testing"
	"time"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f ± %.4f", name, got, want, tol)
	}
}

func TestJulianDateAndGMST(t *testing.T) {
	j2000 := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	near(t, "JD", JulianDate(j2000), 2451545.0, 1e-9)
	near(t, "GMST at J2000", GMST(2451545.0), 280.46061837, 1e-6)
	// Meeus example 12.a: 1987-04-10 00:00 UT, GMST = 13h10m46.3668s.
	jd := JulianDate(time.Date(1987, 4, 10, 0, 0, 0, 0, time.UTC))
	near(t, "JD 1987", jd, 2446895.5, 1e-9)
	near(t, "GMST 1987", GMST(jd), (13+10.0/60+46.3668/3600)*15, 1e-4)
}

func TestJulianDateOutsideUnixNanoRange(t *testing.T) {
	// Meeus: 2300-01-01 00:00 UT is JD 2561117.5, past where UnixNano overflows.
	near(t, "JD 2300", JulianDate(time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC)), 2561117.5, 1e-9)
	near(t, "JD 1600", JulianDate(time.Date(1600, 1, 1, 0, 0, 0, 0, time.UTC)), 2305447.5, 1e-9)
	near(t, "JD fraction", JulianDate(time.Date(2000, 1, 1, 18, 0, 0, 500_000_000, time.UTC)), 2451545.25+0.5/86400, 1e-9)
}

func TestPrecessMeeus(t *testing.T) {
	// Meeus example 21.b: Theta Persei, J2000 -> 2028 Nov 13.19 TD.
	jd := 2462088.69
	ra, dec := Precess(41.054063, 49.227750, jd)
	near(t, "RA", ra, 41.547214, 1e-4)
	near(t, "Dec", dec, 49.348483, 1e-4)
}

func TestHorizontal(t *testing.T) {
	const lat = 55.0
	// On the meridian south of the zenith.
	alt, az := Horizontal(100, 0, 100, lat)
	near(t, "alt", alt, 35, 1e-9)
	near(t, "az", az, 180, 1e-9)
	// At the zenith.
	alt, _ = Horizontal(10, lat, 10, lat)
	near(t, "zenith alt", alt, 90, 1e-9)
	// Circumpolar star at upper culmination, north of zenith.
	alt, az = Horizontal(0, 80, 0, lat)
	near(t, "alt", alt, 55+10, 1e-9)
	near(t, "az", math.Min(az, 360-az), 0, 1e-9)
	// A star on the celestial equator one hour west of the meridian is in the south-west.
	_, az = Horizontal(0, 0, 15, lat)
	if az < 180 || az > 270 {
		t.Errorf("west of meridian az = %.1f, want in (180, 270)", az)
	}
	// Rising: equator star six hours east of the meridian is due east on the horizon-ish.
	alt, az = Horizontal(90, 0, 0, lat)
	near(t, "alt", alt, 0, 1e-9)
	near(t, "az", az, 90, 1e-9)
	// Polaris-like pole: altitude equals latitude.
	alt, _ = Horizontal(0, 90, 123, lat)
	near(t, "pole alt", alt, lat, 1e-9)
}

func TestSunMeeus(t *testing.T) {
	// Meeus example 25.a: 1992 Oct 13 0h TD, apparent RA 198.38083°, Dec -7.78507°.
	ra, dec := Sun(2448908.5)
	near(t, "RA", ra, 198.38083, 0.005)
	near(t, "Dec", dec, -7.78507, 0.005)
}

func TestSunSeasons(t *testing.T) {
	// Dec is about +23.4 at the June solstice, 0 at the equinox, -23.4 in December.
	for _, c := range []struct {
		t    time.Time
		dec  float64
		tol  float64
		name string
	}{
		{time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC), 23.44, 0.05, "June solstice"},
		{time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC), -23.44, 0.05, "December solstice"},
		{time.Date(2026, 3, 20, 14, 46, 0, 0, time.UTC), 0, 0.05, "March equinox"},
	} {
		_, dec := Sun(JulianDate(c.t))
		near(t, c.name, dec, c.dec, c.tol)
	}
}

func TestSunAltitudeAtHexham(t *testing.T) {
	// Midwinter noon at 55°N: the Sun peaks near 90-55-22.6 = 12.4° up, due south,
	// and is well down at midnight.
	site := Site{Lat: 54.97, Lon: -2.10}
	alt := func(h, m int) (float64, float64) {
		jd := JulianDate(time.Date(2026, 12, 7, h, m, 0, 0, time.UTC))
		ra, dec := Sun(jd)
		return Horizontal(ra, dec, LST(jd, site.Lon), site.Lat)
	}
	a, az := alt(12, 2) // mean noon here is 12:08 UT; the equation of time on 7 Dec is about +6.5 min
	near(t, "noon altitude", a, 90-54.97-22.7, 0.3)
	near(t, "noon azimuth", az, 180, 1.5)
	if a, _ := alt(0, 0); a > -40 {
		t.Errorf("midnight altitude %.1f, want well below the horizon", a)
	}
}

func TestTwilight(t *testing.T) {
	for alt, want := range map[float64]string{
		30: "day", 0: "day", -0.8: "day", -0.9: "civil twilight", -6: "civil twilight", -6.1: "nautical twilight",
		-12: "nautical twilight", -15: "astronomical twilight", -18: "astronomical twilight", -18.1: "night", -50: "night",
	} {
		if got := Twilight(alt); got != want {
			t.Errorf("Twilight(%v) = %q, want %q", alt, got, want)
		}
	}
}

func TestRefraction(t *testing.T) {
	// Meeus: about 34' at apparent altitude 0, which is true altitude -0.57°;
	// 5.3' at 10°; 1' at 45°; nothing overhead.
	near(t, "apparent horizon", Apparent(-0.5667), 0, 0.01)
	near(t, "at 10°", Refraction(10)*60, 5.4, 0.2)
	near(t, "at 45°", Refraction(45)*60, 1.0, 0.1)
	near(t, "at 90°", Refraction(90)*60, 0, 0.01)
	// It only ever lifts, and more the lower the object.
	prev := math.Inf(1)
	for h := -1.0; h <= 90; h += 0.25 {
		r := Refraction(h)
		if r < 0 || r > prev+1e-12 {
			t.Fatalf("refraction %v at %v° after %v", r, h, prev)
		}
		prev = r
	}
	// It fades smoothly out of existence below the horizon.
	if Refraction(-2) != 0 || Refraction(-5) != 0 {
		t.Error("refraction well below the horizon")
	}
	if d := Refraction(-1.001) - Refraction(-0.999); math.Abs(d) > 0.01 {
		t.Errorf("refraction jumps by %v at -1°", d)
	}
}

func TestSunsetPutsTheUpperEdgeOnTheHorizon(t *testing.T) {
	// The almanac convention: the Sun's centre is 0.8333° below the horizon
	// at sunset. With refraction its upper edge should then sit on it.
	top := ApparentCentre(-0.8333, SunRadius) + SunRadius
	near(t, "upper edge", top, 0, 0.02)
	// High up the disc is just lifted by the little refraction there.
	near(t, "high centre", ApparentCentre(45, SunRadius), 45+Refraction(45), 0.002)
}

func TestEclipticPoints(t *testing.T) {
	jd := JulianDate(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	ra, dec := EclipticPoint(0, jd)
	near(t, "equinox RA", math.Mod(ra+180, 360)-180, 0, 1e-9)
	near(t, "equinox Dec", dec, 0, 1e-9)
	ra, dec = EclipticPoint(90, jd)
	near(t, "solstice RA", ra, 90, 1e-9)
	near(t, "solstice Dec", dec, 23.4366, 0.002) // the obliquity, 23.4392911° at J2000, a little less now
	// The Sun is on it.
	sunRA, sunDec := Sun(jd)
	lambda, _ := sunApparent(jd)
	ra, dec = EclipticPoint(lambda/rad, jd)
	near(t, "Sun RA", math.Mod(ra-sunRA+540, 360)-180, 0, 0.005)
	near(t, "Sun Dec", dec, sunDec, 0.005)
}
