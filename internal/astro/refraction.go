package astro

import "math"

// SunRadius is the Sun's mean angular radius in degrees.
const SunRadius = 16.0 / 60

// Refraction returns how much the atmosphere lifts something at true
// (geometric) altitude h, in degrees, for standard pressure and temperature
// (Saemundsson's formula, as given by Meeus). Near the horizon it is about
// 0.57°, so the Sun's upper edge seems to touch the horizon while it is
// really about that far below. Below -1° the lift fades to nothing by -2°:
// the formula stops being meaningful there, and nothing that low is seen.
func Refraction(h float64) float64 {
	if h <= -2 {
		return 0
	}
	arcmin := 1.02/math.Tan((h+10.3/(h+5.11))*rad) + 0.0019279
	r := math.Max(0, arcmin) / 60
	if h < -1 {
		r *= h + 2
	}
	return r
}

// Apparent returns the altitude at which something at true altitude h is
// seen, in degrees.
func Apparent(h float64) float64 { return h + Refraction(h) }

// ApparentCentre returns the apparent altitude of the centre of a disc of
// angular radius radius whose true centre is at altitude h. Refraction lifts
// the bottom of a disc near the horizon more than its top, flattening it; the
// disc is drawn round, with its upper edge where that edge really appears, as
// that is the edge that sunrise, sunset, moonrise and moonset are timed by.
func ApparentCentre(h, radius float64) float64 { return Apparent(h+radius) - radius }
