package astro

import "math"

// Planet is one of the seven planets other than the Earth, numbered outwards
// from the Sun.
type Planet int

const (
	Mercury Planet = iota
	Venus
	Mars
	Jupiter
	Saturn
	Uranus
	Neptune
	NumPlanets
)

var planetNames = [NumPlanets]string{"Mercury", "Venus", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune"}

func (p Planet) String() string { return planetNames[p] }

// elements are a planet's mean orbital elements at J2000 and their rates per
// Julian century: semi-major axis (AU), eccentricity, inclination, mean
// longitude, longitude of perihelion and longitude of the ascending node (all
// in degrees), referred to the mean ecliptic and equinox of J2000.
type elements struct {
	a, aDot       float64
	e, eDot       float64
	inc, incDot   float64
	l, lDot       float64
	peri, periDot float64
	node, nodeDot float64
}

// E. M. Standish, "Keplerian Elements for Approximate Positions of the Major
// Planets" (JPL), table 1, for 1800 to 2050. The Earth's are those of the
// Earth-Moon barycentre.
var (
	planetElements = [NumPlanets]elements{
		Mercury: {0.38709927, 0.00000037, 0.20563593, 0.00001906, 7.00497902, -0.00594749, 252.25032350, 149472.67411175, 77.45779628, 0.16047689, 48.33076593, -0.12534081},
		Venus:   {0.72333566, 0.00000390, 0.00677672, -0.00004107, 3.39467605, -0.00078890, 181.97909950, 58517.81538729, 131.60246718, 0.00268329, 76.67984255, -0.27769418},
		Mars:    {1.52371034, 0.00001847, 0.09339410, 0.00007882, 1.84969142, -0.00813131, -4.55343205, 19140.30268499, -23.94362959, 0.44441088, 49.55953891, -0.29257343},
		Jupiter: {5.20288700, -0.00011607, 0.04838624, -0.00013253, 1.30439695, -0.00183714, 34.39644051, 3034.74612775, 14.72847983, 0.21252668, 100.47390909, 0.20469106},
		Saturn:  {9.53667594, -0.00125060, 0.05386179, -0.00050991, 2.48599187, 0.00193609, 49.95424423, 1222.49362201, 92.59887831, -0.41897216, 113.66242448, -0.28867794},
		Uranus:  {19.18916464, -0.00196176, 0.04725744, -0.00004397, 0.77263783, -0.00242939, 313.23810451, 428.48202785, 170.95427630, 0.40805281, 74.01692503, 0.04240589},
		Neptune: {30.06992276, 0.00026291, 0.00859048, 0.00005105, 1.77004347, 0.00035372, -55.12002969, 218.45945325, 44.96476227, -0.32241464, 131.78422574, -0.00508664},
	}
	earthElements = elements{1.00000261, 0.00000562, 0.01671123, -0.00004392, -0.00001531, -0.01294668, 100.46457166, 35999.37244981, 102.93768193, 0.32327364, 0, 0}
)

// eclipticJ2000Obliquity is the mean obliquity of the ecliptic at J2000, radians.
const eclipticJ2000Obliquity = 23.43928 * rad

// vec is a position in AU in equatorial axes of J2000.
type vec [3]float64

func (a vec) sub(b vec) vec     { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) norm() float64     { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }
func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// heliocentric returns the position of a body with elements el at t Julian
// centuries from J2000, relative to the Sun, in equatorial axes of J2000.
func heliocentric(el elements, t float64) vec {
	a := el.a + el.aDot*t
	e := el.e + el.eDot*t
	inc := (el.inc + el.incDot*t) * rad
	peri := el.peri + el.periDot*t
	node := (el.node + el.nodeDot*t) * rad
	omega := peri*rad - node
	m := norm360(el.l+el.lDot*t-peri) * rad

	// Kepler's equation by Newton's method.
	bigE := m + e*math.Sin(m)
	for range 20 {
		d := (bigE - e*math.Sin(bigE) - m) / (1 - e*math.Cos(bigE))
		bigE -= d
		if math.Abs(d) < 1e-12 {
			break
		}
	}
	x := a * (math.Cos(bigE) - e)
	y := a * math.Sqrt(1-e*e) * math.Sin(bigE)

	cw, sw := math.Cos(omega), math.Sin(omega)
	cn, sn := math.Cos(node), math.Sin(node)
	ci, si := math.Cos(inc), math.Sin(inc)
	xe := (cw*cn-sw*sn*ci)*x + (-sw*cn-cw*sn*ci)*y
	ye := (cw*sn+sw*cn*ci)*x + (-sw*sn+cw*cn*ci)*y
	ze := (sw*si)*x + (cw*si)*y

	ce, se := math.Cos(eclipticJ2000Obliquity), math.Sin(eclipticJ2000Obliquity)
	return vec{xe, ce*ye - se*ze, se*ye + ce*ze}
}

// lightDaysPerAU is how long light takes to cross an AU, in days.
const lightDaysPerAU = 0.0057755183

// PlanetState is where a planet is and how it looks from the Earth.
type PlanetState struct {
	RA, Dec   float64 // geocentric, on the mean equator and equinox of date, degrees
	Distance  float64 // from the Earth, AU
	SunDist   float64 // from the Sun, AU
	Magnitude float64 // visual
	Phase     float64 // phase angle, degrees: 0 full, 180 new
}

// PlanetPosition returns where planet p appears from the Earth at the UT
// Julian Date jd: right ascension and declination of date, to a few arcminutes
// at worst between 1800 and 2050, and its distance and brightness. It allows
// for the time light takes to arrive but not for aberration (up to 0.006°) or
// nutation (up to 0.005°).
func PlanetPosition(p Planet, jd float64) PlanetState {
	t := (jd + deltaT/86400 - 2451545.0) / 36525
	earth := heliocentric(earthElements, t)

	var pos, geo vec
	for range 3 {
		tau := geo.norm() * lightDaysPerAU / 36525 // in centuries
		pos = heliocentric(planetElements[p], t-tau)
		geo = pos.sub(earth)
	}
	dist := geo.norm()
	r, bigR := pos.norm(), earth.norm()

	ra := norm360(math.Atan2(geo[1], geo[0]) / rad)
	dec := math.Asin(clamp(geo[2]/dist)) / rad
	ra, dec = Precess(ra, dec, jd)

	cosI := clamp((r*r + dist*dist - bigR*bigR) / (2 * r * dist))
	phase := math.Acos(cosI) / rad
	return PlanetState{RA: ra, Dec: dec, Distance: dist, SunDist: r, Magnitude: planetMagnitude(p, r, dist, phase, geo), Phase: phase}
}

// planetMagnitude is the visual magnitude from the formulas of the
// Astronomical Almanac (as given by Meeus, chapter 41). geo is the direction
// from the Earth, in equatorial axes of J2000, which gives the tilt of
// Saturn's rings.
func planetMagnitude(p Planet, r, dist, i float64, geo vec) float64 {
	m := 5 * math.Log10(r*dist)
	switch p {
	case Mercury:
		m += -0.42 + 0.0380*i - 0.000273*i*i + 0.000002*i*i*i
	case Venus:
		m += -4.40 + 0.0009*i + 0.000239*i*i - 0.00000065*i*i*i
	case Mars:
		m += -1.52 + 0.016*i
	case Jupiter:
		m += -9.40 + 0.005*i
	case Saturn:
		// The rings: brighter the more open they are to us. The pole of
		// Saturn is at RA 40.589°, Dec 83.537° (J2000).
		const poleRA, poleDec = 40.589 * rad, 83.537 * rad
		pole := vec{math.Cos(poleDec) * math.Cos(poleRA), math.Cos(poleDec) * math.Sin(poleRA), math.Sin(poleDec)}
		sinB := math.Abs(pole.dot(geo)) / geo.norm()
		m += -8.88 - 2.60*sinB + 1.25*sinB*sinB
	case Uranus:
		m += -7.19
	case Neptune:
		m += -6.87
	}
	return m
}

// PlanetHorizontal returns the altitude and azimuth in degrees of planet p for
// an observer at site at the UT Julian Date jd, without refraction.
func PlanetHorizontal(st PlanetState, jd float64, site Site) (alt, az float64) {
	return Horizontal(st.RA, st.Dec, LST(jd, site.Lon), site.Lat)
}
