package skyview

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"planetarium/internal/astro"
	"planetarium/internal/night"
	"planetarium/internal/timeinput"
)

// A target on tonight's list is a selection: a star, planet, Messier object or
// the Moon. Things that never rise or set (the Sun, a constellation) can't be
// listed, since a list is for finding out when to look.

// listable says whether sel can go on tonight's list.
func (s *Sky) listable(sel selection) bool {
	switch sel.kind {
	case selStar:
		return sel.star >= 0 && sel.star < len(s.stars)
	case selMoon, selPlanet:
		return true
	case selMessier:
		return sel.messier >= 0 && sel.messier < len(s.messier)
	}
	return false
}

func (s *Sky) tonightIndex(sel selection) int {
	for i, t := range s.tonight {
		if t == sel {
			return i
		}
	}
	return -1
}

// TonightAction is the words on the card's list button for the selection: what
// pressing it would do. It is empty when the selection can't go on the list.
func (s *Sky) TonightAction() string {
	if !s.listable(s.selected) {
		return ""
	}
	if s.tonightIndex(s.selected) >= 0 {
		return "Remove from tonight"
	}
	return "Add to tonight"
}

// ToggleTonight puts the selected object on tonight's list, or takes it off if
// it is already there, and says so to the function set with SetOnTonight.
func (s *Sky) ToggleTonight() {
	sel := s.selected
	if !s.listable(sel) {
		return
	}
	name := s.titleOf(sel)
	added := s.tonightIndex(sel) < 0
	if added {
		s.tonight = append(s.tonight, sel)
	} else {
		s.removeTonight(s.tonightIndex(sel))
	}
	s.Refresh()
	if s.onTonight != nil {
		s.onTonight(added, name)
	}
}

func (s *Sky) removeTonight(i int) {
	s.tonight = append(s.tonight[:i:i], s.tonight[i+1:]...)
}

// RemoveTonight takes the entry with the given ID (as in a TonightRow) off the
// list.
func (s *Sky) RemoveTonight(id int) {
	if id < 0 || id >= len(s.tonight) {
		return
	}
	name := s.titleOf(s.tonight[id])
	s.removeTonight(id)
	s.Refresh()
	if s.onTonight != nil {
		s.onTonight(false, name)
	}
}

// SelectTonight makes the entry with the given ID the selected object, so its
// card shows.
func (s *Sky) SelectTonight(id int) {
	if id < 0 || id >= len(s.tonight) {
		return
	}
	s.selected = s.tonight[id]
	s.Refresh()
}

// SetOnTonight says what to do when something is added to or taken off the
// list: it is given which and the thing's name.
func (s *Sky) SetOnTonight(fn func(added bool, name string)) { s.onTonight = fn }

// TonightCount is how many targets are on the list.
func (s *Sky) TonightCount() int { return len(s.tonight) }

// titleOf is the name a target goes by: the first line of its card.
func (s *Sky) titleOf(sel selection) string {
	switch sel.kind {
	case selStar:
		return s.starInfo(sel.star)[0]
	case selMessier:
		return s.messier[sel.messier].Label()
	case selPlanet:
		return sel.planet.String()
	case selMoon:
		return "Moon"
	}
	return ""
}

// detailOf says what a target is, briefly.
func (s *Sky) detailOf(sel selection) string {
	switch sel.kind {
	case selStar:
		return fmt.Sprintf("Star, magnitude %.1f", s.stars[sel.star].Mag)
	case selMessier:
		m := s.messier[sel.messier]
		d := fmt.Sprintf("%s, magnitude %.1f", m.TypeName(), m.Mag)
		if sz := m.Size(); sz != "" {
			d += ", " + sz + " across"
		}
		if m.Mag > faintLimit {
			d += " (needs a telescope)"
		}
		return d
	case selPlanet:
		return fmt.Sprintf("Planet, magnitude %.1f", s.planets[sel.planet].Magnitude)
	case selMoon:
		return fmt.Sprintf("%.0f%% lit, %s", s.moonLit*100, astro.MoonPhaseName(s.moonLit, s.moonWaxing))
	}
	return ""
}

// Window is the stretch of the night the observer will be out, as two times of
// day. The night runs from noon to noon, so a time before noon is after
// midnight: 21:00 to 00:30 is from nine in the evening to half past midnight
// the next morning.
type Window struct {
	FromHour, FromMinute int
	ToHour, ToMinute     int
}

// ParseWindow reads a window from two times of day written HH:MM. It must end
// after it starts, counting from noon.
func ParseWindow(from, to string) (Window, error) {
	var w Window
	var err error
	if w.FromHour, w.FromMinute, err = timeinput.ParseClock(from); err != nil {
		return Window{}, fmt.Errorf("window start: %w", err)
	}
	if w.ToHour, w.ToMinute, err = timeinput.ParseClock(to); err != nil {
		return Window{}, fmt.Errorf("window end: %w", err)
	}
	if w.sinceNoon(w.FromHour, w.FromMinute) >= w.sinceNoon(w.ToHour, w.ToMinute) {
		return Window{}, fmt.Errorf("window: %s does not come after %s, counting the night from noon to noon", w.ToText(), w.FromText())
	}
	return w, nil
}

func (Window) sinceNoon(h, m int) int { return (h*60 + m - 12*60 + 24*60) % (24 * 60) }

// FromText and ToText write the ends of the window as HH:MM.
func (w Window) FromText() string { return fmt.Sprintf("%02d:%02d", w.FromHour, w.FromMinute) }
func (w Window) ToText() string   { return fmt.Sprintf("%02d:%02d", w.ToHour, w.ToMinute) }

// span is the window on the night that starts at noon at start, in loc.
func (w Window) span(start time.Time, loc *time.Location) (from, to time.Time) {
	at := func(h, m int) time.Time {
		y, mo, d := start.In(loc).Date()
		t := time.Date(y, mo, d, h, m, 0, 0, loc)
		if t.Before(start) {
			t = time.Date(y, mo, d+1, h, m, 0, 0, loc)
		}
		return t
	}
	return at(w.FromHour, w.FromMinute), at(w.ToHour, w.ToMinute)
}

// SetWindow limits the best views on tonight's list to the window.
func (s *Sky) SetWindow(w Window) { s.window = &w }

// ClearWindow goes back to looking for best views between dusk and dawn.
func (s *Sky) ClearWindow() { s.window = nil }

// ObservingWindow returns the window set, and whether there is one.
func (s *Sky) ObservingWindow() (Window, bool) {
	if s.window == nil {
		return Window{}, false
	}
	return *s.window, true
}

// TonightRow is one target of the list as it stands on the night shown.
type TonightRow struct {
	ID     int       // for RemoveTonight and SelectTonight
	Name   string    // e.g. "M31 Andromeda Galaxy"
	Detail string    // what it is and how bright
	Moves  string    // when it rises and sets in the night, e.g. "Rises 21:37, sets Tue 12:24"
	Best   string    // its highest point in the span, e.g. "76.2° at 19:46"
	BestAt time.Time // when that is; zero if it isn't above the horizon then
	Up     bool      // it gets above the horizon in the span

	// The Moon at the best view, for judging whether moonlight will wash the
	// target out. Moon says it in words and is empty when there is no best
	// view or the target is the Moon itself.
	Moon       string
	MoonUp     bool    // the Moon's upper edge is above the horizon then
	MoonSep    float64 // degrees from the target to the Moon's centre
	MoonAlt    float64 // the Moon's apparent altitude then, degrees
	MoonLitPct float64 // how much of the Moon is lit then, per cent
}

// Tonight is the list worked out for the night the sky is showing (local noon
// to noon) at the place set.
type Tonight struct {
	Start, End time.Time // the night
	From, To   time.Time // between these the best views are looked for
	Windowed   bool      // they are the observing window; if not, dusk and dawn
	Place      string    // the place's name and position, as in the sky's caption
	Zone       string    // the time zone every time is written in
	Rows       []TonightRow
}

// Tonight works out each target's rise, set and best view for the night shown,
// looking for the best view in the observing window if one is set and between
// the end of civil twilight and its start if not. Targets that get above the horizon come first, in the order of their best
// views, the others after them in the order they were added.
func (s *Sky) Tonight() Tonight {
	start, end := night.Window(s.when, s.loc)
	t := Tonight{Start: start, End: end, Windowed: s.window != nil, Place: s.label, Zone: s.loc.String()}
	var from, to time.Time
	if s.window != nil {
		from, to = s.window.span(start, s.loc)
	}
	type item struct {
		row TonightRow
		up  bool
	}
	var items []item
	for id, sel := range s.tonight {
		tr, ok := s.trackOf(sel)
		if !ok {
			continue
		}
		var p night.Passage
		if t.Windowed {
			p = night.ComputePassageIn(s.when, s.site, s.loc, tr, from, to)
		} else {
			p = night.ComputePassage(s.when, s.site, s.loc, tr)
		}
		t.From, t.To = p.DarkStart, p.DarkEnd
		clock := passageClock(p, s.loc)
		row := TonightRow{ID: id, Name: s.titleOf(sel), Detail: s.detailOf(sel), Moves: movesText(p, clock)}
		if p.Peak.Alt >= 0 {
			row.Up, row.BestAt = true, p.Peak.Time
			if sel.kind != selMoon {
				s.moonAt(&row, tr)
			}
			row.Best = fmt.Sprintf("%.1f° at %s", p.Peak.Alt, clock(p.Peak.Time))
			switch {
			case p.Peak.Where == night.AtStart && t.Windowed:
				row.Best += ", as your window opens, then sinking"
			case p.Peak.Where == night.AtEnd && t.Windowed:
				row.Best += ", as your window closes, still rising"
			case p.Peak.Where == night.AtStart:
				row.Best += ", as it gets dark, then sinking"
			case p.Peak.Where == night.AtEnd:
				row.Best += ", at dawn, still rising"
			}
		} else if t.Windowed {
			row.Best = "Not above the horizon in your window"
		} else {
			row.Best = "Not above the horizon tonight"
		}
		items = append(items, item{row, row.Up})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.up != b.up {
			return a.up
		}
		return a.up && a.row.BestAt.Before(b.row.BestAt)
	})
	for _, it := range items {
		t.Rows = append(t.Rows, it.row)
	}
	return t
}

// moonAt fills in the Moon's part of a row at the row's best view: how far it
// is from the target, how high it is and how much of it is lit.
func (s *Sky) moonAt(row *TonightRow, tr night.Track) {
	jd := astro.JulianDate(row.BestAt)
	ra, dec, _ := tr.Position(jd)
	moonRA, moonDec, dist := astro.MoonEquatorial(jd)
	moonRA, moonDec = astro.Topocentric(moonRA, moonDec, dist, astro.LST(jd, s.site.Lon), s.site.Lat)
	alt, _, _ := astro.MoonHorizontal(jd, s.site)
	radius := astro.MoonRadius(dist)
	lit, _, _ := astro.MoonPhase(jd)
	row.MoonSep = separation(ra, dec, moonRA, moonDec)
	row.MoonAlt = astro.ApparentCentre(alt, radius)
	row.MoonUp = row.MoonAlt+radius >= 0
	row.MoonLitPct = lit * 100
	if row.MoonUp {
		row.Moon = fmt.Sprintf("Moon %.0f° away, %.0f° up, %.0f%% lit", row.MoonSep, row.MoonAlt, row.MoonLitPct)
	} else {
		row.Moon = fmt.Sprintf("Moon is down then (%.0f%% lit)", row.MoonLitPct)
	}
}

// movesText says when a passage rises and sets, in time order.
func movesText(p night.Passage, clock func(time.Time) string) string {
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
			return "Above the horizon all night"
		}
		return "Below the horizon all night"
	}
	var parts []string
	for i, e := range events {
		w := e.verb + " " + clock(e.at)
		if i == 0 {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		parts = append(parts, w)
	}
	return strings.Join(parts, ", ")
}
