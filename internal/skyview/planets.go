package skyview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

// planetState is a planet as it is at the displayed time and place.
type planetState struct {
	astro.PlanetState
	dir [3]float64 // unit vector to it as it appears, refracted (east, north, up)
	alt float64    // apparent altitude, degrees
	az  float64    // azimuth from north through east, degrees
}

// planetColours tint each planet's disc and its name, so they read as
// something other than a white star: Mars is ruddy, Saturn golden, Uranus and
// Neptune blue-green and blue.
var planetColours = [astro.NumPlanets][3]float64{
	astro.Mercury: {0xc8, 0xc0, 0xb8},
	astro.Venus:   {0xff, 0xf8, 0xd8},
	astro.Mars:    {0xff, 0x86, 0x5a},
	astro.Jupiter: {0xf6, 0xdc, 0xb0},
	astro.Saturn:  {0xf2, 0xcc, 0x70},
	astro.Uranus:  {0x8c, 0xf0, 0xec},
	astro.Neptune: {0x78, 0x96, 0xff},
}

const (
	// planetMinRadius and planetMaxRadius bound the radius in logical pixels of
	// a planet's disc at the default zoom. Even the faintest is drawn as a
	// disc big enough to see its colour, and bigger than a star of the same
	// brightness would be.
	planetMinRadius = 3.2
	planetMaxRadius = 7.0
	// planetRing is how far outside its disc the thin ring that marks a planet
	// is drawn, in logical pixels.
	planetRing = 3.5
	// planetFadeMag caps the magnitude a planet fades with. Uranus and
	// Neptune are too faint to see in a bright sky, but are marked on a dark
	// one even though they are faint, so they fade out of twilight with
	// everything brighter than third magnitude.
	planetFadeMag = 3.0
)

// horizonSlack is how far below the horizon, in degrees, a star or planet is
// still drawn: the half minute it can be out by at its rise or set time, which
// is listed to the nearest minute (it climbs or sinks up to a quarter of a
// degree a minute). It is what lets the sky shown at a listed rise or set have
// the thing on the horizon.
const horizonSlack = 0.13

func (s *Sky) setPlanets(jd float64) {
	lst := astro.LST(jd, s.site.Lon)
	for p := astro.Mercury; p < astro.NumPlanets; p++ {
		st := astro.PlanetPosition(p, jd)
		alt, az := astro.Horizontal(st.RA, st.Dec, lst, s.site.Lat)
		app := astro.Apparent(alt)
		s.planets[p] = planetState{PlanetState: st, dir: direction(app, az), alt: app, az: az}
	}
}

// planetRadius is the radius in logical pixels of the disc drawn for a planet
// of the given magnitude at the default zoom: a little more than a star of
// the same brightness.
func planetRadius(mag float64) float64 {
	return math.Max(planetMinRadius, math.Min(planetMaxRadius, float64(StarRadius(mag))+0.8))
}

// planetVisibility is how plainly a planet shows now, as starVisibility does
// for a star.
func (s *Sky) planetVisibility(p astro.Planet, sunLimit float64, ml *moonlight) float64 {
	pl := &s.planets[p]
	if pl.alt < -horizonSlack {
		return 0
	}
	return s.starVisibility(math.Min(pl.Magnitude, planetFadeMag), pl.dir, sunLimit, ml)
}

// planetOnScreen places a planet in the projection p: the centre and the
// radius of its disc in pixels, for a given zoom factor. ok is false when it
// is below the horizon or out of the projection.
func (s *Sky) planetOnScreen(p *projection, pl astro.Planet, zoom float64) (x, y, rad float64, ok bool) {
	if s.planets[pl].alt < -horizonSlack {
		return 0, 0, 0, false
	}
	x, y, ok = p.project(s.planets[pl].dir)
	return x, y, planetRadius(s.planets[pl].Magnitude) * zoom, ok
}

// drawPlanet paints a planet as a disc of the given colour with a thin ring
// round it, which is what sets it apart from the plain white dot of a star.
func drawPlanet(img *image.RGBA, cx, cy, rad, ring, strength float64, col [3]float64) {
	reach := rad + ring + 1.5
	x0, x1 := int(math.Floor(cx-reach)), int(math.Ceil(cx+reach))
	y0, y1 := int(math.Floor(cy-reach)), int(math.Ceil(cy+reach))
	b := img.Bounds()
	// The ring is a line a pixel wide, a little fainter than the disc.
	ringAt := rad + ring
	for y := max(y0, b.Min.Y); y <= min(y1, b.Max.Y-1); y++ {
		for x := max(x0, b.Min.X); x <= min(x1, b.Max.X-1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			cov := math.Min(1, rad+0.5-d)
			if r := 0.65 * clamp01(1-math.Abs(d-ringAt)); r > cov {
				cov = r
			}
			cov *= strength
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

// drawPlanets paints every planet that is up and not lost in the sky.
func (s *Sky) drawPlanets(img *image.RGBA, p *projection, ml *moonlight, zoom, pxPerLogical float64) {
	sunLimit := frame(s.sunAlt).starLimit
	for pl := astro.Mercury; pl < astro.NumPlanets; pl++ {
		fade := s.planetVisibility(pl, sunLimit, ml)
		if fade <= 0 {
			continue
		}
		x, y, rad, ok := s.planetOnScreen(p, pl, zoom*pxPerLogical)
		if !ok {
			continue
		}
		drawPlanet(img, x, y, rad, planetRing*zoom*pxPerLogical, fade, planetColours[pl])
	}
}

func planetTextColour(pl astro.Planet, fade float64) color.NRGBA {
	// Names are lighter than the discs so they read on the dark sky.
	c := lerp3(planetColours[pl], white, 0.25)
	return color.NRGBA{R: uint8(c[0]), G: uint8(c[1]), B: uint8(c[2]), A: uint8(0xff * fade)}
}

// planetNameObjects writes each planet's name beside it, on the side that is
// clear, and keeps later text off the planet's disc. Planets choose their
// places before the stars do, brightest first, so a star's name gives way to
// a planet's and never the other way round.
func (r *renderer) planetNameObjects(p *projection, pl *placer) []fyne.CanvasObject {
	s := r.sky
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	zoom := math.Pow(100/s.view.FOV, 0.25)

	type cand struct {
		planet    astro.Planet
		x, y, rad float64
		fade      float64
	}
	var cands []cand
	for i := astro.Mercury; i < astro.NumPlanets; i++ {
		fade := s.planetVisibility(i, sunLimit, ml)
		if fade < 0.3 {
			continue
		}
		x, y, rad, ok := s.planetOnScreen(p, i, zoom)
		if !ok || x < 0 || y < 0 || x > pl.w || y > pl.h {
			continue
		}
		cands = append(cands, cand{i, x, y, rad, fade})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		return s.planets[cands[i].planet].Magnitude < s.planets[cands[j].planet].Magnitude
	})

	// The discs and their rings are taken first, so no name lands on one.
	for _, c := range cands {
		pl.reserve(c.x, c.y, c.rad+planetRing*zoom+1)
	}
	var objs []fyne.CanvasObject
	for _, c := range cands {
		txt := canvas.NewText(c.planet.String(), planetTextColour(c.planet, c.fade))
		txt.TextSize = 13
		txt.TextStyle = fyne.TextStyle{Bold: true}
		ms := txt.MinSize()
		tw, th := float64(ms.Width), float64(ms.Height)
		// Places round the planet, nearest first and then a little further
		// out, so that a planet on the horizon, with the grid's degrees and the
		// compass letters about it, still finds room for its name.
		var spots [][2]float64
		for _, reach := range []float64{1, 2.4} {
			gap := (c.rad + planetRing*zoom + 4) * reach
			d := gap * 0.75
			spots = append(spots, [][2]float64{
				{c.x + gap, c.y - th/2},
				{c.x - gap - tw, c.y - th/2},
				{c.x + d, c.y - d - th},
				{c.x - d - tw, c.y - d - th},
				{c.x + d, c.y + d},
				{c.x - d - tw, c.y + d},
				{c.x - tw/2, c.y - gap - th},
				{c.x - tw/2, c.y + gap},
			}...)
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
		pl.addName(txt, selection{kind: selPlanet, planet: c.planet})
		objs = append(objs, txt)
	}
	return objs
}

// pickPlanet returns the planet whose disc, ring or a little beyond is under
// (x, y), the nearest first, or -1.
func (s *Sky) pickPlanet(p *projection, x, y, zoom float64) astro.Planet {
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	best, bestD := astro.Planet(-1), math.Inf(1)
	for pl := astro.Mercury; pl < astro.NumPlanets; pl++ {
		if s.planetVisibility(pl, sunLimit, ml) <= 0.05 {
			continue
		}
		px, py, rad, ok := s.planetOnScreen(p, pl, zoom)
		if !ok {
			continue
		}
		d := math.Hypot(x-px, y-py)
		if d <= math.Max(10, rad+planetRing*zoom+3) && d < bestD {
			best, bestD = pl, d
		}
	}
	return best
}

func (s *Sky) planetInfo(pl astro.Planet) []string {
	st := s.planets[pl]
	lines := []string{
		pl.String(),
		fmt.Sprintf("Magnitude %.1f, %.2f AU from the Earth, %.2f AU from the Sun", st.Magnitude, st.Distance, st.SunDist),
		fmt.Sprintf("RA %s  Dec %s (of date)", FormatRA(st.RA), FormatDec(st.Dec)),
		altAzText(st.alt, st.az),
	}
	return lines
}

// Planet reports where a planet appears at the displayed time and place:
// its apparent altitude and azimuth in degrees and its visual magnitude.
func (s *Sky) Planet(p astro.Planet) (alt, az, mag float64) {
	st := s.planets[p]
	return st.alt, st.az, st.Magnitude
}
