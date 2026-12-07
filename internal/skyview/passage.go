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
func (s *Sky) track() (night.Track, bool) { return s.trackOf(s.selected) }

// trackOf is track for any selection.
func (s *Sky) trackOf(sel selection) (night.Track, bool) {
	switch sel.kind {
	case selStar:
		st := s.stars[sel.star]
		return night.Track{Position: func(jd float64) (float64, float64, float64) {
			ra, dec := astro.Precess(st.RA, st.Dec, jd)
			return ra, dec, 0
		}}, true
	case selMessier:
		if i := sel.messier; i >= 0 && i < len(s.messier) {
			m := s.messier[i]
			return night.Track{Position: func(jd float64) (float64, float64, float64) {
				ra, dec := astro.Precess(m.Pos.RA, m.Pos.Dec, jd)
				return ra, dec, 0
			}}, true
		}
	case selPlanet:
		pl := sel.planet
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
		s.passageKey = key
		s.passageText, s.passageLinks = passageContent(p, s.loc)
	}
	return s.passageText
}

// linkKind says what clicking a line of the card does.
type linkKind int

const (
	linkBest    linkKind = iota // show the sky at the best view
	linkRise                    // show the sky at a rising, facing the horizon where it comes up
	linkSet                     // the same at a setting
	linkTonight                 // add the selection to tonight's list, or take it off
)

// passageLink marks a line of a passage as one that takes the clock to a moment.
type passageLink struct {
	line int // index in the passage's lines
	kind linkKind
	at   time.Time
}

// passageLines writes a passage as card lines. Times are in loc and carry the
// weekday when they fall on a day after the night's evening, as in the night
// list.
func passageLines(p night.Passage, loc *time.Location) []string {
	lines, _ := passageContent(p, loc)
	return lines
}

// passageClock writes a time of the night p covers as it is in the lists: the
// clock time in loc, with the weekday when it falls after the night's evening.
func passageClock(p night.Passage, loc *time.Location) func(time.Time) string {
	evening := p.Start.In(loc)
	return func(t time.Time) string {
		lt := t.In(loc)
		if y, m, d := lt.Date(); y != evening.Year() || m != evening.Month() || d != evening.Day() {
			return lt.Format("Mon 15:04")
		}
		return lt.Format("15:04")
	}
}

// passageContent is passageLines with the lines that name a moment to go to.
func passageContent(p night.Passage, loc *time.Location) ([]string, []passageLink) {
	evening := p.Start.In(loc)
	clock := passageClock(p, loc)
	lines := []string{"Night of " + evening.Format("Mon 2 Jan") + " (noon to noon)"}
	var links []passageLink

	type event struct {
		verb string
		kind linkKind
		at   time.Time
	}
	var events []event
	for _, t := range p.Rises {
		events = append(events, event{"Rises", linkRise, t})
	}
	for _, t := range p.Sets {
		events = append(events, event{"Sets", linkSet, t})
	}
	sort.Slice(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })
	if len(events) == 0 {
		if p.UpAtStart {
			lines = append(lines, "Above the horizon all night: no rise or set")
		} else {
			lines = append(lines, "Below the horizon all night: no rise or set")
		}
	}
	for _, e := range events {
		links = append(links, passageLink{len(lines), e.kind, e.at})
		lines = append(lines, e.verb+" "+clock(e.at))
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
	if p.Peak.Alt >= 0 {
		links = append(links, passageLink{len(lines), linkBest, p.Peak.Time})
	}
	return append(lines, bestViewLine(p, clock)), links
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

// cardLinks are the lines of the selection's card that name a moment, with
// their indices moved to a card of n lines, whose last lines are the passage.
func (s *Sky) cardLinks(n int) []passageLink {
	if _, ok := s.track(); !ok || len(s.passageInfo()) == 0 {
		return nil
	}
	links := make([]passageLink, len(s.passageLinks))
	for i, l := range s.passageLinks {
		l.line += n - len(s.passageText)
		links[i] = l
	}
	return links
}

// cardLink is a line of the card that takes the clock to a moment when
// clicked, with where it is on the widget.
type cardLink struct {
	box   textBox
	label string
	kind  linkKind
	at    time.Time
}

func (l *cardLink) contains(x, y float64) bool {
	return x >= float64(l.box.pos.X) && x <= float64(l.box.pos.X+l.box.size.Width) &&
		y >= float64(l.box.pos.Y) && y <= float64(l.box.pos.Y+l.box.size.Height)
}

func (s *Sky) linkAt(x, y float64) *cardLink {
	for _, l := range s.cardLinkBoxes {
		if l.contains(x, y) {
			return l
		}
	}
	return nil
}

// SetOnJump says what to do when a link on the card is clicked: show the
// moment it names, and say why. Without it the sky just moves its own time.
func (s *Sky) SetOnJump(fn func(label string, t time.Time)) { s.onJump = fn }

// followLink acts on a click at (x, y) if it is on one of the card's links,
// and says whether it was. A rising or setting turns the view to face where the
// thing is then, with the horizon in view.
func (s *Sky) followLink(x, y float64) bool {
	l := s.linkAt(x, y)
	if l == nil {
		return false
	}
	if l.kind == linkTonight {
		s.ToggleTonight()
		return true
	}
	if l.kind != linkBest {
		s.faceHorizonAt(l.at)
	}
	if s.onJump != nil {
		s.onJump(l.label, l.at)
	} else {
		s.SetTime(l.at)
	}
	return true
}

// horizonViewAlt is how high, as a fraction of the field of view, the middle
// of the view is put to show the horizon along the bottom: the default view's.
const horizonViewAlt = 0.22

// faceHorizonAt turns the view to the way the selection lies at t, tilted to
// keep the horizon in the window. The field of view stays as it is.
func (s *Sky) faceHorizonAt(t time.Time) {
	tr, ok := s.track()
	if !ok {
		return
	}
	jd := astro.JulianDate(t)
	ra, dec, _ := tr.Position(jd)
	_, az := astro.Horizontal(ra, dec, astro.LST(jd, s.site.Lon), s.site.Lat)
	s.view = View{Az: az, Alt: horizonViewAlt * s.view.FOV, FOV: s.view.FOV, Inverted: s.view.Inverted}.Clamped()
}

// MouseIn, MouseMoved and MouseOut turn the pointer into a hand over the
// card's links.
func (s *Sky) MouseIn(e *desktop.MouseEvent) { s.MouseMoved(e) }
func (s *Sky) MouseMoved(e *desktop.MouseEvent) {
	s.overLink = s.linkAt(float64(e.Position.X), float64(e.Position.Y)) != nil
}
func (s *Sky) MouseOut() { s.overLink = false }

// Cursor is a pointing hand over a link on the card.
func (s *Sky) Cursor() desktop.Cursor {
	if s.overLink {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}
