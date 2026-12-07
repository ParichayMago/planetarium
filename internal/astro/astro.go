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
