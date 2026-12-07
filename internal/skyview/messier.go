package skyview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

var messierColour = [3]float64{0xe6, 0xa0, 0xf2}

const (
	// messierMarkRadius is the radius in logical pixels of a Messier object's
	// marker at the default zoom. The markers show where things are; they are
	// not drawn to the size of the objects.
	messierMarkRadius = 5.0
	// messierMarkMag caps the magnitude a marker fades with, so that a marker
	// shows whenever the sky is dark enough for a third magnitude star, however
	// faint the object itself.
	messierMarkMag = 3.0
	// messierNameBonus is how much fainter than the star names a Messier
	// object's number is written.
	messierNameBonus = 2.0
	// nearStarMag is the faintest star a card gives as a guide to the object,
	// or the limiting magnitude if that is brighter.
	nearStarMag = 5.0
)

// messierState is a Messier object as it is at the displayed time and place.
type messierState struct {
	dir [3]float64 // unit vector to it as it appears, refracted (east, north, up)
	alt float64    // apparent altitude, degrees
	az  float64    // azimuth from north through east, degrees
	up  bool       // above the horizon, give or take horizonSlack
}

// SetMessier gives the sky the Messier objects to mark and to find.
func (s *Sky) SetMessier(objs []catalog.Messier) {
	s.messier = objs
	jd := astro.JulianDate(s.when)
	s.placeMessier(jd, astro.LST(jd, s.site.Lon))
	s.Refresh()
}

// SetMessierMarks turns the markers and numbers of the Messier objects on or
// off and redraws.
func (s *Sky) SetMessierMarks(on bool) {
	s.showMessier = on
	s.Refresh()
}

// MessierMarks reports whether the Messier objects are marked.
func (s *Sky) MessierMarks() bool { return s.showMessier }

func (s *Sky) placeMessier(jd, lst float64) {
	s.messierPos = s.messierPos[:0]
	for _, m := range s.messier {
		alt, az, up := skyAltAz(m.Pos.RA, m.Pos.Dec, jd, lst, s.site.Lat)
		s.messierPos = append(s.messierPos, messierState{dir: direction(alt, az), alt: alt, az: az, up: up})
	}
}

// messierVisibility is how plainly the marker of object i shows now.
func (s *Sky) messierVisibility(i int, sunLimit float64, ml *moonlight) float64 {
	m := s.messierPos[i]
	if !m.up {
		return 0
	}
	return s.skyVisibility(math.Min(s.messier[i].Mag, messierMarkMag), m.dir, sunLimit, ml)
}

// messierOnScreen places the marker of object i in the projection p.
func (s *Sky) messierOnScreen(p *projection, i int, zoom float64) (x, y, rad float64, ok bool) {
	if i < 0 || i >= len(s.messierPos) || !s.messierPos[i].up {
		return 0, 0, 0, false
	}
	x, y, ok = p.project(s.messierPos[i].dir)
	return x, y, messierMarkRadius * zoom, ok
}

// drawMessier draws a marker at each Messier object that is above the horizon:
// an ellipse for a galaxy, a circle and cross for a globular cluster, a dashed
// circle for an open cluster, a square for a nebula and a diamond for the rest.
func (s *Sky) drawMessier(img *image.RGBA, p *projection, ml *moonlight, zoom, pxPerLogical float64) {
	if !s.showMessier {
		return
	}
	sunLimit := frame(s.sunAlt).starLimit
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	for i, m := range s.messier {
		fade := s.messierVisibility(i, sunLimit, ml)
		if fade <= 0 {
			continue
		}
		x, y, rad, ok := s.messierOnScreen(p, i, zoom*pxPerLogical)
		if !ok || x < -rad-4 || y < -rad-4 || x > w+rad+4 || y > h+rad+4 {
			continue
		}
		drawGlyph(img, m.Type, x, y, rad, 0.85*fade, messierColour)
	}
}

// drawGlyph draws the outline of a Messier object's marker, one pixel and a bit
// wide, blended over what is there.
func drawGlyph(img *image.RGBA, typ string, cx, cy, rad, strength float64, col [3]float64) {
	reach := rad*1.5 + 2
	b := img.Bounds()
	for y := max(int(math.Floor(cy-reach)), b.Min.Y); y <= min(int(math.Ceil(cy+reach)), b.Max.Y-1); y++ {
		for x := max(int(math.Floor(cx-reach)), b.Min.X); x <= min(int(math.Ceil(cx+reach)), b.Max.X-1); x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			cov := clamp01(1.25-glyphDistance(typ, dx, dy, rad)) * strength
			if cov <= 0 {
				continue
			}
			i := y*img.Stride + 4*x
			for c := 0; c < 3; c++ {
				old := float64(img.Pix[i+c])
				img.Pix[i+c] = uint8(old + (col[c]-old)*cov)
			}
		}
	}
}

// glyphDistance is how far, in pixels, (dx, dy) from the centre is from the
// line of the glyph for an object of the given type and size.
func glyphDistance(typ string, dx, dy, rad float64) float64 {
	switch typ {
	case "s", "e", "i":
		a, b := rad*1.5, rad*0.75
		return math.Abs(math.Hypot(dx/a, dy/b)-1) * b
	case "gc":
		d := math.Abs(math.Hypot(dx, dy) - rad)
		if math.Abs(dx) <= rad {
			d = math.Min(d, math.Abs(dy))
		}
		if math.Abs(dy) <= rad {
			d = math.Min(d, math.Abs(dx))
		}
		return d
	case "oc":
		turns := math.Atan2(dy, dx)/(2*math.Pi) + 0.5
		if math.Mod(turns*16, 2) >= 1 {
			return math.Inf(1)
		}
		return math.Abs(math.Hypot(dx, dy) - rad)
	case "sfr", "pn", "snr", "rn":
		return math.Abs(math.Max(math.Abs(dx), math.Abs(dy)) - rad*0.9)
	}
	return math.Abs((math.Abs(dx)+math.Abs(dy))/math.Sqrt2 - rad)
}

// messierText is what is written beside a marker: the number, and for the
// selected object its name as well.
func (s *Sky) messierText(i int) string {
	m := s.messier[i]
	if s.selected.kind == selMessier && s.selected.messier == i && m.Name() != "" {
		return m.ID() + " " + m.Name()
	}
	return m.ID()
}

// messierNameObjects writes the number of each Messier object bright enough
// for the zoom beside its marker, and the number and name of the selected one,
// the brightest first, in whatever place is clear.
func (r *renderer) messierNameObjects(p *projection, pl *placer) []fyne.CanvasObject {
	s := r.sky
	if !s.showMessier {
		return nil
	}
	limit := starNameLimit(s.view.FOV) + messierNameBonus
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	zoom := math.Pow(100/s.view.FOV, 0.25)

	type cand struct {
		i    int
		x, y float64
		fade float64
	}
	var cands []cand
	for i, m := range s.messier {
		chosen := s.selected.kind == selMessier && s.selected.messier == i
		if m.Mag > limit && !chosen {
			continue
		}
		x, y, _, ok := s.messierOnScreen(p, i, zoom)
		if !ok || x < 0 || y < 0 || x > pl.w || y > pl.h {
			continue
		}
		if fade := s.messierVisibility(i, sunLimit, ml); fade >= 0.3 {
			cands = append(cands, cand{i, x, y, fade})
		}
	}
	sort.SliceStable(cands, func(a, b int) bool {
		ca, cb := cands[a], cands[b]
		if sa, sb := s.selected.kind == selMessier && s.selected.messier == ca.i, s.selected.kind == selMessier && s.selected.messier == cb.i; sa != sb {
			return sa
		}
		return s.messier[ca.i].Mag < s.messier[cb.i].Mag
	})

	var objs []fyne.CanvasObject
	for _, c := range cands {
		col := color.NRGBA{R: uint8(messierColour[0]), G: uint8(messierColour[1]), B: uint8(messierColour[2]), A: uint8(0xff * c.fade)}
		txt := canvas.NewText(s.messierText(c.i), col)
		txt.TextSize = 12
		ms := txt.MinSize()
		gap := messierMarkRadius*1.5*zoom + selectionGap
		x, y, ok := pl.beside(c.x, c.y, ms, gap)
		if !ok {
			continue
		}
		txt.Move(fyne.NewPos(float32(x), float32(y)))
		pl.addName(txt, selection{kind: selMessier, messier: c.i})
		objs = append(objs, txt)
	}
	return objs
}

// pickMessier returns the Messier object whose marker, or a little beyond, is
// under (x, y), the nearest first, or -1.
func (s *Sky) pickMessier(p *projection, x, y, zoom float64) int {
	if !s.showMessier {
		return -1
	}
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	best, bestD := -1, math.Inf(1)
	for i := range s.messier {
		if s.messierVisibility(i, sunLimit, ml) <= 0.05 {
			continue
		}
		mx, my, rad, ok := s.messierOnScreen(p, i, zoom)
		if !ok {
			continue
		}
		if d := math.Hypot(x-mx, y-my); d <= rad*1.5+3 && d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// starLabel is how a star is referred to: its proper name, else its Bayer
// letter or Flamsteed number with the constellation.
func (s *Sky) starLabel(i int) string {
	st := s.stars[i]
	if st.Proper != "" {
		return st.Proper
	}
	con := s.conGenitive(st.Con)
	if l := st.BayerLetter(); l != "" {
		return l + " " + con
	}
	return fmt.Sprintf("%d %s", st.Flam, con)
}

// separation is the angle in degrees between two points given by right
// ascension and declination in degrees.
func separation(ra1, dec1, ra2, dec2 float64) float64 {
	const rad = math.Pi / 180
	c := math.Sin(dec1*rad)*math.Sin(dec2*rad) + math.Cos(dec1*rad)*math.Cos(dec2*rad)*math.Cos((ra1-ra2)*rad)
	return math.Acos(math.Max(-1, math.Min(1, c))) / rad
}

func (s *Sky) messierInfo(i int) []string {
	m, pos := s.messier[i], s.messierPos[i]
	lines := []string{m.Label()}
	kind := m.TypeName()
	if m.Desig != "" {
		kind += ", " + m.Desig
	}
	lines = append(lines, kind)
	size := fmt.Sprintf("Magnitude %.1f", m.Mag)
	if sz := m.Size(); sz != "" {
		size += ", " + sz + " across"
	}
	if m.Mag > faintLimit {
		size += ", too faint to see without a telescope"
	}
	lines = append(lines, size)
	if _, long, ok := s.messierExtent(); ok && s.showField {
		var parts []string
		for _, d := range s.FieldDiameters() {
			if long <= d {
				parts = append(parts, fmt.Sprintf("fits within a %s field", degrees(d)))
			} else {
				parts = append(parts, fmt.Sprintf("a %s field spans %.0f%% of it", degrees(d), 100*d/long))
			}
		}
		lines = append(lines, fmt.Sprintf("Longest side %s: %s", degrees(long), strings.Join(parts, ", ")))
	}
	lines = append(lines, s.guideInfo(i)...)
	return append(lines,
		fmt.Sprintf("RA %s  Dec %s (J2000)", FormatRA(m.Pos.RA), FormatDec(m.Pos.Dec)),
		altAzText(pos.alt, pos.az))
}
