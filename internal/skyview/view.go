package skyview

import "math"

const (
	minFOV = 8.0   // degrees across the widget, fully zoomed in
	maxFOV = 160.0 // degrees across the widget, fully zoomed out
	minAlt = -20.0 // lowest the view can be tilted, to see ground below the horizon
	maxAlt = 90.0  // straight up
)

// View is where the observer is looking: a direction and how wide a slice of
// sky fits across the widget.
type View struct {
	Az  float64 // degrees from north through east, [0, 360)
	Alt float64 // degrees above the horizon
	FOV float64 // horizontal field of view in degrees
}

// DefaultView faces south, tilted up enough to put the horizon near the
// bottom of the window.
func DefaultView() View { return View{Az: 180, Alt: 22, FOV: 100} }

// Clamped returns v with every field in its allowed range.
func (v View) Clamped() View {
	v.Az = math.Mod(v.Az, 360)
	if v.Az < 0 {
		v.Az += 360
	}
	v.Alt = math.Max(minAlt, math.Min(maxAlt, v.Alt))
	v.FOV = math.Max(minFOV, math.Min(maxFOV, v.FOV))
	return v
}

var compassNames = [16]string{
	"N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE",
	"S", "SSW", "SW", "WSW", "W", "WNW", "NW", "NNW",
}

// CompassName returns the 16-point compass name nearest an azimuth.
func CompassName(az float64) string {
	i := int(math.Floor(math.Mod(az, 360)/22.5+0.5)) % 16
	if i < 0 {
		i += 16
	}
	return compassNames[i]
}

// projection maps directions to a pixel grid with a stereographic projection
// centred on the view direction. Stereographic keeps shapes undistorted
// and copes with the very wide fields of view a planetarium needs.
type projection struct {
	cx, cy, scale float64 // pixel centre, and pixels per unit of projected distance

	// Orthonormal frame in world coordinates (east, north, up).
	fwd, right, up [3]float64
	// sinAlt, cosAlt of the view centre, used for the horizon.
	sinAlt, cosAlt float64
}

func newProjection(v View, width, height float64) projection {
	const rad = math.Pi / 180
	a0, h0 := v.Az*rad, v.Alt*rad
	p := projection{
		cx: width / 2, cy: height / 2,
		fwd:    [3]float64{math.Cos(h0) * math.Sin(a0), math.Cos(h0) * math.Cos(a0), math.Sin(h0)},
		right:  [3]float64{math.Cos(a0), -math.Sin(a0), 0},
		up:     [3]float64{-math.Sin(h0) * math.Sin(a0), -math.Sin(h0) * math.Cos(a0), math.Cos(h0)},
		sinAlt: math.Sin(h0), cosAlt: math.Cos(h0),
	}
	// Half the width spans FOV/2 from the centre; stereographic r = 2 tan(θ/2).
	p.scale = width / 2 / (2 * math.Tan(v.FOV*rad/4))
	return p
}

// direction returns the unit vector (east, north, up) for an altitude and
// azimuth in degrees.
func direction(alt, az float64) [3]float64 {
	const rad = math.Pi / 180
	ca := math.Cos(alt * rad)
	return [3]float64{ca * math.Sin(az*rad), ca * math.Cos(az*rad), math.Sin(alt * rad)}
}

// project returns the pixel position of a unit vector. ok is false for
// directions too far behind the viewer to be drawn.
func (p *projection) project(v [3]float64) (x, y float64, ok bool) {
	z := v[0]*p.fwd[0] + v[1]*p.fwd[1] + v[2]*p.fwd[2]
	if z < -0.95 {
		return 0, 0, false
	}
	k := 2 / (1 + z)
	px := v[0]*p.right[0] + v[1]*p.right[1] + v[2]*p.right[2]
	py := v[0]*p.up[0] + v[1]*p.up[1] + v[2]*p.up[2]
	return p.cx + p.scale*k*px, p.cy - p.scale*k*py, true
}

// horizonTerm returns a value whose sign says whether the pixel looks at sky
// (positive) or ground (negative) and whose magnitude is about 4/scale times
// the pixel distance from the horizon line when that is small.
func (p *projection) horizonTerm(px, py float64) float64 {
	x := (px - p.cx) / p.scale
	y := (p.cy - py) / p.scale
	return 4*p.cosAlt*y + p.sinAlt*(4-x*x-y*y)
}
