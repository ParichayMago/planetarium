package skyview

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2/driver/desktop"

	"planetarium/internal/astro"
	"planetarium/internal/night"
)

// track says where the selected star, planet or Moon is at any moment, for
// working out when it rises and sets. It is false for anything else.
func (s *Sky) track() (night.Track, bool) {
	switch s.selected.kind {
	case selStar:
		st := s.stars[s.selected.star]
		return night.Track{Position: func(jd float64) (float64, float64, float64) {
			ra, dec := astro.Precess(st.RA, st.Dec, jd)
			return ra, dec, 0
		}}, true
	case selPlanet:
		pl := s.selected.planet
		return night.Track{Position: func(jd float64) (float64, float64, float64) {
			st := astro.PlanetPosition(pl, jd)
			return st.RA, st.Dec, 0
		}}, true
	case selMoon:
		site := s.site
		return night.Track{Position: func(jd float64) (float64, float64, float64) {
			ra, dec, dist := astro.MoonEquatorial(jd)
			ra, dec = astro.Topocentric(ra, dec, dist, astro.LST(jd, site.Lon), site.Lat)
			return ra, dec, astro.MoonRadius(dist)
		}}, true
	}
	return night.Track{}, false
}

// passageInfo is the lines on the selected object's card that say when it
// rises, crosses the meridian and sets in the night shown (noon to noon). The
// scan is kept until the night, the place or the selection changes.
func (s *Sky) passageInfo() []string {
	tr, ok := s.track()
	if !ok {
		return nil
	}
	start, _ := night.Window(s.when, s.loc)
	key := fmt.Sprintf("%v %d %v %s", s.selected, start.Unix(), s.site, s.loc)
	if key != s.passageKey {
		p := night.ComputePassage(s.when, s.site, s.loc, tr)
		s.passageKey, s.passageText, s.passagePeak = key, passageLines(p, s.loc), p.Peak
	}
	return s.passageText
}

// passageLines writes a passage as card lines. Times are in loc and carry the
// weekday when they fall on a day after the night's evening, as in the night
// list.
func passageLines(p night.Passage, loc *time.Location) []string {
	evening := p.Start.In(loc)
	clock := func(t time.Time) string {
		lt := t.In(loc)
		if y, m, d := lt.Date(); y != evening.Year() || m != evening.Month() || d != evening.Day() {
			return lt.Format("Mon 15:04")
		}
		return lt.Format("15:04")
	}
	lines := []string{"Night of " + evening.Format("Mon 2 Jan") + " (noon to noon)"}

	type event struct {
		verb string
		at   time.Time
	}
	var events []event
	for _, t := range p.Rises {
		events = append(events, event{"rises", t})
	}
	for _, t := range p.Sets {
		events = append(events, event{"sets", t})
	}
	sort.Slice(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })
	if len(events) == 0 {
		if p.UpAtStart {
			lines = append(lines, "Above the horizon all night: no rise or set")
		} else {
			lines = append(lines, "Below the horizon all night: no rise or set")
		}
	} else {
		var parts []string
		for _, e := range events {
			parts = append(parts, e.verb+" "+clock(e.at))
		}
		lines = append(lines, upperFirst(strings.Join(parts, ", ")))
	}

	var transits []string
	for _, t := range p.Transits {
		where := fmt.Sprintf("%.1f° above the horizon", t.Alt)
		if t.Alt < 0 {
			where = fmt.Sprintf("%.1f° below the horizon", -t.Alt)
		}
		transits = append(transits, clock(t.Time)+", "+where)
	}
	if len(transits) > 0 {
		lines = append(lines, "Transits "+strings.Join(transits, "; "))
	}
	return append(lines, bestViewLine(p, clock))
}

// bestViewLine says how high the thing gets between dusk and dawn and when,
// which is when it is best placed for looking at. Something that is already
// going down when it gets dark is best at once, and says so; so is something
// still climbing at dawn.
func bestViewLine(p night.Passage, clock func(time.Time) string) string {
	span := clock(p.DarkStart) + " to " + clock(p.DarkEnd)
	pk := p.Peak
	if pk.Alt < 0 {
		return "Not above the horizon tonight (" + span + ")"
	}
	line := fmt.Sprintf("Best view tonight: %.1f° at %s", pk.Alt, clock(pk.Time))
	switch pk.Where {
	case night.AtStart:
		return line + ", as it gets dark, then sinking (" + span + ")"
	case night.AtEnd:
		return line + ", at dawn, still rising (" + span + ")"
	}
	return line + " (" + span + ")"
}

func upperFirst(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-('a'-'A')) + s[1:]
}

// bestViewTime is the moment of the selection's best view tonight, which the
// last line of its card gives. It is false when the card has no such line or
// the selection never gets above the horizon.
func (s *Sky) bestViewTime() (time.Time, bool) {
	if len(s.passageInfo()) == 0 || s.passagePeak.Alt < 0 {
		return time.Time{}, false
	}
	return s.passagePeak.Time, true
}

// cardLink is the line of the card that takes the clock to a moment when
// clicked, with where it is on the widget.
type cardLink struct {
	box   textBox
	label string
	at    time.Time
}

func (l *cardLink) contains(x, y float64) bool {
	return l != nil && x >= float64(l.box.pos.X) && x <= float64(l.box.pos.X+l.box.size.Width) &&
		y >= float64(l.box.pos.Y) && y <= float64(l.box.pos.Y+l.box.size.Height)
}

// SetOnJump says what to do when a link on the card is clicked: show the
// moment it names, and say why. Without it the sky just moves its own time.
func (s *Sky) SetOnJump(fn func(label string, t time.Time)) { s.onJump = fn }

// followLink acts on a click at (x, y) if it is on the card's link, and says
// whether it was.
func (s *Sky) followLink(x, y float64) bool {
	l := s.cardLink
	if !l.contains(x, y) {
		return false
	}
	if s.onJump != nil {
		s.onJump(l.label, l.at)
	} else {
		s.SetTime(l.at)
	}
	return true
}

// MouseIn, MouseMoved and MouseOut turn the pointer into a hand over the
// card's link.
func (s *Sky) MouseIn(e *desktop.MouseEvent) { s.MouseMoved(e) }
func (s *Sky) MouseMoved(e *desktop.MouseEvent) {
	s.overLink = s.cardLink.contains(float64(e.Position.X), float64(e.Position.Y))
}
func (s *Sky) MouseOut() { s.overLink = false }

// Cursor is a pointing hand over the card's link.
func (s *Sky) Cursor() desktop.Cursor {
	if s.overLink {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}
