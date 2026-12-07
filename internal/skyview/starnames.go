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
// and the Moon: 0 for a star lost in the sky or fainter than the limiting
// magnitude, 1 for one at full strength.
func (s *Sky) starVisibility(mag float64, dir [3]float64, sunLimit float64, ml *moonlight) float64 {
	if s.beyondLimit(mag) {
		return 0
	}
	return s.skyVisibility(mag, dir, sunLimit, ml)
}

// skyVisibility is how plainly something of the given magnitude shows against
// the sky as the Sun and the Moon leave it, whatever the limiting magnitude
// set for stars.
func (s *Sky) skyVisibility(mag float64, dir [3]float64, sunLimit float64, ml *moonlight) float64 {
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
		gap := float64(StarRadius(c.st.mag))*zoom + selectionGap
		px, py, ok := pl.beside(c.x, c.y, ms, gap)
		if !ok {
			continue
		}
		txt.Move(fyne.NewPos(float32(px), float32(py)))
		pl.addName(txt, selection{kind: selStar, star: c.st.star})
		objs = append(objs, txt)
	}
	return objs
}
