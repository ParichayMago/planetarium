package skyview

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

var guideColour = [3]float64{0xff, 0x98, 0x90}

const (
	// guideMaxSep is how far in degrees a guide star may be from its object.
	guideMaxSep = 15.0
	// guideMinVisibility is how plainly the sky must let a star show for it to
	// serve as a guide.
	guideMinVisibility = 0.5
)

// guide is the star to start a star hop from, and the hop to the object.
type guide struct {
	star int        // index in the Sky's stars
	dir  [3]float64 // unit vector to it as it appears
	sep  float64    // degrees from the star to the object
	pa   float64    // position angle of the object from the star: from north through east, degrees

	// As the view draws it, up being towards the zenith, or the other way if
	// the picture is turned through 180°. angle is measured clockwise from up
	// on the screen, and seen is false where up is not defined, at the zenith.
	angle float64
	seen  bool
}

// guideFor finds the guide star for Messier object i: the closest star, within
// guideMaxSep degrees, that has a proper name, a Bayer letter or a Flamsteed
// number to find it by and that can be seen now: above the horizon, no fainter
// than the limiting magnitude or magnitude nearStarMag, and not lost in
// twilight, daylight or moonlight. ok is false when there is none.
func (s *Sky) guideFor(i int) (g guide, ok bool) {
	if i < 0 || i >= len(s.messier) || i >= len(s.messierPos) {
		return guide{}, false
	}
	m := s.messier[i]
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	maxMag := s.guideMagLimit()

	bestSep := guideMaxSep
	for k, st := range s.stars {
		if st.Mag > maxMag {
			continue
		}
		d := separation(m.Pos.RA, m.Pos.Dec, st.RA, st.Dec)
		if d >= bestSep {
			continue
		}
		if st.Proper == "" && s.designation(k) == "" {
			continue
		}
		alt, az, up := starAltAz(st, jd, lst, s.site.Lat)
		if !up {
			continue
		}
		dir := direction(alt, az)
		if s.skyVisibility(st.Mag, dir, sunLimit, ml) < guideMinVisibility {
			continue
		}
		g, bestSep = guide{star: k, dir: dir, sep: d}, d
		ok = true
	}
	if !ok {
		return guide{}, false
	}
	st := s.stars[g.star]
	g.pa = positionAngle(st.RA, st.Dec, m.Pos.RA, m.Pos.Dec)
	g.angle, g.seen = viewAngle(g.dir, s.messierPos[i].dir)
	if s.view.Inverted {
		g.angle = math.Mod(g.angle+180, 360)
	}
	return g, true
}

// positionAngle is the direction from the first point to the second on the
// sky, in degrees from north through east, [0, 360). Points are right
// ascension and declination in degrees.
func positionAngle(ra1, dec1, ra2, dec2 float64) float64 {
	const rad = math.Pi / 180
	da := (ra2 - ra1) * rad
	y := math.Sin(da) * math.Cos(dec2*rad)
	x := math.Cos(dec1*rad)*math.Sin(dec2*rad) - math.Sin(dec1*rad)*math.Cos(dec2*rad)*math.Cos(da)
	pa := math.Atan2(y, x) / rad
	return math.Mod(pa+360, 360)
}

// viewAngle is the direction from one place in the sky to another as the view
// draws them: clockwise from up, up being towards the zenith and right the way
// azimuth grows, in degrees [0, 360). ok is false at the zenith, where there is
// no up.
func viewAngle(from, to [3]float64) (angle float64, ok bool) {
	up := [3]float64{-from[2] * from[0], -from[2] * from[1], 1 - from[2]*from[2]}
	n := math.Sqrt(dot3(up, up))
	if n < 1e-6 {
		return 0, false
	}
	up = scale3(up, 1/n)
	right := cross(from, [3]float64{0, 0, 1})
	right = scale3(right, 1/math.Sqrt(dot3(right, right)))
	t := [3]float64{to[0] - dot3(to, from)*from[0], to[1] - dot3(to, from)*from[1], to[2] - dot3(to, from)*from[2]}
	a := math.Atan2(dot3(t, right), dot3(t, up)) * 180 / math.Pi
	return math.Mod(a+360, 360), true
}

var compassWords = [8]string{"north", "north-east", "east", "south-east", "south", "south-west", "west", "north-west"}

// skyDirection names the direction of a position angle, e.g. "north-east".
func skyDirection(pa float64) string {
	return compassWords[int(math.Floor(math.Mod(pa, 360)/45+0.5))%8]
}

var viewWords = [8]string{"up", "up and to the right", "to the right", "down and to the right", "down", "down and to the left", "to the left", "up and to the left"}

// viewDirection names a direction clockwise from up as the view draws it.
func viewDirection(angle float64) string {
	return viewWords[int(math.Floor(math.Mod(angle, 360)/45+0.5))%8]
}

// selectedGuide is the guide star of the selected Messier object, if one is
// selected and has one.
func (s *Sky) selectedGuide() (guide, bool) {
	if s.selected.kind != selMessier {
		return guide{}, false
	}
	return s.guideFor(s.selected.messier)
}

// guideInfo is the lines of a Messier object's card that say where to hop from.
func (s *Sky) guideInfo(i int) []string {
	g, ok := s.guideFor(i)
	if !ok {
		return []string{fmt.Sprintf("No guide star within %.0f° that the sky and the magnitude limit let you see", guideMaxSep)}
	}
	m := s.messier[i]
	lines := []string{
		fmt.Sprintf("Guide star %s (magnitude %.1f), %.1f° away", s.starLabel(g.star), s.stars[g.star].Mag, g.sep),
		fmt.Sprintf("Hop %.1f° %s: position angle %.0f°, from north through east", g.sep, skyDirection(g.pa), g.pa),
	}
	if g.seen {
		drawn := "As the view is drawn, that is "
		if s.view.Inverted {
			drawn = "As the view is drawn, turned through 180°, that is "
		}
		lines = append(lines, drawn+viewDirection(g.angle))
	}
	if s.showField {
		lines = append(lines, s.guideFieldLine(m.ID(), g.sep))
	}
	return lines
}

// guideFieldLine says which of the field circles can hold the guide star and
// the object together, with the field centred between them.
func (s *Sky) guideFieldLine(id string, sep float64) string {
	var fit, miss []string
	for _, d := range s.FieldDiameters() {
		if sep <= d {
			fit = append(fit, degrees(d))
		} else {
			miss = append(miss, degrees(d))
		}
	}
	field := func(ds []string) string {
		if len(ds) == 1 {
			return ds[0] + " field"
		}
		return strings.Join(ds, " and ") + " fields"
	}
	switch {
	case len(fit) == 0:
		return fmt.Sprintf("Guide star and %s are too far apart for the %s", id, field(miss))
	case len(miss) == 0:
		return fmt.Sprintf("Guide star and %s fit together in the %s", id, field(fit))
	}
	return fmt.Sprintf("Guide star and %s fit together in the %s, not in the %s", id, field(fit), field(miss))
}

// guideObjects rings the guide star and writes the length of the hop beside
// the middle of the line, where there is room.
func (r *renderer) guideObjects(p *projection, pl *placer) (ring fyne.CanvasObject, label *canvas.Text) {
	s := r.sky
	g, ok := s.selectedGuide()
	if !ok {
		return nil, nil
	}
	zoom := math.Pow(100/s.view.FOV, 0.25)
	if x, y, ok := p.project(g.dir); ok && onScreen(x, y, 0, r.size) {
		rad := math.Max(float64(StarRadius(s.stars[g.star].Mag))*zoom, 3)
		d := float32(2 * (rad + selectionGap - 2))
		c := canvas.NewCircle(color.Transparent)
		c.StrokeColor, c.StrokeWidth = color.NRGBA{R: uint8(guideColour[0]), G: uint8(guideColour[1]), B: uint8(guideColour[2]), A: 0xff}, 1.5
		c.Move(fyne.NewPos(float32(x)-d/2, float32(y)-d/2))
		c.Resize(fyne.NewSize(d, d))
		ring = c
	}
	mid := slerp(g.dir, s.messierPos[s.selected.messier].dir, 0.5)
	if x, y, ok := p.project(mid); ok && onScreen(x, y, 0, r.size) {
		txt := canvas.NewText(fmt.Sprintf("%.1f° %s", g.sep, skyDirection(g.pa)), color.NRGBA{R: uint8(guideColour[0]), G: uint8(guideColour[1]), B: uint8(guideColour[2]), A: 0xff})
		txt.TextSize = 12
		if bx, by, ok := pl.beside(x, y, txt.MinSize(), 5); ok {
			txt.Move(fyne.NewPos(float32(bx), float32(by)))
			pl.add(txt)
			label = txt
		}
	}
	return ring, label
}
