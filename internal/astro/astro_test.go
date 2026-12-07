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
