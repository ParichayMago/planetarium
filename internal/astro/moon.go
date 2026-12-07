package astro

import "math"

// deltaT is TT minus UT in seconds, about its value in 2026. The Moon moves
// half a degree an hour, so being a few seconds out matters far less than
// ignoring it (a minute is 0.01°).
const deltaT = 69.2

const (
	earthRadiusKm = 6378.14
	sunDistanceKm = 149597870.7
)

// moonTerm is one periodic term of the Moon's position: multiples of the
// arguments D, M, M' and F, and the coefficients for longitude and distance
// (millionths of a degree, and metres) or, in latTerms, latitude.
type moonTerm struct {
	d, m, mp, f int
	coef, dist  float64
}

// Meeus, Astronomical Algorithms, 2nd ed., table 47.A (the larger terms).
var lonTerms = []moonTerm{
	{0, 0, 1, 0, 6288774, -20905355},
	{2, 0, -1, 0, 1274027, -3699111},
	{2, 0, 0, 0, 658314, -2955968},
	{0, 0, 2, 0, 213618, -569925},
	{0, 1, 0, 0, -185116, 48888},
	{0, 0, 0, 2, -114332, -3149},
	{2, 0, -2, 0, 58793, 246158},
	{2, -1, -1, 0, 57066, -152138},
	{2, 0, 1, 0, 53322, -170733},
	{2, -1, 0, 0, 45758, -204586},
	{0, 1, -1, 0, -40923, -129620},
	{1, 0, 0, 0, -34720, 108743},
	{0, 1, 1, 0, -30383, 104755},
	{2, 0, 0, -2, 15327, 10321},
	{0, 0, 1, 2, -12528, 0},
	{0, 0, 1, -2, 10980, 79661},
	{4, 0, -1, 0, 10675, -34782},
	{0, 0, 3, 0, 10034, -23210},
	{4, 0, -2, 0, 8548, -21636},
	{2, 1, -1, 0, -7888, 24208},
	{2, 1, 0, 0, -6766, 30824},
	{1, 0, -1, 0, -5163, -8379},
	{1, 1, 0, 0, 4987, -16675},
	{2, -1, 1, 0, 4036, -12831},
	{2, 0, 2, 0, 3994, -10445},
	{4, 0, 0, 0, 3861, -11650},
	{2, 0, -3, 0, 3665, 14403},
	{0, 1, -2, 0, -2689, -7003},
	{2, 0, -1, 2, -2602, 0},
	{2, -1, -2, 0, 2390, 10056},
	{1, 0, 1, 0, -2348, 6322},
	{2, -2, 0, 0, 2236, -9884},
}

// Meeus table 47.B (the larger terms); the dist field is unused.
var latTerms = []moonTerm{
	{0, 0, 0, 1, 5128122, 0},
	{0, 0, 1, 1, 280602, 0},
	{0, 0, 1, -1, 277693, 0},
	{2, 0, 0, -1, 173237, 0},
	{2, 0, -1, 1, 55413, 0},
	{2, 0, -1, -1, 46271, 0},
	{2, 0, 0, 1, 32573, 0},
	{0, 0, 2, 1, 17198, 0},
	{2, 0, 1, -1, 9266, 0},
	{0, 0, 2, -1, 8822, 0},
	{2, -1, 0, -1, 8216, 0},
	{2, 0, -2, -1, 4324, 0},
	{2, 0, 1, 1, 4200, 0},
	{2, 1, 0, -1, -3359, 0},
	{2, -1, -1, 1, 2463, 0},
	{2, -1, 0, 1, 2211, 0},
	{2, -1, -1, -1, 2065, 0},
	{0, 1, -1, -1, -1870, 0},
	{4, 0, -1, -1, 1828, 0},
	{0, 1, 0, 1, -1794, 0},
	{0, 0, 0, 3, -1749, 0},
	{0, 1, -1, 1, -1565, 0},
	{1, 0, 0, 1, -1491, 0},
	{0, 1, 1, 1, -1475, 0},
	{0, 1, 1, -1, -1410, 0},
	{0, 1, 0, -1, -1344, 0},
	{1, 0, 0, -1, -1335, 0},
	{0, 0, 3, 1, 1107, 0},
	{4, 0, 0, -1, 1021, 0},
	{4, 0, -1, 1, 833, 0},
}

// moonArgs returns the Moon's mean longitude and the arguments D, M, M' and F
// in degrees, and the eccentricity factor E, at t Julian centuries from J2000.
func moonArgs(t float64) (l, d, m, mp, f, e float64) {
	l = 218.3164477 + 481267.88123421*t - 0.0015786*t*t + t*t*t/538841 - t*t*t*t/65194000
	d = 297.8501921 + 445267.1114034*t - 0.0018819*t*t + t*t*t/545868 - t*t*t*t/113065000
	m = 357.5291092 + 35999.0502909*t - 0.0001536*t*t + t*t*t/24490000
	mp = 134.9633964 + 477198.8675055*t + 0.0087414*t*t + t*t*t/69699 - t*t*t*t/14712000
	f = 93.2720950 + 483202.0175233*t - 0.0036539*t*t - t*t*t/3526000 + t*t*t*t/863310000
	e = 1 - 0.002516*t - 0.0000074*t*t
	return
}

// moonEcliptic returns the Moon's geocentric ecliptic longitude (apparent, on
// the true equinox of date) and latitude in degrees and its distance in km at
// jde, a Julian Date in dynamical time. It is good to roughly 0.01°.
func moonEcliptic(jde float64) (lon, lat, dist float64) {
	t := (jde - 2451545.0) / 36525
	l, d, m, mp, f, e := moonArgs(t)
	var sl, sr, sb float64
	sum := func(terms []moonTerm, trig func(float64) float64) (a, r float64) {
		for _, k := range terms {
			arg := (float64(k.d)*d + float64(k.m)*m + float64(k.mp)*mp + float64(k.f)*f) * rad
			w := 1.0
			switch k.m {
			case 1, -1:
				w = e
			case 2, -2:
				w = e * e
			}
			a += k.coef * w * trig(arg)
			r += k.dist * w * math.Cos(arg)
		}
		return
	}
	sl, sr = sum(lonTerms, math.Sin)
	sb, _ = sum(latTerms, math.Sin)

	a1 := (119.75 + 131.849*t) * rad
	a2 := (53.09 + 479264.290*t) * rad
	a3 := (313.45 + 481266.484*t) * rad
	sl += 3958*math.Sin(a1) + 1962*math.Sin((l-f)*rad) + 318*math.Sin(a2)
	sb += -2235*math.Sin(l*rad) + 382*math.Sin(a3) + 175*math.Sin(a1-f*rad) +
		175*math.Sin(a1+f*rad) + 127*math.Sin((l-mp)*rad) - 115*math.Sin((l+mp)*rad)

	omega := (125.04 - 1934.136*t) * rad
	lon = norm360(l + sl/1e6 - 0.00478*math.Sin(omega))
	lat = sb / 1e6
	dist = 385000.56 + sr/1000
	return lon, lat, dist
}

// MoonEquatorial returns the Moon's geocentric apparent right ascension and
// declination in degrees, on the true equator and equinox of date, and its
// distance in km, at the UT Julian Date jd.
func MoonEquatorial(jd float64) (ra, dec, distKm float64) {
	lon, lat, dist := moonEcliptic(jd + deltaT/86400)
	_, eps := sunApparent(jd)
	ra, dec = equatorial(lon*rad, lat*rad, eps)
	return ra, dec, dist
}

// Topocentric corrects a geocentric right ascension and declination (degrees)
// of something distKm away for the observer's parallax, for an observer at sea
// level at latitude lat with local sidereal time lst (degrees). The Moon can
// move by nearly a degree.
func Topocentric(ra, dec, distKm, lst, lat float64) (raTopo, decTopo float64) {
	sinPi := earthRadiusKm / distKm
	u := math.Atan(0.99664719 * math.Tan(lat*rad))
	rhoSin, rhoCos := 0.99664719*math.Sin(u), math.Cos(u)
	h := (lst - ra) * rad
	d := dec * rad
	dra := math.Atan2(-rhoCos*sinPi*math.Sin(h), math.Cos(d)-rhoCos*sinPi*math.Cos(h))
	decTopo = math.Atan2((math.Sin(d)-rhoSin*sinPi)*math.Cos(dra), math.Cos(d)-rhoCos*sinPi*math.Cos(h)) / rad
	return norm360(ra + dra/rad), decTopo
}

// MoonPhase returns the fraction of the Moon's disc that is lit (0 new, 1
// full), the phase angle in degrees (the Sun-Moon-Earth angle: 0 at full, 180
// at new) and whether the Moon is waxing, at the UT Julian Date jd.
func MoonPhase(jd float64) (lit, phaseAngle float64, waxing bool) {
	jde := jd + deltaT/86400
	moonLon, moonLat, dist := moonEcliptic(jde)
	sunLon, _ := sunApparent(jde)
	sunLonDeg := sunLon / rad
	// Geocentric elongation from the ecliptic coordinates (the Sun's latitude
	// is zero).
	cosPsi := math.Cos(moonLat*rad) * math.Cos((moonLon-sunLonDeg)*rad)
	psi := math.Acos(clamp(cosPsi))
	i := math.Atan2(sunDistanceKm*math.Sin(psi), dist-sunDistanceKm*cosPsi)
	return (1 + math.Cos(i)) / 2, i / rad, norm360(moonLon-sunLonDeg) < 180
}

// MoonPhaseName names the phase of the Moon from the lit fraction and
// whether it is waxing: "new moon", "waxing crescent", "first quarter",
// "waxing gibbous", "full moon" and the waning equivalents.
func MoonPhaseName(lit float64, waxing bool) string {
	way := "waning"
	quarter := "last quarter"
	if waxing {
		way, quarter = "waxing", "first quarter"
	}
	switch {
	case lit < 0.02:
		return "new moon"
	case lit > 0.98:
		return "full moon"
	case math.Abs(lit-0.5) < 0.03:
		return quarter
	case lit < 0.5:
		return way + " crescent"
	}
	return way + " gibbous"
}

// MoonHorizontal returns the altitude and azimuth in degrees of the Moon's
// centre as seen from the ground at site (so with parallax, and no
// refraction), and its distance in km, at the UT Julian Date jd.
func MoonHorizontal(jd float64, site Site) (alt, az, distKm float64) {
	lst := LST(jd, site.Lon)
	ra, dec, dist := MoonEquatorial(jd)
	ra, dec = Topocentric(ra, dec, dist, lst, site.Lat)
	alt, az = Horizontal(ra, dec, lst, site.Lat)
	return alt, az, dist
}

// MoonRadius returns the Moon's angular radius in degrees at a distance in km.
func MoonRadius(distKm float64) float64 {
	return math.Asin(moonRadiusKm/distKm) / rad
}

const moonRadiusKm = 1737.4
