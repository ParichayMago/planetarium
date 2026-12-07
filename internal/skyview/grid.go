package skyview

import (
	"fmt"
	"image"
	"math"
)

type pt struct {
	x, y float64
	ok   bool
	alt  float64 // altitude of the sky point, degrees
}

// gridLine is one altitude circle or azimuth meridian as a polyline of
// projected points.
type gridLine struct {
	isAlt  bool    // altitude circle (true) or azimuth line (false)
	value  float64 // degrees
	closed bool
	pts    []pt
}

// maxLabelAlt is the altitude above which azimuth lines are left unlabelled.
const maxLabelAlt = 80

// niceSteps are the grid spacings, in degrees, the grid can use.
var niceSteps = []float64{1, 2, 5, 10, 15, 30}

// gridStep picks a spacing so lines sit roughly 100 to 200 pixels apart at the
// centre of a view that is widthPx wide and shows fov degrees across.
func gridStep(fov, widthPx float64) float64 {
	p := newProjection(View{FOV: fov}, widthPx, widthPx)
	degPerPx := 180 / math.Pi / p.scale
	want := 110 * degPerPx
	for _, s := range niceSteps {
		if s >= want {
			return s
		}
	}
	return niceSteps[len(niceSteps)-1]
}

// gridLines builds altitude circles at every multiple of step between the
// horizon and the zenith, and azimuth lines at every multiple of step round
// the compass. The horizon itself is drawn separately.
func gridLines(p *projection, step float64) []gridLine {
	var lines []gridLine
	for alt := step; alt < 90-1e-9; alt += step {
		l := gridLine{isAlt: true, value: alt, closed: true}
		for az := 0.0; az < 360; az++ {
			x, y, ok := p.project(direction(alt, az))
			l.pts = append(l.pts, pt{x, y, ok, alt})
		}
		lines = append(lines, l)
	}
	for az := 0.0; az < 360-1e-9; az += step {
		l := gridLine{value: az}
		for alt := 0.0; alt <= 90; alt++ {
			x, y, ok := p.project(direction(alt, az))
			l.pts = append(l.pts, pt{x, y, ok, alt})
		}
		lines = append(lines, l)
	}
	return lines
}

// segments calls fn for each pair of consecutive visible points.
func (l *gridLine) segments(fn func(a, b pt)) {
	n := len(l.pts)
	last := n - 1
	if l.closed {
		last = n
	}
	for i := 0; i < last; i++ {
		a, b := l.pts[i], l.pts[(i+1)%n]
		if a.ok && b.ok {
			fn(a, b)
		}
	}
}

// gridLabel is a degree label with the pixel it belongs at.
type gridLabel struct {
	text string
	x, y float64
	// above says the text should sit above the point rather than centred on it.
	above bool
}

func degreeText(v float64, isAlt bool) string {
	s := fmt.Sprintf("%g°", v)
	if !isAlt {
		switch v {
		case 0:
			s = "N 0°"
		case 90:
			s = "E 90°"
		case 180:
			s = "S 180°"
		case 270:
			s = "W 270°"
		}
	}
	return s
}

// gridLabels chooses where to write the degrees. Altitude circles are labelled
// where they cross the vertical centre line of the window. Azimuth lines are
// labelled at their lowest point still inside the window, which is the
// horizon when it is in view and the bottom of the window when it isn't. No
// azimuth label goes near the zenith, where every line converges.
func gridLabels(lines []gridLine, width, height float64) []gridLabel {
	const margin = 14
	var labels []gridLabel
	cx := width / 2
	inside := func(x, y float64) bool {
		return x >= margin && x <= width-margin && y >= margin && y <= height-60
	}
	for i := range lines {
		l := &lines[i]
		if l.isAlt {
			l.segments(func(a, b pt) {
				if (a.x-cx)*(b.x-cx) > 0 || a.x == b.x {
					return
				}
				y := a.y + (b.y-a.y)*(cx-a.x)/(b.x-a.x)
				if inside(cx, y) {
					labels = append(labels, gridLabel{text: degreeText(l.value, true), x: cx + 4, y: y})
				}
			})
			continue
		}
		best := -1.0
		var at pt
		for _, q := range l.pts {
			if q.ok && q.alt < maxLabelAlt && inside(q.x, q.y) && q.y > best {
				best, at = q.y, q
			}
		}
		if best >= 0 {
			labels = append(labels, gridLabel{text: degreeText(l.value, false), x: at.x, y: at.y, above: true})
		}
	}
	return labels
}

// drawGrid draws the lines into img as faint anti-aliased strokes.
func drawGrid(img *image.RGBA, lines []gridLine, col [3]float64, alpha float64) {
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	for i := range lines {
		lines[i].segments(func(a, c pt) {
			if x0, y0, x1, y1, ok := clipLine(a.x, a.y, c.x, c.y, 0, 0, w-1, h-1); ok {
				wuLine(img, x0, y0, x1, y1, col, alpha)
			}
		})
	}
}

// clipLine clips a segment to a rectangle (Liang-Barsky).
func clipLine(x0, y0, x1, y1, xmin, ymin, xmax, ymax float64) (cx0, cy0, cx1, cy1 float64, ok bool) {
	dx, dy := x1-x0, y1-y0
	t0, t1 := 0.0, 1.0
	for _, e := range [4][2]float64{{-dx, x0 - xmin}, {dx, xmax - x0}, {-dy, y0 - ymin}, {dy, ymax - y0}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return 0, 0, 0, 0, false
			}
			continue
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return 0, 0, 0, 0, false
			}
			t0 = math.Max(t0, r)
		} else {
			if r < t0 {
				return 0, 0, 0, 0, false
			}
			t1 = math.Min(t1, r)
		}
	}
	return x0 + t0*dx, y0 + t0*dy, x0 + t1*dx, y0 + t1*dy, true
}

// wuLine draws an anti-aliased one-pixel line (Xiaolin Wu). The endpoints
// must already lie inside img.
func wuLine(img *image.RGBA, x0, y0, x1, y1 float64, col [3]float64, alpha float64) {
	plot := func(x, y int, cov float64) {
		if cov <= 0 || !(image.Point{X: x, Y: y}).In(img.Bounds()) {
			return
		}
		i := y*img.Stride + 4*x
		a := cov * alpha
		for c := 0; c < 3; c++ {
			old := float64(img.Pix[i+c])
			img.Pix[i+c] = uint8(old + (col[c]-old)*a)
		}
	}
	// Shift so that integer coordinates are pixel centres.
	x0, y0, x1, y1 = x0-0.5, y0-0.5, x1-0.5, y1-0.5
	steep := math.Abs(y1-y0) > math.Abs(x1-x0)
	if steep {
		x0, y0, x1, y1 = y0, x0, y1, x1
	}
	if x0 > x1 {
		x0, x1, y0, y1 = x1, x0, y1, y0
	}
	dx, dy := x1-x0, y1-y0
	grad := 0.0
	if dx != 0 {
		grad = dy / dx
	}
	put := func(x, y int, cov float64) {
		if steep {
			plot(y, x, cov)
		} else {
			plot(x, y, cov)
		}
	}
	for x := int(math.Round(x0)); x <= int(math.Round(x1)); x++ {
		y := y0 + grad*(float64(x)-x0)
		yi := int(math.Floor(y))
		f := y - float64(yi)
		put(x, yi, 1-f)
		put(x, yi+1, f)
	}
}
