package night

import (
	"math"
	"strings"
	"testing"
	"time"

	"planetarium/internal/astro"
)

var hexham = astro.Site{Lat: 54.97, Lon: -2.10}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	return loc
}

func clock(e Event, loc *time.Location) string { return e.Time.In(loc).Format("15:04") }

func minutes(s string) int {
	t, _ := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute()
}

func within(t *testing.T, name, got, want string, tolMin int) {
	t.Helper()
	if d := minutes(got) - minutes(want); d < -tolMin || d > tolMin {
		t.Errorf("%s at %s, want about %s (±%d min)", name, got, want, tolMin)
	}
}

func find(es []Event, name string) (Event, bool) {
	for _, e := range es {
		if e.Name == name {
			return e, true
		}
	}
	return Event{}, false
}

func TestWindow(t *testing.T) {
	london := zone(t, "Europe/London")
	for _, c := range []struct {
		at, start, end string
	}{
		{"2026-12-07 21:00", "2026-12-07 12:00", "2026-12-08 12:00"},
		{"2026-12-07 12:00", "2026-12-07 12:00", "2026-12-08 12:00"},
		{"2026-12-08 06:40", "2026-12-07 12:00", "2026-12-08 12:00"},
		{"2026-12-08 11:59", "2026-12-07 12:00", "2026-12-08 12:00"},
		{"2026-12-08 12:00", "2026-12-08 12:00", "2026-12-09 12:00"},
		{"2026-12-07 00:30", "2026-12-06 12:00", "2026-12-07 12:00"},
	} {
		at, _ := time.ParseInLocation("2006-01-02 15:04", c.at, london)
		s, e := Window(at, london)
		if got := s.Format("2006-01-02 15:04"); got != c.start {
			t.Errorf("%s: start %s, want %s", c.at, got, c.start)
		}
		if got := e.Format("2006-01-02 15:04"); got != c.end {
			t.Errorf("%s: end %s, want %s", c.at, got, c.end)
		}
	}
	// Over the spring change the night is 23 hours long.
	at := time.Date(2026, 3, 28, 21, 0, 0, 0, london)
	s, e := Window(at, london)
	if e.Sub(s) != 23*time.Hour {
		t.Errorf("night of 28 March lasts %v, want 23h", e.Sub(s))
	}
}

func TestHexhamDecember(t *testing.T) {
	london := zone(t, "Europe/London")
	at := time.Date(2026, 12, 7, 14, 0, 0, 0, london)
	n := Compute(at, hexham, london)

	for _, c := range []struct {
		list []Event
		name string
		want string
		tol  int
	}{
		// Worked out independently with NOAA's solar position algorithm.
		{n.Evening, "Sunset", "15:42", 2},
		{n.Evening, "Civil twilight ends", "16:27", 2},
		{n.Evening, "Nautical twilight ends", "17:14", 2},
		{n.Evening, "Astronomical twilight ends", "17:58", 2},
		{n.Morning, "Astronomical twilight begins", "06:04", 2},
		{n.Morning, "Nautical twilight begins", "06:48", 2},
		{n.Morning, "Civil twilight begins", "07:35", 2},
		{n.Morning, "Sunrise", "08:20", 2},
	} {
		e, ok := find(c.list, c.name)
		if !ok {
			t.Errorf("no %s", c.name)
			continue
		}
		within(t, c.name, clock(e, london), c.want, c.tol)
	}
	if len(n.Evening) != 4 || len(n.Morning) != 4 {
		t.Errorf("evening %d events, morning %d, want 4 and 4", len(n.Evening), len(n.Morning))
	}
	if len(n.Notes) != 0 {
		t.Errorf("unexpected notes: %v", n.Notes)
	}
	// Events come in time order, evening before morning, all inside the window.
	var all []Event
	all = append(all, n.Evening...)
	all = append(all, n.Morning...)
	for i, e := range all {
		if e.Time.Before(n.Start) || !e.Time.Before(n.End) {
			t.Errorf("%s at %v is outside the window", e.Name, e.Time)
		}
		if i > 0 && !e.Time.After(all[i-1].Time) {
			t.Errorf("%s (%v) is not after %s (%v)", e.Name, e.Time, all[i-1].Name, all[i-1].Time)
		}
		if e.Time.Second() != 0 || e.Time.Nanosecond() != 0 {
			t.Errorf("%s at %v is not on a whole minute", e.Name, e.Time)
		}
	}
}

func TestEventsHappenAtTheirAltitudes(t *testing.T) {
	london := zone(t, "Europe/London")
	for _, day := range []time.Time{
		time.Date(2026, 12, 7, 14, 0, 0, 0, london),
		time.Date(2026, 3, 20, 14, 0, 0, 0, london),
		time.Date(2026, 9, 1, 14, 0, 0, 0, london),
		time.Date(2026, 12, 16, 14, 0, 0, 0, london),
	} {
		n := Compute(day, hexham, london)
		want := map[string]float64{}
		for _, s := range append(append([]slot{}, eveningSlots...), morningSlots...) {
			want[s.name] = s.alt
		}
		for _, e := range append(append([]Event{}, n.Evening...), n.Morning...) {
			alt, _ := astro.SunHorizontal(astro.JulianDate(e.Time), hexham)
			// Rounded to the minute, the Sun can have moved up to 0.13°.
			if math.Abs(alt-want[e.Name]) > 0.15 {
				t.Errorf("%v %s: Sun at %.2f°, want %.2f°", day.Format("2 Jan"), e.Name, alt, want[e.Name])
			}
		}
		for _, e := range n.Moon {
			alt, _, dist := astro.MoonHorizontal(astro.JulianDate(e.Time), hexham)
			limb := alt + 34.0/60 + astro.MoonRadius(dist)
			if math.Abs(limb) > 0.3 {
				t.Errorf("%v %s: Moon limb %.2f° from the horizon, want 0", day.Format("2 Jan"), e.Name, limb)
			}
			rising := e.Name == "Moonrise"
			before, _, d0 := astro.MoonHorizontal(astro.JulianDate(e.Time.Add(-10*time.Minute)), hexham)
			after, _, d1 := astro.MoonHorizontal(astro.JulianDate(e.Time.Add(10*time.Minute)), hexham)
			b, a := before+astro.MoonRadius(d0), after+astro.MoonRadius(d1)
			if rising && a <= b || !rising && a >= b {
				t.Errorf("%v %s but the Moon is %s", day.Format("2 Jan"), e.Name, map[bool]string{true: "falling", false: "rising"}[rising])
			}
		}
	}
}

func TestMoonRiseAndSetAreFoundOncePerDay(t *testing.T) {
	london := zone(t, "Europe/London")
	// Over a month the Moon rises and sets nearly every day; never twice in
	// a night.
	var rises, sets int
	for d := 1; d <= 30; d++ {
		n := Compute(time.Date(2026, 12, d, 14, 0, 0, 0, london), hexham, london)
		var r, s int
		for _, e := range n.Moon {
			if e.Name == "Moonrise" {
				r++
			} else {
				s++
			}
		}
		if r > 1 || s > 1 {
			t.Errorf("%d Dec: %d rises and %d sets in one night", d, r, s)
		}
		rises, sets = rises+r, sets+s
	}
	if rises < 27 || sets < 27 {
		t.Errorf("only %d rises and %d sets in 30 nights", rises, sets)
	}
}

func TestSunsetSouthernHemisphere(t *testing.T) {
	sydney := zone(t, "Australia/Sydney")
	site := astro.Site{Lat: -33.87, Lon: 151.21}
	n := Compute(time.Date(2026, 12, 7, 14, 0, 0, 0, sydney), site, sydney)
	e, ok := find(n.Evening, "Sunset")
	if !ok {
		t.Fatal("no sunset")
	}
	within(t, "Sydney sunset", clock(e, sydney), "19:57", 2)
	if e, ok := find(n.Morning, "Sunrise"); !ok {
		t.Error("no sunrise")
	} else {
		within(t, "Sydney sunrise", clock(e, sydney), "05:38", 2)
	}
}

func TestMidsummerHasNoAstronomicalDarkness(t *testing.T) {
	london := zone(t, "Europe/London")
	lon := astro.Site{Lat: 51.5, Lon: -0.12}
	n := Compute(time.Date(2026, 6, 21, 14, 0, 0, 0, london), lon, london)
	if _, ok := find(n.Evening, "Astronomical twilight ends"); ok {
		t.Error("astronomical twilight ends in London at midsummer")
	}
	if _, ok := find(n.Morning, "Astronomical twilight begins"); ok {
		t.Error("astronomical twilight begins in London at midsummer")
	}
	if _, ok := find(n.Evening, "Sunset"); !ok {
		t.Error("no sunset")
	}
	if _, ok := find(n.Evening, "Civil twilight ends"); !ok {
		t.Error("no end of civil twilight")
	}
	found := false
	for _, note := range n.Notes {
		if strings.Contains(note, "astronomically dark") {
			found = true
		}
	}
	if !found {
		t.Errorf("no note about astronomical darkness: %v", n.Notes)
	}
	// Sunset about 21:21 BST.
	e, _ := find(n.Evening, "Sunset")
	within(t, "London sunset", clock(e, london), "21:21", 6)
}

func TestPolarDayAndNight(t *testing.T) {
	oslo := zone(t, "Europe/Oslo")
	tromso := astro.Site{Lat: 69.65, Lon: 18.96}
	summer := Compute(time.Date(2026, 6, 21, 14, 0, 0, 0, oslo), tromso, oslo)
	if len(summer.Evening) != 0 || len(summer.Morning) != 0 {
		t.Errorf("Tromsø midsummer has Sun events: %v %v", summer.Evening, summer.Morning)
	}
	if len(summer.Notes) < 4 || !strings.Contains(summer.Notes[0], "does not set") {
		t.Errorf("notes %v", summer.Notes)
	}
	winter := Compute(time.Date(2026, 12, 21, 14, 0, 0, 0, oslo), tromso, oslo)
	if _, ok := find(winter.Evening, "Sunset"); ok {
		t.Error("Tromsø has a sunset in midwinter")
	}
	joined := strings.Join(winter.Notes, " ")
	if !strings.Contains(joined, "does not rise") {
		t.Errorf("no polar night note: %v", winter.Notes)
	}
}

func TestMoonUpAllNightNote(t *testing.T) {
	// At Tromsø in midwinter the Moon can stay up (or down) for a whole day.
	oslo := zone(t, "Europe/Oslo")
	tromso := astro.Site{Lat: 69.65, Lon: 18.96}
	seen := false
	for d := 1; d <= 30 && !seen; d++ {
		n := Compute(time.Date(2026, 12, d, 14, 0, 0, 0, oslo), tromso, oslo)
		if len(n.Moon) == 0 {
			seen = true
			if !strings.Contains(strings.Join(n.Notes, " "), "all night") {
				t.Errorf("%d Dec: no Moon events and no note: %v", d, n.Notes)
			}
		}
	}
	if !seen {
		t.Skip("the Moon rose and set every day this month")
	}
}
