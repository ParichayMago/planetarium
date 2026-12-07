package skyview

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

// fieldColours are the colours of the field circles, widest first: none is
// the violet of the Messier objects.
var fieldColours = [MaxFields][3]float64{{0xb8, 0xf0, 0x80}, {0x70, 0xd8, 0xff}, {0xff, 0xb8, 0x70}, {0xf0, 0xe8, 0x70}}

const (
	fieldAlpha = 0.9
	// DefaultFieldDiameter is the width in degrees of the field circle at the
	// start.
	DefaultFieldDiameter = 1.0
	// MaxFields is how many field circles can be drawn at once.
	MaxFields = 4
	// MinFieldDiameter and MaxFieldDiameter bound the diameter in degrees.
	MinFieldDiameter = 0.05
	MaxFieldDiameter = 30.0
	// fieldCirclePoints is how many points a circle on the sky is drawn through.
	fieldCirclePoints = 96
)

// SetField turns the field circles on or off and redraws. Each is a true-scale
// circle on the sky, as an eyepiece, a finder or a camera would show, and they
// share one centre: the selected object, or the middle of the view when nothing
// with a place is selected.
func (s *Sky) SetField(on bool) {
	s.showField = on
	s.Refresh()
}

// Field reports whether the field circles are shown.
func (s *Sky) Field() bool { return s.showField }

// SetFieldDiameters sets the diameters in degrees of the field circles, each
// held within MinFieldDiameter and MaxFieldDiameter, and redraws. Repeats are
// dropped and only the first MaxFields of the rest, widest first, are kept. With
// none it goes back to the default.
func (s *Sky) SetFieldDiameters(degs ...float64) {
	var ds []float64
	for _, d := range degs {
		d = math.Max(MinFieldDiameter, math.Min(MaxFieldDiameter, d))
		if !slices.Contains(ds, d) {
			ds = append(ds, d)
		}
	}
	slices.SortFunc(ds, func(a, b float64) int { return cmp.Compare(b, a) })
	s.fieldDegs = ds[:min(len(ds), MaxFields)]
	s.Refresh()
}

// FieldDiameters are the diameters of the field circles in degrees, widest
// first.
func (s *Sky) FieldDiameters() []float64 {
	if len(s.fieldDegs) == 0 {
		return []float64{DefaultFieldDiameter}
	}
	return slices.Clone(s.fieldDegs)
}

// FrameField puts the middle of the field circle in the middle of the window
// and zooms so that the widest circle fits with some margin, and so does the
// whole of the selected object if it is a Messier object with a known size, and
// its guide star if it has one, so that the hop can be seen.
func (s *Sky) FrameField() {
	c := s.fieldCentre()
	diameter := s.FieldDiameters()[0]
	if _, long, ok := s.messierExtent(); ok {
		diameter = math.Max(diameter, long)
	}
	if g, ok := s.selectedGuide(); ok {
		diameter = math.Max(diameter, 2*g.sep)
	}
	v := s.view
	v.Az = math.Atan2(c[0], c[1]) * 180 / math.Pi
	v.Alt = math.Asin(math.Max(-1, math.Min(1, c[2]))) * 180 / math.Pi
	if c[2] < 0 {
		v.Alt = DefaultView().Alt
	}
	v.FOV = s.fovToHold(diameter / 2 * math.Pi / 180)
	s.SetView(v)
}

// ParseFieldDiameters reads the diameters in degrees of up to MaxFields field
// circles as a person types them, separated by commas, semicolons or spaces:
// "1", "5, 1", "5° 1°" or "2 deg, 0.5 deg". They come back widest first.
func ParseFieldDiameters(text string) ([]float64, error) {
	t := text
	for _, unit := range []string{"degrees", "degree", "deg", "°"} {
		t = strings.ReplaceAll(t, unit, " ")
	}
	var ds []float64
	for _, f := range strings.FieldsFunc(t, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%q is not a number of degrees; type the widths of the fields, e.g. 1 or 5, 1", f)
		}
		if v < MinFieldDiameter || v > MaxFieldDiameter {
			return nil, fmt.Errorf("a field circle can be from %g° to %g° across, not %s", MinFieldDiameter, MaxFieldDiameter, degrees(v))
		}
		if !slices.Contains(ds, v) {
			ds = append(ds, v)
		}
	}
	if len(ds) == 0 {
		return nil, fmt.Errorf("type the width in degrees of the field circle, e.g. 1, or of two, e.g. 5, 1")
	}
	if len(ds) > MaxFields {
		return nil, fmt.Errorf("at most %d field circles at once, not %d", MaxFields, len(ds))
	}
	slices.SortFunc(ds, func(a, b float64) int { return cmp.Compare(b, a) })
	return ds, nil
}

// selectedDirection is the unit vector to the selected star, planet, Messier
// object, the Sun or the Moon as it appears, even when it is below the horizon.
func (s *Sky) selectedDirection() ([3]float64, bool) {
	switch s.selected.kind {
	case selStar:
		jd := astro.JulianDate(s.when)
		alt, az, _ := starAltAz(s.stars[s.selected.star], jd, astro.LST(jd, s.site.Lon), s.site.Lat)
		return direction(alt, az), true
	case selSun:
		return s.sunDir, true
	case selMoon:
		return s.moonDir, true
	case selPlanet:
		return s.planets[s.selected.planet].dir, true
	case selMessier:
		if i := s.selected.messier; i >= 0 && i < len(s.messierPos) {
			return s.messierPos[i].dir, true
		}
	}
	return [3]float64{}, false
}

// FieldCentreName says what the field circle is centred on: the selected
// object, or the middle of the view.
func (s *Sky) FieldCentreName() string {
	if _, ok := s.selectedDirection(); ok {
		return s.Selected()
	}
	return "the middle of the view"
}

// fieldCentre is where the field circle is centred.
func (s *Sky) fieldCentre() [3]float64 {
	if d, ok := s.selectedDirection(); ok {
		return d
	}
	return direction(s.view.Alt, s.view.Az)
}

// messierExtent is the selected Messier object's longest and shortest sides
// in degrees, when one is selected and its size is known.
func (s *Sky) messierExtent() (short, long float64, ok bool) {
	i := s.selected.messier
	if s.selected.kind != selMessier || i < 0 || i >= len(s.messier) {
		return 0, 0, false
	}
	major, minor, ok := s.messier[i].Extent()
	return minor / 60, major / 60, ok
}

// circleOnSky is the closed line of directions at angular radius radiusDeg
// round the direction c.
func circleOnSky(c [3]float64, radiusDeg float64) [][3]float64 {
	// Two directions at right angles to c and each other.
	ref := [3]float64{0, 0, 1}
	if math.Abs(c[2]) > 0.99 {
		ref = [3]float64{0, 1, 0}
	}
	u := cross(c, ref)
	u = scale3(u, 1/math.Sqrt(dot3(u, u)))
	v := cross(c, u)
	rad := radiusDeg * math.Pi / 180
	line := make([][3]float64, 0, fieldCirclePoints+1)
	for k := 0; k <= fieldCirclePoints; k++ {
		th := 2 * math.Pi * float64(k) / fieldCirclePoints
		var d [3]float64
		for i := range d {
			d[i] = math.Cos(rad)*c[i] + math.Sin(rad)*(math.Cos(th)*u[i]+math.Sin(th)*v[i])
		}
		line = append(line, d)
	}
	return line
}

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func scale3(a [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] * k, a[1] * k, a[2] * k}
}

// fieldCircle is a circle drawn to scale on the sky, with its colour and name.
// Besides the field circle there is the longest side of the selected Messier
// object, drawn as a circle because the catalogue gives its size but not which
// way it lies.
type fieldCircle struct {
	line   [][3]float64
	colour [3]float64
	text   string
}

// fieldCircles are the circles to draw now.
func (s *Sky) fieldCircles() []fieldCircle {
	if !s.showField {
		return nil
	}
	c := s.fieldCentre()
	var out []fieldCircle
	for i, d := range s.FieldDiameters() {
		out = append(out, fieldCircle{circleOnSky(c, d/2), fieldColours[i], fmt.Sprintf("%s field", degrees(d))})
	}
	if _, long, ok := s.messierExtent(); ok {
		m := s.messier[s.selected.messier]
		major, _, _ := m.Extent()
		out = append(out, fieldCircle{circleOnSky(c, long/2), messierColour, fmt.Sprintf("%s, %s long", m.ID(), arcminutes(major))})
	}
	return out
}

// degrees writes an angle in degrees without trailing zeros, e.g. "1°".
func degrees(d float64) string { return fmt.Sprintf("%.3g°", d) }

// arcminutes writes an angle given in arcminutes, e.g. "190′".
func arcminutes(m float64) string { return fmt.Sprintf("%.3g′", m) }

// fieldLabelObjects names each circle beside its top, where there is room.
func (r *renderer) fieldLabelObjects(p *projection, pl *placer) []fyne.CanvasObject {
	var objs []fyne.CanvasObject
	for _, c := range r.sky.fieldCircles() {
		// The topmost point of the circle in the window.
		tx, ty, found := 0.0, math.Inf(1), false
		for _, d := range c.line {
			if d[2] < 0 {
				continue
			}
			x, y, ok := p.project(d)
			if ok && y < ty && x > 0 && x < pl.w && y > 0 {
				tx, ty, found = x, y, true
			}
		}
		if !found {
			continue
		}
		col := color.NRGBA{R: uint8(c.colour[0]), G: uint8(c.colour[1]), B: uint8(c.colour[2]), A: 0xff}
		txt := canvas.NewText(c.text, col)
		txt.TextSize = 12
		ms := txt.MinSize()
		x, y, ok := pl.beside(tx, ty, ms, 4)
		if !ok {
			continue
		}
		txt.Move(fyne.NewPos(float32(x), float32(y)))
		pl.add(txt)
		objs = append(objs, txt)
	}
	return objs
}
