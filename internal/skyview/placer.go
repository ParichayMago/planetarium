package skyview

import (
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

// pixelSeg is a visible piece of a figure's line, in pixels.
type pixelSeg struct{ x0, y0, x1, y1 float64 }

// placer finds clear places for text on the sky: inside the window, above the
// horizon and off any text already placed.
type placer struct {
	p    *projection
	w, h float64
	text []textBox
	segs []pixelSeg // figure lines text should keep off
	hits []textHit  // names written, with what a click on each selects
}

// textHit is the box of a name written on the sky and what it names.
type textHit struct {
	box textBox
	sel selection
}

type textBox struct {
	pos  fyne.Position
	size fyne.Size
}

// Space kept clear round placed text, and from the edge of the window.
const (
	textPad  = 6
	textEdge = 4
)

// newPlacer starts with the text already in objs taken.
func newPlacer(p *projection, size fyne.Size, objs []fyne.CanvasObject, segs []pixelSeg) *placer {
	pl := &placer{p: p, w: float64(size.Width), h: float64(size.Height), segs: segs}
	for _, o := range objs {
		switch o := o.(type) {
		case *canvas.Text:
			pl.add(o)
		case *canvas.Rectangle:
			pl.text = append(pl.text, textBox{o.Position(), o.Size()})
		}
	}
	return pl
}

// addName takes the place a name occupies, remembering what it names.
func (pl *placer) addName(t *canvas.Text, sel selection) {
	pl.add(t)
	pl.hits = append(pl.hits, textHit{textBox{t.Position(), t.MinSize()}, sel})
}

// reserve takes the square round a disc of radius rad at (x, y), so that no
// text is put on it.
func (pl *placer) reserve(x, y, rad float64) {
	pl.text = append(pl.text, textBox{fyne.NewPos(float32(x-rad), float32(y-rad)), fyne.NewSize(float32(2*rad), float32(2*rad))})
}

// add takes the place a text object occupies.
func (pl *placer) add(t *canvas.Text) {
	pl.text = append(pl.text, textBox{t.Position(), t.MinSize()})
}

// free reports whether text of size ms with its top left at (x, y) is wholly
// in the window, wholly on the sky and clear of the text placed.
func (pl *placer) free(x, y float64, ms fyne.Size) bool {
	right, bottom := x+float64(ms.Width), y+float64(ms.Height)
	if x < textEdge || y < textEdge || right > pl.w-textEdge || bottom > pl.h-textEdge {
		return false
	}
	for _, q := range [][2]float64{{x, y}, {right, y}, {x, bottom}, {right, bottom}} {
		if pl.p.horizonTerm(q[0], q[1]) < 0 {
			return false
		}
	}
	for _, q := range pl.text {
		if x < float64(q.pos.X+q.size.Width)+textPad && float64(q.pos.X) < right+textPad &&
			y < float64(q.pos.Y+q.size.Height) && float64(q.pos.Y) < bottom {
			return false
		}
	}
	return true
}

// beside finds a place for text of size ms next to a mark at (x, y), standing
// gap pixels off it: the side that is clear, most wanted first, where a line
// through the text counts against a place like several steps down the list. ok
// is false when there is no clear place.
func (pl *placer) beside(x, y float64, ms fyne.Size, gap float64) (px, py float64, ok bool) {
	tw, th := float64(ms.Width), float64(ms.Height)
	d := gap * 0.75
	spots := [][2]float64{
		{x + gap, y - th/2},
		{x - gap - tw, y - th/2},
		{x + d, y - d - th},
		{x - d - tw, y - d - th},
		{x + d, y + d},
		{x - d - tw, y + d},
		{x - tw/2, y - gap - th},
		{x - tw/2, y + gap},
	}
	bestI, bestCost := -1, math.Inf(1)
	for i, sp := range spots {
		cost := float64(i)
		if cost >= bestCost || !pl.free(sp[0], sp[1], ms) {
			continue
		}
		if cost += 10 * float64(pl.struck(sp[0], sp[1], ms)); cost < bestCost {
			bestI, bestCost = i, cost
		}
	}
	if bestI < 0 {
		return 0, 0, false
	}
	return spots[bestI][0], spots[bestI][1], true
}

// struck counts the figure lines that pass through the text.
func (pl *placer) struck(x, y float64, ms fyne.Size) int {
	right, bottom := x+float64(ms.Width), y+float64(ms.Height)
	n := 0
	for _, sg := range pl.segs {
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

// visibleFigureSegments returns every piece of every figure that shows in a
// window of the given size, in pixels.
func visibleFigureSegments(p *projection, lines [][][3]float64, size fyne.Size) []pixelSeg {
	var segs []pixelSeg
	w, h := float64(size.Width), float64(size.Height)
	figureSegments(p, lines, func(x0, y0, x1, y1 float64) {
		if x0, y0, x1, y1, ok := clipLine(x0, y0, x1, y1, 0, 0, w, h); ok {
			segs = append(segs, pixelSeg{x0, y0, x1, y1})
		}
	})
	return segs
}
