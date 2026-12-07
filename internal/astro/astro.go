// Package astro holds the small amount of positional astronomy needed to
// place catalogue stars on the sky of a given place and time.
package astro

import (
	"math"
	"time"
)

const rad = math.Pi / 180

// Site is an observer's position. Longitude is positive east.
type Site struct {
	Lat, Lon float64 // degrees
}

// JulianDate returns the Julian Date for t (UT, ignoring UT1-UTC).
func JulianDate(t time.Time) float64 {
	const unixEpochJD = 2440587.5
	return unixEpochJD + (float64(t.Unix())+float64(t.Nanosecond())/1e9)/86400
}

// GMST returns Greenwich mean sidereal time in degrees, in [0, 360).
func GMST(jd float64) float64 {
	d := jd - 2451545.0
	t := d / 36525
	g := 280.46061837 + 360.98564736629*d + 0.000387933*t*t - t*t*t/38710000
	return norm360(g)
}

// LST returns local mean sidereal time in degrees.
func LST(jd, lonEast float64) float64 { return norm360(GMST(jd) + lonEast) }

// Precess converts J2000 equatorial coordinates (degrees) to the mean
// equator and equinox of the date given by jd (IAU 1976 precession).
func Precess(ra, dec, jd float64) (raNow, decNow float64) {
	t := (jd - 2451545.0) / 36525
	const arcsec = rad / 3600
	zeta := (2306.2181*t + 0.30188*t*t + 0.017998*t*t*t) * arcsec
	z := (2306.2181*t + 1.09468*t*t + 0.018203*t*t*t) * arcsec
	theta := (2004.3109*t - 0.42665*t*t - 0.041833*t*t*t) * arcsec

	a0, d0 := ra*rad, dec*rad
	a := math.Cos(d0) * math.Sin(a0+zeta)
	b := math.Cos(theta)*math.Cos(d0)*math.Cos(a0+zeta) - math.Sin(theta)*math.Sin(d0)
	c := math.Sin(theta)*math.Cos(d0)*math.Cos(a0+zeta) + math.Cos(theta)*math.Sin(d0)
	return norm360((math.Atan2(a, b) + z) / rad), math.Asin(c) / rad
}

// Horizontal converts equatorial coordinates of date to altitude and azimuth
// in degrees. Azimuth is measured from north through east. lst is local
// sidereal time in degrees. No atmospheric refraction is applied.
func Horizontal(ra, dec, lst, lat float64) (alt, az float64) {
	h := (lst - ra) * rad
	d, phi := dec*rad, lat*rad
	sinAlt := math.Sin(d)*math.Sin(phi) + math.Cos(d)*math.Cos(phi)*math.Cos(h)
	north := math.Sin(d)*math.Cos(phi) - math.Cos(d)*math.Sin(phi)*math.Cos(h)
	east := -math.Cos(d) * math.Sin(h)
	return math.Asin(clamp(sinAlt)) / rad, norm360(math.Atan2(east, north) / rad)
}

func norm360(x float64) float64 {
	x = math.Mod(x, 360)
	if x < 0 {
		x += 360
	}
	return x
}

func clamp(x float64) float64 { return math.Max(-1, math.Min(1, x)) }

// sunApparent returns the Sun's apparent ecliptic longitude and the true
// obliquity of the ecliptic, in radians, at jd.
func sunApparent(jd float64) (lambda, eps float64) {
	t := (jd - 2451545.0) / 36525
	l0 := 280.46646 + 36000.76983*t + 0.0003032*t*t
	m := (357.52911 + 35999.05029*t - 0.0001537*t*t) * rad
	c := (1.914602-0.004817*t-0.000014*t*t)*math.Sin(m) +
		(0.019993-0.000101*t)*math.Sin(2*m) +
		0.000289*math.Sin(3*m)
	omega := (125.04 - 1934.136*t) * rad
	lambda = (l0 + c - 0.00569 - 0.00478*math.Sin(omega)) * rad
	eps = (23.4392911 - 0.0130042*t + 0.00256*math.Cos(omega)) * rad
	return lambda, eps
}

// Sun returns the Sun's apparent right ascension and declination in degrees,
// on the true equator and equinox of the date given by jd, to about 0.01°
// (Meeus, Astronomical Algorithms, chapter 25).
func Sun(jd float64) (ra, dec float64) {
	lambda, eps := sunApparent(jd)
	return equatorial(lambda, 0, eps)
}

// equatorial converts ecliptic longitude and latitude to right ascension and
// declination in degrees, all angles given in radians.
func equatorial(lon, lat, eps float64) (ra, dec float64) {
	ra = norm360(math.Atan2(math.Sin(lon)*math.Cos(eps)-math.Tan(lat)*math.Sin(eps), math.Cos(lon)) / rad)
	dec = math.Asin(clamp(math.Sin(lat)*math.Cos(eps)+math.Cos(lat)*math.Sin(eps)*math.Sin(lon))) / rad
	return ra, dec
}

// SunsetAlt is the true altitude of the Sun's centre at sunrise and sunset:
// its radius (16') plus the 34' by which refraction lifts the horizon.
const SunsetAlt = -0.8333

// Twilight names how dark the sky is for a given true altitude of the Sun's
// centre in degrees. Day lasts until sunset, then civil, nautical and
// astronomical twilight end with the centre 6°, 12° and 18° below the horizon.
func Twilight(sunAlt float64) string {
	switch {
	case sunAlt >= SunsetAlt:
		return "day"
	case sunAlt >= -6:
		return "civil twilight"
	case sunAlt >= -12:
		return "nautical twilight"
	case sunAlt >= -18:
		return "astronomical twilight"
	}
	return "night"
}

// SunHorizontal returns the altitude and azimuth in degrees of the Sun's
// centre for an observer at site at the UT Julian Date jd. No refraction is
// applied.
func SunHorizontal(jd float64, site Site) (alt, az float64) {
	ra, dec := Sun(jd)
	return Horizontal(ra, dec, LST(jd, site.Lon), site.Lat)
}

// EclipticPoint returns the right ascension and declination in degrees, on the
// mean equator and equinox of the date given by jd, of the point of the
// ecliptic at ecliptic longitude lon (degrees, measured from the equinox of
// date). The ecliptic is the path the Sun keeps to, and the planets and the
// Moon stay within a few degrees of it.
func EclipticPoint(lon, jd float64) (ra, dec float64) {
	t := (jd - 2451545.0) / 36525
	eps := (23.4392911 - 0.0130042*t) * rad
	return equatorial(lon*rad, 0, eps)
}
