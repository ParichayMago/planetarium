package skyview

import (
	"image/color"
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

var starNameCol = [3]float64{0xe4, 0xe8, 0xf4}

// starNameLimit is the faintest magnitude whose proper name is written at a
// field of view: the brightest few across the whole sky, and every named star
// once you are zoomed right in.
func starNameLimit(fov float64) float64 {
	t := math.Log(maxFOV/math.Max(minFOV, math.Min(maxFOV, fov))) / math.Log(maxFOV/minFOV)
	return lerp(1.5, 6.5, t)
}

// SetStarNames turns the stars' proper names on or off and redraws.
func (s *Sky) SetStarNames(on bool) {
	s.showStarNames = on
	s.Refresh()
}

// StarNames reports whether stars' proper names are shown.
func (s *Sky) StarNames() bool { return s.showStarNames }

// starVisibility is how plainly a star at direction dir shows now, given the Sun
// and the Moon: 0 for a star lost in the sky, 1 for one at full strength.
func (s *Sky) starVisibility(mag float64, dir [3]float64, sunLimit float64, ml *moonlight) float64 {
	limit := sunLimit
	if ml != nil {
		limit = math.Min(limit, ml.starLimit(dir))
	}
	return starFadeAt(mag, limit)
}

// starNameObjects writes the proper name of each star bright enough for the
// zoom, beside the star: to the side that is clear, preferring one the figure
// lines don't cross. The brightest stars choose first.
func (r *renderer) starNameObjects(p *projection, pl *placer) []fyne.CanvasObject {
	s := r.sky
	limit := starNameLimit(s.view.FOV)
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	zoom := math.Pow(100/s.view.FOV, 0.25)

	type cand struct {
		st   *visibleStar
		x, y float64
		fade float64
	}
	var cands []cand
	for i := range s.visible {
		st := &s.visible[i]
		if st.proper == "" || st.mag > limit {
			continue
		}
		x, y, ok := p.project(st.dir)
		if !ok || x < 0 || y < 0 || x > pl.w || y > pl.h {
			continue
		}
		if fade := s.starVisibility(st.mag, st.dir, sunLimit, ml); fade >= 0.3 {
			cands = append(cands, cand{st, x, y, fade})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].st.mag < cands[j].st.mag })

	var objs []fyne.CanvasObject
	for _, c := range cands {
		col := color.NRGBA{R: uint8(starNameCol[0]), G: uint8(starNameCol[1]), B: uint8(starNameCol[2]), A: uint8(0xff * c.fade)}
		txt := canvas.NewText(c.st.proper, col)
		txt.TextSize = 12
		ms := txt.MinSize()
		tw, th := float64(ms.Width), float64(ms.Height)
		gap := float64(StarRadius(c.st.mag))*zoom + selectionGap
		d := gap * 0.75

		// Places round the star, most wanted first; a line through the text
		// counts against a place like several steps down the list.
		spots := [][2]float64{
			{c.x + gap, c.y - th/2},
			{c.x - gap - tw, c.y - th/2},
			{c.x + d, c.y - d - th},
			{c.x - d - tw, c.y - d - th},
			{c.x + d, c.y + d},
			{c.x - d - tw, c.y + d},
			{c.x - tw/2, c.y - gap - th},
			{c.x - tw/2, c.y + gap},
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
			continue
		}
		txt.Move(fyne.NewPos(float32(spots[bestI][0]), float32(spots[bestI][1])))
		pl.addName(txt, selection{kind: selStar, star: c.st.star})
		objs = append(objs, txt)
	}
	return objs
}
