package skyview

import (
	"fmt"
	"math"

	"planetarium/internal/astro"
	"planetarium/internal/find"
)

// Visibility says how much of something found is above the horizon.
type Visibility int

const (
	Above  Visibility = iota // all of it
	Partly                   // a constellation that straddles the horizon
	Below                    // none of it
)

// Reveal is what turning to something found came to.
type Reveal struct {
	Label  string     // what was found: "Mizar", "Lyra"
	Alt    float64    // apparent altitude of it, or of the middle of a constellation, degrees
	Vis    Visibility // whether it is above the horizon
	Hidden bool       // above the horizon but lost in the Sun's or Moon's light
	// BelowLimit is set for a star fainter than the limiting magnitude, which
	// is therefore not drawn; Mag is its magnitude and Limit the limit.
	BelowLimit bool
	Mag, Limit float64
}

// Reveal turns the view to put what was found in the middle of the window and
// opens its card. The field of view stays as it is, except that a constellation
// that wouldn't fit is given room. Something that is wholly below the horizon
// can't be put in the middle, so the view turns to face the way it lies, at the
// usual height, and the result says it is below.
func (s *Sky) Reveal(m find.Match) (Reveal, bool) {
	var dir [3]float64
	r := Reveal{Label: m.Label}
	v := s.view
	switch m.Kind {
	case find.Star:
		if m.Index < 0 || m.Index >= len(s.stars) {
			return Reveal{}, false
		}
		st := s.stars[m.Index]
		jd := astro.JulianDate(s.when)
		alt, az, up := starAltAz(st, jd, astro.LST(jd, s.site.Lon), s.site.Lat)
		dir = direction(alt, az)
		s.selected = selection{kind: selStar, star: m.Index}
		if up {
			ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
			r.Hidden = s.skyVisibility(st.Mag, dir, frame(s.sunAlt).starLimit, ml) <= 0.05
		}
		if s.beyondLimit(st.Mag) {
			r.BelowLimit, r.Mag, r.Limit = true, st.Mag, s.LimitingMagnitude()
		}
		r.Vis = visibility(up)
	case find.Sun:
		dir = s.sunDir
		s.selected = selection{kind: selSun}
		r.Vis = visibility(s.sunApp >= 0)
	case find.Moon:
		dir = s.moonDir
		s.selected = selection{kind: selMoon}
		r.Vis = visibility(s.moonApp >= 0)
	case find.Planet:
		if m.Index < 0 || m.Index >= int(astro.NumPlanets) {
			return Reveal{}, false
		}
		pl := astro.Planet(m.Index)
		dir = s.planets[pl].dir
		s.selected = selection{kind: selPlanet, planet: pl}
		r.Vis = visibility(s.planets[pl].alt >= 0)
		if s.planets[pl].alt >= 0 {
			ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
			r.Hidden = s.planetVisibility(pl, frame(s.sunAlt).starLimit, ml) <= 0.05
		}
	case find.Messier:
		if m.Index < 0 || m.Index >= len(s.messier) || m.Index >= len(s.messierPos) {
			return Reveal{}, false
		}
		pos := s.messierPos[m.Index]
		dir = pos.dir
		s.selected = selection{kind: selMessier, messier: m.Index}
		r.Vis = visibility(pos.up)
		if pos.up {
			ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
			r.Hidden = s.messierVisibility(m.Index, frame(s.sunAlt).starLimit, ml) <= 0.05
		}
	case find.Constellation:
		fig := s.figureFor(m.Index)
		if fig == nil {
			return Reveal{}, false
		}
		var sum [3]float64
		up, n := 0, 0
		for _, l := range fig.lines {
			for _, d := range l {
				for i := range sum {
					sum[i] += d[i]
				}
				if d[2] >= 0 {
					up++
				}
				n++
			}
		}
		norm := math.Sqrt(sum[0]*sum[0] + sum[1]*sum[1] + sum[2]*sum[2])
		dir = fig.dir
		if n > 0 && norm > 1e-6*float64(n) {
			dir = [3]float64{sum[0] / norm, sum[1] / norm, sum[2] / norm}
		}
		switch {
		case n == 0 || up == 0:
			r.Vis = Below
		case up == n:
			r.Vis = Above
		default:
			r.Vis = Partly
		}
		if r.Vis != Below {
			v.FOV = math.Max(v.FOV, s.fovToFit(fig, dir))
		}
		s.selected = s.completed(selection{kind: selConstellation, con: m.Index})
	default:
		return Reveal{}, false
	}
	r.Alt = math.Asin(math.Max(-1, math.Min(1, dir[2]))) * 180 / math.Pi
	v.Az = math.Atan2(dir[0], dir[1]) * 180 / math.Pi
	if r.Vis == Below {
		// There is nothing to centre on down there; face its way with the
		// horizon where it usually sits.
		v.Alt = DefaultView().Alt
	} else {
		v.Alt = r.Alt
	}
	s.view = v.Clamped()
	s.Refresh()
	return r, true
}

func visibility(up bool) Visibility {
	if up {
		return Above
	}
	return Below
}

// fovToFit is the field of view that holds all of a figure with some margin
// when it is centred on dir.
func (s *Sky) fovToFit(fig *figureLabel, dir [3]float64) float64 {
	widest := 0.0
	for _, l := range fig.lines {
		for _, d := range l {
			widest = math.Max(widest, math.Acos(math.Max(-1, math.Min(1, d[0]*dir[0]+d[1]*dir[1]+d[2]*dir[2]))))
		}
	}
	return s.fovToHold(widest)
}

// fovToHold is the field of view that holds a circle of the given angular
// radius in radians, with some margin, when it is centred.
func (s *Sky) fovToHold(widest float64) float64 {
	// The window is wider than tall; the circle has to fit the short way.
	aspect := 0.7
	if sz := s.Size(); sz.Width > 0 && sz.Height > 0 {
		aspect = math.Min(1, float64(sz.Height)/float64(sz.Width))
	}
	const margin = 1.25
	if widest >= math.Pi/2 {
		return maxFOV
	}
	return 4 * math.Atan(margin*math.Tan(widest/2)/aspect) * 180 / math.Pi
}

// brightestIn finds the brightest star with a Bayer letter or Flamsteed number
// in the constellation with the given abbreviation, or -1.
func (s *Sky) brightestIn(abbr string) int {
	best := -1
	for i, st := range s.stars {
		if st.Con == abbr && (best < 0 || st.Mag < s.stars[best].Mag) {
			best = i
		}
	}
	return best
}

// figureFor returns the figure belonging to the constellation name at index.
func (s *Sky) figureFor(index int) *figureLabel {
	for i := range s.figureLabels {
		if s.figureLabels[i].index == index {
			return &s.figureLabels[i]
		}
	}
	return nil
}

func (s *Sky) constellationInfo() []string {
	c := s.names[s.selected.con]
	lines := []string{c.Name, fmt.Sprintf("Abbreviation %s, genitive %s", c.Abbr, c.Genitive)}
	if c.English != "" && c.English != c.Name {
		lines = append(lines, "Known as the "+c.English)
	}
	if b := s.selected.bright; b >= 0 {
		name := s.stars[b].Proper
		if name == "" {
			name = s.designation(b)
		}
		lines = append(lines, fmt.Sprintf("Brightest star: %s, magnitude %.2f", name, s.stars[b].Mag))
	}
	jd := astro.JulianDate(s.when)
	ra, dec := astro.Precess(c.Centre.RA, c.Centre.Dec, jd)
	alt, az := astro.Horizontal(ra, dec, astro.LST(jd, s.site.Lon), s.site.Lat)
	lines = append(lines, fmt.Sprintf("Middle of it: RA %s  Dec %s (J2000)", FormatRA(c.Centre.RA), FormatDec(c.Centre.Dec)),
		"Middle of it: "+lowerFirst(altAzText(astro.Apparent(alt), az)))
	if fig := s.figureFor(s.selected.con); fig != nil {
		up, n := 0, 0
		for _, l := range fig.lines {
			for _, d := range l {
				n++
				if d[2] >= 0 {
					up++
				}
			}
		}
		switch {
		case up == n && n > 0:
			lines = append(lines, "All of its figure is above the horizon")
		case up == 0:
			lines = append(lines, "Its figure is below the horizon")
		default:
			lines = append(lines, "Part of its figure is below the horizon")
		}
	}
	return lines
}

func lowerFirst(s string) string {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return s
	}
	return string(s[0]+('a'-'A')) + s[1:]
}

// Describe says in a sentence what turning to the thing came to and, where it
// is below the horizon or can't be seen, why not. when is the time shown, as
// the caption writes it.
func (r Reveal) Describe(when string) string {
	switch r.Vis {
	case Below:
		return fmt.Sprintf("%s is below the horizon at %s (%.1f° down), so it can't be seen now. Its card is open.", r.Label, when, -r.Alt)
	case Partly:
		return fmt.Sprintf("Showing %s: part of its figure is below the horizon at %s.", r.Label, when)
	}
	msg := fmt.Sprintf("Showing %s, %.1f° above the horizon.", r.Label, r.Alt)
	if r.Hidden {
		msg += " The sky is too bright to see it at this time."
	}
	if r.BelowLimit {
		msg += fmt.Sprintf(" At magnitude %.2f it is fainter than your limit of %.1f, so it isn't drawn.", r.Mag, r.Limit)
	}
	return msg
}
