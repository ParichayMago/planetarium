package skyview

import (
	"image"
	"image/color"
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

var (
	figureColour  = [3]float64{0x4f, 0xa0, 0x92}
	figureTextCol = [3]float64{0x7f, 0xc8, 0xb8}
)

const (
	figureAlpha = 0.6
	// maxFigureStep is the longest piece, in degrees, a figure's line is drawn
	// in, so that lines bend with the projection rather than cutting across it.
	maxFigureStep = 2.0
)

// figureLabel is a constellation name, its preferred place and its figure, as
// seen now.
type figureLabel struct {
	name  string
	rank  int
	dir   [3]float64
	lines [][][3]float64 // the figure's polylines
}

// SetConstellations gives the sky the constellation figures and names to draw.
func (s *Sky) SetConstellations(figures []catalog.Figure, names []catalog.ConstellationName) {
	s.figures, s.names = figures, names
	s.placeConstellations()
	s.Refresh()
}

// SetFigures turns the constellation figures and their names on or off and
// redraws.
func (s *Sky) SetFigures(on bool) {
	s.showFigures = on
	s.Refresh()
}

// Figures reports whether the constellation figures and names are shown.
func (s *Sky) Figures() bool { return s.showFigures }

// placeConstellations finds where the figures and names are at the displayed
// moment, with the same precession and refraction as the stars. Points below
// the horizon are kept so that a line can be cut where it meets the horizon.
func (s *Sky) placeConstellations() {
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	at := func(p catalog.Position) [3]float64 {
		ra, dec := astro.Precess(p.RA, p.Dec, jd)
		alt, az := astro.Horizontal(ra, dec, lst, s.site.Lat)
		return direction(astro.Apparent(alt), az)
	}
	s.figureLines = s.figureLines[:0]
	// A few ids, such as Serpens' two halves, name more than one figure; the
	// nth name with an id goes with the nth figure with that id.
	byID := map[string][][][][3]float64{}
	for _, f := range s.figures {
		var lines [][][3]float64
		for _, l := range f.Lines {
			pl := make([][3]float64, len(l))
			for i, p := range l {
				pl[i] = at(p)
			}
			lines = append(lines, pl)
		}
		s.figureLines = append(s.figureLines, lines...)
		byID[f.ID] = append(byID[f.ID], lines)
	}
	s.figureLabels = s.figureLabels[:0]
	used := map[string]int{}
	for _, n := range s.names {
		l := figureLabel{name: n.Name, rank: n.Rank, dir: at(n.Pos)}
		if k := used[n.ID]; k < len(byID[n.ID]) {
			l.lines = byID[n.ID][k]
		}
		used[n.ID]++
		s.figureLabels = append(s.figureLabels, l)
	}
	sort.SliceStable(s.figureLabels, func(i, j int) bool { return s.figureLabels[i].rank < s.figureLabels[j].rank })
}

// figureVisibility is how plainly the figures show for a Sun altitude: they
// fade in with the stars through twilight and are gone by day.
func figureVisibility(sunAlt float64) float64 {
	return smoothstep(1.5, 4.5, frame(sunAlt).starLimit)
}

// slerp returns the unit vector a fraction t of the way along the great
// circle from a to b.
func slerp(a, b [3]float64, t float64) [3]float64 {
	dot := math.Max(-1, math.Min(1, a[0]*b[0]+a[1]*b[1]+a[2]*b[2]))
	om := math.Acos(dot)
	if om < 1e-9 {
		return a
	}
	sa, sb := math.Sin((1-t)*om)/math.Sin(om), math.Sin(t*om)/math.Sin(om)
	return [3]float64{sa*a[0] + sb*b[0], sa*a[1] + sb*b[1], sa*a[2] + sb*b[2]}
}

// figureSegments calls fn for each short straight piece of the figures that is
// above the horizon and in view, in pixel coordinates.
func figureSegments(p *projection, lines [][][3]float64, fn func(x0, y0, x1, y1 float64)) {
	for _, l := range lines {
		for i := 0; i+1 < len(l); i++ {
			a, b := l[i], l[i+1]
			dot := math.Max(-1, math.Min(1, a[0]*b[0]+a[1]*b[1]+a[2]*b[2]))
			n := int(math.Ceil(math.Acos(dot) * 180 / math.Pi / maxFigureStep))
			prev := a
			for k := 1; k <= max(n, 1); k++ {
				next := b
				if k < n {
					next = slerp(a, b, float64(k)/float64(n))
				}
				if q0, q1, ok := aboveHorizon(prev, next); ok {
					x0, y0, ok0 := p.project(q0)
					x1, y1, ok1 := p.project(q1)
					if ok0 && ok1 {
						fn(x0, y0, x1, y1)
					}
				}
				prev = next
			}
		}
	}
}

// aboveHorizon cuts the short piece from a to b where it meets the horizon
// and returns the part above it.
func aboveHorizon(a, b [3]float64) (qa, qb [3]float64, ok bool) {
	switch {
	case a[2] >= 0 && b[2] >= 0:
		return a, b, true
	case a[2] < 0 && b[2] < 0:
		return a, b, false
	}
	t := a[2] / (a[2] - b[2])
	var c [3]float64
	for i := range c {
		c[i] = a[i] + (b[i]-a[i])*t
	}
	norm := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	for i := range c {
		c[i] /= norm
	}
	c[2] = 0
	if a[2] >= 0 {
		return a, c, true
	}
	return c, b, true
}

// drawFigures draws the constellation lines into img as faint anti-aliased strokes.
func drawFigures(img *image.RGBA, p *projection, lines [][][3]float64, col [3]float64, alpha float64) {
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	figureSegments(p, lines, func(x0, y0, x1, y1 float64) {
		if x0, y0, x1, y1, ok := clipLine(x0, y0, x1, y1, 0, 0, w-1, h-1); ok {
			wuLine(img, x0, y0, x1, y1, col, alpha)
		}
	})
}

// pixelSeg is a visible piece of a figure's line, in pixels.
type pixelSeg struct{ x0, y0, x1, y1 float64 }

// minShownLength is how much of a figure, in pixels of line, must be in view
// for it to carry its name.
const minShownLength = 60

// figureLabelObjects writes the name of every constellation figure of which a
// good part is in view. A name goes at the figure's own label position when
// that is clear and otherwise beside the part of the figure that is showing,
// on sky, inside the window, clear of the figure's lines and of any text
// already placed (taken from avoid). The more prominent and the more showing
// a figure is, the earlier it chooses.
func (r *renderer) figureLabelObjects(p *projection, avoid []fyne.CanvasObject) []fyne.CanvasObject {
	s := r.sky
	vis := figureVisibility(s.sunAlt)
	if vis <= 0 {
		return nil
	}
	c := lerp3(figureTextCol, white, daylight(s.sunAlt))
	col := color.NRGBA{R: uint8(c[0]), G: uint8(c[1]), B: uint8(c[2]), A: uint8(0xe0 * vis)}
	w, h := float64(r.size.Width), float64(r.size.Height)

	type shown struct {
		label  *figureLabel
		segs   []pixelSeg
		length float64
	}
	var all []pixelSeg
	var figs []shown
	for i := range s.figureLabels {
		l := &s.figureLabels[i]
		f := shown{label: l}
		figureSegments(p, l.lines, func(x0, y0, x1, y1 float64) {
			if x0, y0, x1, y1, ok := clipLine(x0, y0, x1, y1, 0, 0, w, h); ok {
				f.segs = append(f.segs, pixelSeg{x0, y0, x1, y1})
				f.length += math.Hypot(x1-x0, y1-y0)
			}
		})
		if f.length >= minShownLength {
			figs = append(figs, f)
			all = append(all, f.segs...)
		}
	}
	sort.SliceStable(figs, func(i, j int) bool {
		if figs[i].label.rank != figs[j].label.rank {
			return figs[i].label.rank < figs[j].label.rank
		}
		return figs[i].length > figs[j].length
	})

	type box struct {
		pos  fyne.Position
		size fyne.Size
	}
	var placed []box
	for _, o := range avoid {
		if t, ok := o.(*canvas.Text); ok {
			placed = append(placed, box{t.Position(), t.MinSize()})
		}
	}
	const pad, edge = 6, 4
	free := func(x, y float64, ms fyne.Size) bool {
		right, bottom := x+float64(ms.Width), y+float64(ms.Height)
		if x < edge || y < edge || right > w-edge || bottom > h-edge {
			return false
		}
		for _, q := range [][2]float64{{x, y}, {right, y}, {x, bottom}, {right, bottom}} {
			if p.horizonTerm(q[0], q[1]) < 0 {
				return false
			}
		}
		for _, q := range placed {
			if x < float64(q.pos.X+q.size.Width)+pad && float64(q.pos.X) < right+pad &&
				y < float64(q.pos.Y+q.size.Height) && float64(q.pos.Y) < bottom {
				return false
			}
		}
		return true
	}
	// struck counts the figure lines that pass through the text.
	struck := func(x, y float64, ms fyne.Size) int {
		right, bottom := x+float64(ms.Width), y+float64(ms.Height)
		n := 0
		for _, sg := range all {
			if (sg.x0 < x && sg.x1 < x) || (sg.x0 > right && sg.x1 > right) ||
				(sg.y0 < y && sg.y1 < y) || (sg.y0 > bottom && sg.y1 > bottom) {
				continue
			}
			if _, _, _, _, ok := clipLine(sg.x0, sg.y0, sg.x1, sg.y1, x, y, right, bottom); ok {
				n++
			}
		}
		return n
	}

	var objs []fyne.CanvasObject
	for _, f := range figs {
		txt := canvas.NewText(f.label.name, col)
		txt.TextSize = 13
		txt.TextStyle = fyne.TextStyle{Italic: true}
		ms := txt.MinSize()
		tw, th := float64(ms.Width), float64(ms.Height)

		// The name wants to be at its own spot; failing that, as near to it as
		// the part of the figure in view allows, or the middle of that part.
		wantX, wantY, wantOK := 0.0, 0.0, false
		if f.label.dir[2] >= 0 {
			wantX, wantY, wantOK = p.project(f.label.dir)
		}
		if !wantOK {
			for _, sg := range f.segs {
				wantX += (sg.x0 + sg.x1) / 2
				wantY += (sg.y0 + sg.y1) / 2
			}
			wantX, wantY = wantX/float64(len(f.segs)), wantY/float64(len(f.segs))
		}

		bestX, bestY, bestCost, found := 0.0, 0.0, math.Inf(1), false
		try := func(x, y float64) {
			// Lines through the text only add to the cost, so a candidate no
			// nearer than the best so far can be dropped before counting them.
			dist := math.Hypot(x+tw/2-wantX, y+th/2-wantY)
			if dist >= bestCost || !free(x, y, ms) {
				return
			}
			if cost := dist + 40*float64(struck(x, y, ms)); cost < bestCost {
				bestX, bestY, bestCost, found = x, y, cost, true
			}
		}
		if wantOK {
			try(wantX-tw/2, wantY-th/2)
		}
		// Beside the line: above, below, left and right of points along it.
		const gap = 5
		stride := max(1, len(f.segs)/40)
		for i := 0; i < len(f.segs); i += stride {
			sg := f.segs[i]
			for _, at := range [][2]float64{{sg.x0, sg.y0}, {(sg.x0 + sg.x1) / 2, (sg.y0 + sg.y1) / 2}, {sg.x1, sg.y1}} {
				x, y := at[0], at[1]
				try(x-tw/2, y-th-gap)
				try(x-tw/2, y+gap)
				try(x+gap, y-th/2)
				try(x-tw-gap, y-th/2)
			}
		}
		if !found {
			continue
		}
		pos := fyne.NewPos(float32(bestX), float32(bestY))
		placed = append(placed, box{pos, ms})
		txt.Move(pos)
		objs = append(objs, txt)
	}
	return objs
}
