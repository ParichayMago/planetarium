package skyview

import (
	"fmt"
	"image"
	"math"

	"planetarium/internal/astro"
)

const (
	// moonMinRadius is the radius in logical pixels the Moon is drawn at in a
	// wide view, where its true half-degree would be too small to show a phase.
	moonMinRadius = 12
	// moonLimb is how far from the Moon towards the Sun, in degrees, to look
	// to find which way its lit edge faces on screen.
	moonLimb = 0.5
)

// moonRadiusDeg is the Moon's angular radius at its current distance.
func (s *Sky) moonRadiusDeg() float64 {
	return astro.MoonRadius(s.moonDist)
}

// moonDisc says where the Moon is on screen: its centre and radius in pixels,
// and the unit screen direction (y down) of the point of its rim nearest the
// Sun, which is the middle of the lit edge.
type moonDisc struct {
	x, y, rad float64
	dx, dy    float64
}

// moonOnScreen places the Moon in the projection p. minRad is the smallest
// radius to draw it at, in p's pixels. The second result is false when the
// Moon is below the horizon or out of the projection.
func (s *Sky) moonOnScreen(p *projection, minRad float64) (moonDisc, bool) {
	if s.moonApp <= -s.moonRadiusDeg() {
		return moonDisc{}, false
	}
	x, y, ok := p.project(s.moonDir)
	if !ok {
		return moonDisc{}, false
	}
	d := moonDisc{x: x, y: y, rad: minRad, dy: -1}

	// Step a little along the great circle from the Moon towards the Sun.
	m, sun := s.moonDir, s.sunDir
	dot := m[0]*sun[0] + m[1]*sun[1] + m[2]*sun[2]
	var t [3]float64
	for i := range t {
		t[i] = sun[i] - dot*m[i]
	}
	if n := math.Hypot(math.Hypot(t[0], t[1]), t[2]); n > 1e-9 {
		a := moonLimb * math.Pi / 180
		var q [3]float64
		for i := range q {
			q[i] = m[i]*math.Cos(a) + t[i]/n*math.Sin(a)
		}
		if x2, y2, ok := p.project(q); ok {
			if l := math.Hypot(x2-x, y2-y); l > 1e-9 {
				d.dx, d.dy = (x2-x)/l, (y2-y)/l
				trueRad := s.moonRadiusDeg() * l / moonLimb
				d.rad = math.Max(minRad, trueRad)
				d.y += pinTop(d.rad, trueRad, s.moonApp)
			}
		}
	}
	return d, true
}

// drawMoon paints the Moon as a lit sphere seen with the Sun at phase angle
// phase (degrees; 0 is full, 180 new), its lit edge towards (dx, dy). The dark
// part is left faintly visible as earthshine when the sky is dark enough for
// that to show; day is the daylight measure from daylight(). above gives how
// much of a pixel is above the horizon, so that a setting Moon is cut off by it.
func drawMoon(img *image.RGBA, m moonDisc, phase, day float64, above func(x, y float64) float64) {
	sinI, cosI := math.Sincos(phase * math.Pi / 180)
	earth := 0.3 * (1 - day)
	reach := m.rad + 1.5
	x0, x1 := int(math.Floor(m.x-reach)), int(math.Ceil(m.x+reach))
	y0, y1 := int(math.Floor(m.y-reach)), int(math.Ceil(m.y+reach))
	b := img.Bounds()
	for y := max(y0, b.Min.Y); y <= min(y1, b.Max.Y-1); y++ {
		for x := max(x0, b.Min.X); x <= min(x1, b.Max.X-1); x++ {
			ox, oy := float64(x)+0.5-m.x, float64(y)+0.5-m.y
			cov := math.Min(1, m.rad+0.5-math.Hypot(ox, oy))
			if cov <= 0 {
				continue
			}
			cov *= above(float64(x)+0.5, float64(y)+0.5)
			if cov <= 0 {
				continue
			}
			// u runs towards the lit edge, v across it; both in radii.
			u := (ox*m.dx + oy*m.dy) / m.rad
			v := (-ox*m.dy + oy*m.dx) / m.rad
			r2 := math.Min(1, u*u+v*v)
			z := math.Sqrt(1 - r2)
			nl := u*sinI + z*cosI // how directly the Sun shines on this spot
			light := smoothstep(-0.03, 0.10, nl) * (0.7 + 0.3*clamp01(nl))
			alpha := (earth + (1-earth)*light) * cov
			i := y*img.Stride + 4*x
			for c := 0; c < 3; c++ {
				surface := lerp(earthshine[c], moonSurface[c], light)
				old := float64(img.Pix[i+c])
				img.Pix[i+c] = uint8(old + (surface-old)*alpha)
			}
		}
	}
}

// moonCaption says how much of the Moon is lit and where it is.
func moonCaption(alt, lit float64, waxing bool) string {
	where := fmt.Sprintf("%.1f° above the horizon", alt)
	if alt < 0 {
		where = fmt.Sprintf("%.1f° below the horizon", -alt)
	}
	return fmt.Sprintf("Moon %.0f%% lit, %s, %s", lit*100, astro.MoonPhaseName(lit, waxing), where)
}

// MoonAltitude returns the altitude of the Moon's centre in degrees at the
// displayed time and place, as seen from the ground (allowing for parallax).
func (s *Sky) MoonAltitude() float64 { return s.moonAlt }

// MoonLit returns the fraction of the Moon's disc that is lit, and whether it
// is waxing.
func (s *Sky) MoonLit() (lit float64, waxing bool) { return s.moonLit, s.moonWaxing }
