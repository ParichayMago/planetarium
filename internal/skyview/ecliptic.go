package skyview

import (
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

var (
	eclipticColour  = [3]float64{0xe0, 0xa4, 0x40}
	eclipticTextCol = [3]float64{0xf0, 0xc0, 0x68}
)

const (
	eclipticAlpha = 0.85
	// eclipticStep is the spacing in degrees of longitude of the points the
	// ecliptic is drawn through.
	eclipticStep = 2
	// eclipticLabelLength is how much of the line, in pixels, must be in view
	// for it to be named.
	eclipticLabelLength = 120
)

// SetEcliptic turns the ecliptic line on or off and redraws.
func (s *Sky) SetEcliptic(on bool) {
	s.showEcliptic = on
	s.Refresh()
}

// Ecliptic reports whether the ecliptic line is shown.
func (s *Sky) Ecliptic() bool { return s.showEcliptic }

// placeEcliptic finds the ecliptic of date as a closed line of directions, with
// the same refraction as the stars. Points below the horizon are kept so that
// the line can be cut where it meets the horizon.
func (s *Sky) placeEcliptic(jd, lst float64) {
	line := s.eclipticLine[:0]
	for lon := 0; lon <= 360; lon += eclipticStep {
		ra, dec := astro.EclipticPoint(float64(lon), jd)
		alt, az := astro.Horizontal(ra, dec, lst, s.site.Lat)
		line = append(line, direction(astro.Apparent(alt), az))
	}
	s.eclipticLine = line
}

// eclipticLines is the ecliptic as the one polyline the figure drawing takes.
func (s *Sky) eclipticLines() [][][3]float64 { return [][][3]float64{s.eclipticLine} }

// eclipticSegments returns the pieces of the ecliptic that show in a window of
// the given size, in pixels.
func (s *Sky) eclipticSegments(p *projection, size fyne.Size) []pixelSeg {
	return visibleFigureSegments(p, s.eclipticLines(), size)
}

// eclipticLabelObjects writes "Ecliptic" beside the line, as near the middle
// of the window as there is room for it, when enough of the line is in view.
func (r *renderer) eclipticLabelObjects(p *projection, pl *placer) []fyne.CanvasObject {
	s := r.sky
	if !s.showEcliptic {
		return nil
	}
	segs := s.eclipticSegments(p, r.size)
	length := 0.0
	for _, sg := range segs {
		length += math.Hypot(sg.x1-sg.x0, sg.y1-sg.y0)
	}
	if length < eclipticLabelLength {
		return nil
	}
	c := lerp3(eclipticTextCol, white, daylight(s.sunAlt))
	txt := canvas.NewText("Ecliptic", color.NRGBA{R: uint8(c[0]), G: uint8(c[1]), B: uint8(c[2]), A: 0xe8})
	txt.TextSize = 13
	txt.TextStyle = fyne.TextStyle{Italic: true}
	ms := txt.MinSize()
	tw, th := float64(ms.Width), float64(ms.Height)

	wantX, wantY := pl.w/2, pl.h/2
	bestX, bestY, bestCost, found := 0.0, 0.0, math.Inf(1), false
	try := func(x, y float64) {
		dist := math.Hypot(x+tw/2-wantX, y+th/2-wantY)
		if dist >= bestCost || !pl.free(x, y, ms) {
			return
		}
		// The figures' lines through the text count against a place; the
		// ecliptic itself is allowed to run beside it.
		if cost := dist + 40*float64(pl.struck(x, y, ms)); cost < bestCost {
			bestX, bestY, bestCost, found = x, y, cost, true
		}
	}
	const gap = 5
	stride := max(1, len(segs)/60)
	for i := 0; i < len(segs); i += stride {
		sg := segs[i]
		x, y := (sg.x0+sg.x1)/2, (sg.y0+sg.y1)/2
		try(x-tw/2, y-th-gap)
		try(x-tw/2, y+gap)
		try(x+gap, y-th/2)
		try(x-tw-gap, y-th/2)
	}
	if !found {
		return nil
	}
	txt.Move(fyne.NewPos(float32(bestX), float32(bestY)))
	pl.add(txt)
	return []fyne.CanvasObject{txt}
}
