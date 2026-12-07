package skyview

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"

	"planetarium/internal/astro"
	"planetarium/internal/find"
	"planetarium/internal/night"
)

func planetLabels(s *Sky) map[string]*canvas.Text {
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	out := map[string]*canvas.Text{}
	for _, o := range r.Objects() {
		if txt, ok := o.(*canvas.Text); ok {
			for p := astro.Mercury; p < astro.NumPlanets; p++ {
				if txt.Text == p.String() {
					out[txt.Text] = txt
				}
			}
		}
	}
	return out
}

func planetPixel(t *testing.T, s *Sky, p astro.Planet) (x, y float64) {
	t.Helper()
	proj := newProjection(s.view, 1000, 700)
	x, y, _, ok := s.planetOnScreen(&proj, p, math.Pow(100/s.view.FOV, 0.25))
	if !ok {
		t.Fatalf("%v is not on screen", p)
	}
	return x, y
}

func TestSaturnIsDrawnHighInTheSouthWithItsName(t *testing.T) {
	s := newTestSky(t) // Hexham, 2026-12-07 21:00
	s.SetView(View{Az: 200, Alt: 35, FOV: 80})
	alt, az, mag := s.Planet(astro.Saturn)
	if alt < 30 || alt > 40 || az < 190 || az > 220 || mag > 1.5 {
		t.Fatalf("Saturn at altitude %.1f° azimuth %.1f° magnitude %.1f, want high in the south and bright", alt, az, mag)
	}
	x, y := planetPixel(t, s, astro.Saturn)
	img := renderPixels(s)
	px := img.RGBAAt(int(x), int(y))
	if px.R < 0xc0 || px.R-px.B < 0x40 {
		t.Errorf("Saturn's disc is %v, want a golden colour, not a star's white", px)
	}
	if _, ok := planetLabels(s)["Saturn"]; !ok {
		t.Error("no Saturn label")
	}
}

func TestPlanetsAreDistinctFromStars(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 200, Alt: 35, FOV: 80})
	img := renderPixels(s)
	x, y := planetPixel(t, s, astro.Saturn)
	// A ring of a star-free sky round the disc: the ring is a line, not glow.
	zoom := math.Pow(100/s.view.FOV, 0.25)
	ringR := planetRadius(s.planets[astro.Saturn].Magnitude)*zoom + planetRing*zoom
	on := brightness(img, x+ringR, y)
	off := brightness(img, x+ringR+4, y)
	if on <= off+30 {
		t.Errorf("no ring round Saturn: %d on the ring, %d just outside", on, off)
	}
	// Bigger than the star of the same brightness.
	if r := planetRadius(s.planets[astro.Saturn].Magnitude); r <= float64(StarRadius(s.planets[astro.Saturn].Magnitude)) {
		t.Errorf("planet radius %.1f no bigger than a star's %.1f", r, StarRadius(s.planets[astro.Saturn].Magnitude))
	}
}

func TestEveryPlanetIsPlacedWhereTheEphemerisPutsIt(t *testing.T) {
	s := newTestSky(t)
	jd := astro.JulianDate(s.Time())
	lst := astro.LST(jd, s.site.Lon)
	for p := astro.Mercury; p < astro.NumPlanets; p++ {
		st := astro.PlanetPosition(p, jd)
		alt, az := astro.Horizontal(st.RA, st.Dec, lst, s.site.Lat)
		gotAlt, gotAz, _ := s.Planet(p)
		near(t, p.String()+" altitude", gotAlt, astro.Apparent(alt), 1e-9)
		near(t, p.String()+" azimuth", gotAz, az, 1e-9)
	}
}

func TestOnlyPlanetsAboveTheHorizonAreDrawnAndNamed(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 180, Alt: 40, FOV: 160})
	labels := planetLabels(s)
	for p := astro.Mercury; p < astro.NumPlanets; p++ {
		alt, _, _ := s.Planet(p)
		_, named := labels[p.String()]
		if up := alt >= 0; named && !up {
			t.Errorf("%v is named while %.1f° below the horizon", p, -alt)
		}
	}
	// Mercury and Venus are well down at nine in the evening.
	if _, ok := labels["Venus"]; ok {
		t.Error("Venus named though it is below the horizon")
	}
	if _, ok := labels["Saturn"]; !ok {
		t.Error("Saturn not named in a view of the whole southern sky")
	}
}

func TestPlanetsFadeInDaylightButBrightVenusStays(t *testing.T) {
	s := newTestSky(t)
	sunLimit := frame(-1).starLimit // Sun just below the horizon
	if f := s.planetVisibility(astro.Neptune, sunLimit, nil); f > 0 {
		t.Errorf("Neptune still shows at %.2f with the Sun on the horizon", f)
	}
	s.planets[astro.Venus].alt = 20
	if f := s.planetVisibility(astro.Venus, sunLimit, nil); f < 0.9 {
		t.Errorf("Venus fades to %.2f at sunset", f)
	}
}

func TestClickingAPlanetDescribesIt(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 200, Alt: 35, FOV: 80})
	x, y := planetPixel(t, s, astro.Saturn)
	s.selectAt(x+2, y, testSize)
	text := infoText(s)
	if !strings.HasPrefix(text, "Saturn\n") {
		t.Fatalf("clicking Saturn gives:\n%s", text)
	}
	st := s.planets[astro.Saturn]
	for _, want := range []string{"Magnitude", "AU from the Earth", "RA " + FormatRA(st.RA), "Dec " + FormatDec(st.Dec), "(of date)", "Altitude"} {
		if !strings.Contains(text, want) {
			t.Errorf("Saturn info lacks %q:\n%s", want, text)
		}
	}
	if s.Selected() != "Saturn" {
		t.Errorf("Selected() = %q", s.Selected())
	}
	// The ring appears round the selected planet.
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	found := false
	for _, o := range r.Objects() {
		if c, ok := o.(*canvas.Circle); ok && c.StrokeColor == ringCol {
			found = true
		}
	}
	if !found {
		t.Error("no selection ring round Saturn")
	}
}

func TestClickingAPlanetsNameSelectsIt(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 200, Alt: 35, FOV: 80})
	lbl := planetLabels(s)["Saturn"]
	if lbl == nil {
		t.Fatal("no Saturn label")
	}
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	ms := lbl.MinSize()
	s.selectAt(float64(lbl.Position().X+ms.Width/2), float64(lbl.Position().Y+ms.Height/2), testSize)
	if s.Selected() != "Saturn" {
		t.Errorf("clicking the name selects %q", s.Selected())
	}
}

func TestFindingAPlanet(t *testing.T) {
	s := newTestSky(t)
	res, ok := s.Reveal(find.Match{Kind: find.Planet, Index: int(astro.Saturn), Label: "Saturn"})
	if !ok {
		t.Fatal("Reveal(Saturn) failed")
	}
	alt, az, _ := s.Planet(astro.Saturn)
	near(t, "reported altitude", res.Alt, alt, 0.5)
	if res.Vis != Above || res.Hidden {
		t.Errorf("Saturn visibility %v hidden %v, want above and visible", res.Vis, res.Hidden)
	}
	near(t, "view azimuth", math.Mod(s.View().Az-az+540, 360)-180, 0, 1e-6)
	if s.Selected() != "Saturn" {
		t.Errorf("Selected() = %q", s.Selected())
	}

	s.SetTime(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	if res, _ := s.Reveal(find.Match{Kind: find.Planet, Index: int(astro.Venus), Label: "Venus"}); res.Vis != Below {
		t.Errorf("Venus visibility %v at nine in the evening, want below the horizon", res.Vis)
	}
}

func TestCardsSayWhenTheSelectionRisesTransitsAndSets(t *testing.T) {
	s := newTestSky(t) // Hexham, 2026-12-07 21:00 UTC, the night of Mon 7 Dec
	for _, c := range []struct {
		name string
		sel  selection
	}{
		{"Jupiter", selection{kind: selPlanet, planet: astro.Jupiter}},
		{"Mars", selection{kind: selPlanet, planet: astro.Mars}},
		{"Saturn", selection{kind: selPlanet, planet: astro.Saturn}},
		{"Moon", selection{kind: selMoon}},
		{"Betelgeuse", selection{kind: selStar, star: hrIndex(t, s, 2061)}},
	} {
		s.selected = c.sel
		text := infoText(s)
		for _, want := range []string{"Night of Mon 7 Dec (noon to noon)", "Transits ", "° above the horizon"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s card lacks %q:\n%s", c.name, want, text)
			}
		}
		if !strings.Contains(text, "ises ") && !strings.Contains(text, "ets ") && !strings.Contains(text, "all night") {
			t.Errorf("%s card says nothing of rising or setting:\n%s", c.name, text)
		}
	}

	// Jupiter and Mars are still down at 21:00 and come up later in the night.
	for _, p := range []astro.Planet{astro.Jupiter, astro.Mars} {
		s.selected = selection{kind: selPlanet, planet: p}
		var rises string
		for _, l := range s.Info() {
			if strings.Contains(l, "ises ") {
				rises = l
			}
		}
		if rises == "" {
			t.Fatalf("%v has no rise line:\n%s", p, infoText(s))
		}
		if alt, _, _ := s.Planet(p); alt >= 0 {
			t.Fatalf("%v is up at 21:00 (%.1f°)", p, alt)
		}
	}

	// Saturn is up all evening: the card gives times that agree with where it is.
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	if text := infoText(s); !strings.Contains(text, "Sets ") && !strings.Contains(text, "ets Tue") {
		t.Errorf("Saturn's card has no set time:\n%s", text)
	}
}

func hrIndex(t *testing.T, s *Sky, hr int) int {
	t.Helper()
	for i, st := range s.stars {
		if st.HR == hr {
			return i
		}
	}
	t.Fatalf("no star HR %d", hr)
	return -1
}

func TestPassageTimesFollowTheNightShownAndThePlace(t *testing.T) {
	s := newTestSky(t)
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	first := infoText(s)

	// Later in the same night, and after midnight, the night is the same.
	s.SetTime(time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC))
	if got := infoText(s); !strings.Contains(got, "Night of Mon 7 Dec") {
		t.Errorf("at 03:00 on the 8th the card gives:\n%s", got)
	}
	// The next evening it has moved to the next night, a few minutes earlier.
	s.SetTime(time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC))
	next := infoText(s)
	if !strings.Contains(next, "Night of Tue 8 Dec") || next == first {
		t.Errorf("next night's card:\n%s", next)
	}
	// A place elsewhere has its own times, in its own zone.
	sydney := astro.Site{Lat: -33.87, Lon: 151.21}
	loc, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Skip("no zone database")
	}
	s.SetPlace(sydney, "Sydney", loc)
	s.SetTime(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)) // 21:00 in Sydney
	if got := infoText(s); !strings.Contains(got, "Night of Tue 8 Dec") || got == next {
		t.Errorf("Sydney card:\n%s", got)
	}
}

func TestPassageLinesCases(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 12, 7, 12, 0, 0, 0, loc)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, loc) }
	p := night.Passage{Start: start, End: start.Add(24 * time.Hour)}

	p.UpAtStart = true
	if got := strings.Join(passageLines(p, loc)[:2], "|"); got != "Night of Mon 7 Dec (noon to noon)|Above the horizon all night: no rise or set" {
		t.Errorf("circumpolar: %q", got)
	}
	p.UpAtStart = false
	if got := strings.Join(passageLines(p, loc)[:2], "|"); !strings.HasSuffix(got, "Below the horizon all night: no rise or set") {
		t.Errorf("never up: %q", got)
	}

	p.Rises = []time.Time{at(22, 25)}
	p.Sets = []time.Time{at(12, 5), at(9, 47).Add(24 * time.Hour)}
	p.Transits = []night.Transit{{Time: at(23, 10), Alt: 36.34}, {Time: at(5, 0).Add(24 * time.Hour), Alt: -4}}
	got := passageLines(p, loc)
	if strings.Join(got[1:4], "|") != "Sets 12:05|Rises 22:25|Sets Tue 09:47" {
		t.Errorf("event lines %q", got[1:4])
	}
	if got[4] != "Transits 23:10, 36.3° above the horizon; Tue 05:00, 4.0° below the horizon" {
		t.Errorf("transit line %q", got[4])
	}
}

func TestCardGivesTheBestViewTonight(t *testing.T) {
	s := newTestSky(t) // Hexham, 21:00 on Mon 7 Dec
	// Saturn is highest at its transit in the evening.
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	if got := infoText(s); !strings.Contains(got, "Best view tonight: 35.9° at 19:36 (16:") {
		t.Errorf("Saturn:\n%s", got)
	}
	// Jupiter is up only late, and best before dawn: the same as its transit.
	s.selected = selection{kind: selPlanet, planet: astro.Jupiter}
	if got := infoText(s); !strings.Contains(got, "Best view tonight: 48.3° at Tue 04:59 (") {
		t.Errorf("Jupiter:\n%s", got)
	}
	// The Moon is a thin crescent that sets before it is dark and is not up
	// until after dawn.
	s.selected = selection{kind: selMoon}
	if got := infoText(s); !strings.Contains(got, "Not above the horizon tonight (") {
		t.Errorf("Moon:\n%s", got)
	}
	// Vega has already passed the meridian by dusk, so its best view is at dusk.
	vega := hrIndex(t, s, 7001)
	s.selected = selection{kind: selStar, star: vega}
	got := infoText(s)
	if !strings.Contains(got, "as it gets dark, then sinking") {
		t.Errorf("Vega:\n%s", got)
	}
	var transit, best string
	for _, l := range s.Info() {
		if strings.HasPrefix(l, "Transits ") {
			transit = l
		}
		if strings.HasPrefix(l, "Best view") {
			best = l
		}
	}
	if transit == "" || best == "" {
		t.Fatalf("Vega's card lacks a transit or best view line:\n%s", got)
	}
}

func TestBestViewLines(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 12, 7, 12, 0, 0, 0, loc)
	p := night.Passage{Start: start, End: start.Add(24 * time.Hour),
		DarkStart: start.Add(4*time.Hour + 26*time.Minute), DarkEnd: start.Add(19*time.Hour + 35*time.Minute)}
	line := func(pk night.Peak) string {
		p.Peak = pk
		lines := passageLines(p, loc)
		return lines[len(lines)-1]
	}
	for _, c := range []struct {
		pk   night.Peak
		want string
	}{
		{night.Peak{Time: start.Add(7*time.Hour + 36*time.Minute), Alt: 35.94, Where: night.Inside}, "Best view tonight: 35.9° at 19:36 (16:26 to Tue 07:35)"},
		{night.Peak{Time: p.DarkStart, Alt: 25.5, Where: night.AtStart}, "Best view tonight: 25.5° at 16:26, as it gets dark, then sinking (16:26 to Tue 07:35)"},
		{night.Peak{Time: p.DarkEnd, Alt: 12.04, Where: night.AtEnd}, "Best view tonight: 12.0° at Tue 07:35, at dawn, still rising (16:26 to Tue 07:35)"},
		{night.Peak{Time: p.DarkStart, Alt: -3, Where: night.AtStart}, "Not above the horizon tonight (16:26 to Tue 07:35)"},
	} {
		if got := line(c.pk); got != c.want {
			t.Errorf("got %q\nwant %q", got, c.want)
		}
	}
}

// linkOfKind lays the card out and returns its first link of a kind.
func linkOfKind(t *testing.T, s *Sky, kind linkKind) *cardLink {
	t.Helper()
	laidOut(s)
	for _, l := range s.cardLinkBoxes {
		if l.kind == kind {
			return l
		}
	}
	t.Fatalf("the card has no link of kind %d:\n%s", kind, infoText(s))
	return nil
}

// cardLinkCentre is the middle of the card's best-view link.
func cardLinkCentre(t *testing.T, s *Sky) (x, y float64) {
	t.Helper()
	b := linkOfKind(t, s, linkBest).box
	return float64(b.pos.X + b.size.Width/2), float64(b.pos.Y + b.size.Height/2)
}

func TestClickingTheBestViewTimeShowsTheSkyThen(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 135, Alt: 40, FOV: 100})
	s.selected = selection{kind: selPlanet, planet: astro.Jupiter}
	if alt, _, _ := s.Planet(astro.Jupiter); alt >= 0 {
		t.Fatalf("Jupiter is up at 21:00")
	}
	var gotLabel string
	var gotTime time.Time
	s.SetOnJump(func(label string, at time.Time) {
		gotLabel, gotTime = label, at
		s.SetTime(at)
	})
	x, y := cardLinkCentre(t, s)
	s.Tapped(&fyne.PointEvent{Position: fyne.NewPos(float32(x), float32(y))})

	want := time.Date(2026, 12, 8, 4, 59, 0, 0, time.UTC)
	if !gotTime.Equal(want) || gotLabel != "Jupiter at its best" {
		t.Errorf("jumped to %v as %q, want %v as %q", gotTime, gotLabel, want, "Jupiter at its best")
	}
	if !s.Time().Equal(want) {
		t.Errorf("sky shows %v", s.Time())
	}
	if s.Selected() != "Jupiter" {
		t.Errorf("selected %q after the jump, want Jupiter", s.Selected())
	}
	// Jupiter is where the card said it would be: 48.3° up, in the south.
	alt, az, _ := s.Planet(astro.Jupiter)
	near(t, "Jupiter's altitude then", alt, 48.3, 0.1)
	if az < 170 || az > 190 {
		t.Errorf("Jupiter's azimuth then is %.1f°, want about south", az)
	}
	// And the card still reads the same night, with the link still there.
	if got := infoText(s); !strings.Contains(got, "Best view tonight: 48.3° at Tue 04:59") {
		t.Errorf("card after the jump:\n%s", got)
	}
	laidOut(s)
	if l := linkOfKind(t, s, linkBest); !l.at.Equal(want) {
		t.Errorf("link after the jump: %+v", l)
	}
}

func TestBestViewLinkDefaultsToMovingTheSkyAndIgnoresOtherClicks(t *testing.T) {
	s := newTestSky(t)
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	x, y := cardLinkCentre(t, s)
	b := linkOfKind(t, s, linkBest).box
	// A click on the card's title is not a link.
	if s.followLink(float64(b.pos.X+10), 22) {
		t.Error("followed a link from the card's title")
	}
	if !s.Time().Equal(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)) {
		t.Fatalf("time moved to %v", s.Time())
	}
	if !s.followLink(x, y) {
		t.Fatal("click on the link not followed")
	}
	if want := time.Date(2026, 12, 7, 19, 36, 0, 0, time.UTC); !s.Time().Equal(want) {
		t.Errorf("sky shows %v, want %v", s.Time(), want)
	}
	// The pointer is a hand over it and an arrow elsewhere.
	laidOut(s)
	s.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(float32(x), float32(y))}})
	if s.Cursor() != desktop.PointerCursor {
		t.Error("no hand over the link")
	}
	s.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(5, 400)}})
	if s.Cursor() != desktop.DefaultCursor {
		t.Error("hand away from the link")
	}
}

func TestNoLinkWhenThereIsNothingToGoTo(t *testing.T) {
	s := newTestSky(t)
	for _, sel := range []selection{{kind: selSun}, {kind: selNone}} {
		s.selected = sel
		laidOut(s)
		if len(s.cardLinkBoxes) != 0 {
			t.Errorf("selection %v has links:\n%s", sel.kind, infoText(s))
		}
	}
	// The Moon is a crescent that is down all the dark hours: it can be
	// followed to its rising and setting, but has no best view to go to.
	s.selected = selection{kind: selMoon}
	laidOut(s)
	var rise, set, best int
	for _, l := range s.cardLinkBoxes {
		switch l.kind {
		case linkRise:
			rise++
		case linkSet:
			set++
		case linkBest:
			best++
		}
	}
	if rise != 1 || set != 1 || best != 0 {
		t.Errorf("Moon links: %d rises, %d sets, %d best:\n%s", rise, set, best, infoText(s))
	}
}

func TestClickingVenusRisingShowsItOnTheHorizon(t *testing.T) {
	s := newTestSky(t) // Hexham, 21:00 on Mon 7 Dec, with Venus well below the horizon
	s.SetView(View{Az: 180, Alt: 22, FOV: 100})
	s.selected = selection{kind: selPlanet, planet: astro.Venus}
	var gotLabel string
	s.SetOnJump(func(label string, at time.Time) {
		gotLabel = label
		s.SetTime(at)
	})
	l := linkOfKind(t, s, linkRise)
	if !strings.HasPrefix(infoText(s), "Venus\n") {
		t.Fatalf("card:\n%s", infoText(s))
	}
	x, y := float64(l.box.pos.X+l.box.size.Width/2), float64(l.box.pos.Y+l.box.size.Height/2)
	if !s.followLink(x, y) {
		t.Fatal("click on the rise time not followed")
	}
	if gotLabel != "Venus rising" || !s.Time().Equal(l.at) {
		t.Errorf("jumped as %q to %v, want Venus rising at %v", gotLabel, s.Time(), l.at)
	}
	if s.Selected() != "Venus" {
		t.Errorf("selected %q", s.Selected())
	}
	// It is on the horizon, in the east-south-east before dawn, and the view
	// has turned to face that way with the horizon along the bottom.
	alt, az, _ := s.Planet(astro.Venus)
	if math.Abs(alt) > 0.15 {
		t.Errorf("Venus is %.2f° from the horizon at its rising", alt)
	}
	if az < 100 || az > 130 {
		t.Errorf("Venus rises at azimuth %.1f°, want about south-east of east", az)
	}
	v := s.View()
	near(t, "view azimuth", math.Mod(v.Az-az+540, 360)-180, 0, 1e-6)
	near(t, "view altitude", v.Alt, 22, 1e-9)
	near(t, "field of view", v.FOV, 100, 1e-9)
	// And drawn there, named and coloured, in the middle of the window by the horizon.
	proj := newProjection(s.view, 1000, 700)
	px, py, _, ok := s.planetOnScreen(&proj, astro.Venus, 1)
	if !ok {
		t.Fatal("Venus is not on screen")
	}
	if math.Abs(px-500) > 1 || py < 450 || py > 650 {
		t.Errorf("Venus at (%.0f, %.0f), want in the middle of the window just above its bottom", px, py)
	}
	if proj.horizonTerm(px, py+30) >= 0 || proj.horizonTerm(px, py-30) <= 0 {
		t.Error("the horizon is not in view round Venus")
	}
	if _, ok := planetLabels(s)["Venus"]; !ok {
		t.Error("Venus not named at its rising")
	}
	px2 := renderPixels(s).RGBAAt(int(px), int(py))
	if px2.R < 0xd0 || px2.G < 0xc0 {
		t.Errorf("pixel at Venus is %v, want a cream disc", px2)
	}
}

func TestClickingSettingTurnsTheViewToWhereItGoesDown(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 20, Alt: 50, FOV: 40})
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	l := linkOfKind(t, s, linkSet)
	if !s.followLink(float64(l.box.pos.X+2), float64(l.box.pos.Y+2)) {
		t.Fatal("click on the set time not followed")
	}
	if !s.Time().Equal(l.at) {
		t.Errorf("sky shows %v, want %v", s.Time(), l.at)
	}
	alt, az, _ := s.Planet(astro.Saturn)
	if math.Abs(alt) > 0.15 {
		t.Errorf("Saturn is %.2f° up at its setting", alt)
	}
	if az < 265 || az > 285 {
		t.Errorf("Saturn sets at azimuth %.1f°, want north of west", az)
	}
	v := s.View()
	near(t, "view azimuth", math.Mod(v.Az-az+540, 360)-180, 0, 1e-6)
	// A narrower field of view keeps the horizon in view by tilting less.
	near(t, "view altitude", v.Alt, 0.22*40, 1e-9)
	near(t, "field of view", v.FOV, 40, 1e-9)
	proj := newProjection(s.view, 1000, 700)
	px, py, _, ok := s.planetOnScreen(&proj, astro.Saturn, 1)
	if !ok || proj.horizonTerm(px, py+30) >= 0 {
		t.Errorf("Saturn at (%.0f, %.0f) ok %v with the horizon not just below it", px, py, ok)
	}
}

// Whatever is clicked at its rising or setting is on the horizon, and drawn.
func TestEveryListedRiseAndSetIsOnTheHorizonAndDrawn(t *testing.T) {
	s := newTestSky(t)
	hexham := s.site
	sydney := astro.Site{Lat: -33.87, Lon: 151.21}
	loc, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Skip("no zone database")
	}
	type target struct {
		name string
		sel  selection
	}
	targets := []target{{"Moon", selection{kind: selMoon}}}
	for p := astro.Mercury; p < astro.NumPlanets; p++ {
		targets = append(targets, target{p.String(), selection{kind: selPlanet, planet: p}})
	}
	for _, hr := range []int{2491, 2061, 7001, 5340, 424} { // Sirius, Betelgeuse, Vega, Arcturus, Polaris
		targets = append(targets, target{fmt.Sprintf("HR %d", hr), selection{kind: selStar, star: hrIndex(t, s, hr)}})
	}
	checked := 0
	for _, place := range []struct {
		site astro.Site
		loc  *time.Location
	}{{hexham, time.UTC}, {sydney, loc}} {
		s.SetPlace(place.site, "test", place.loc)
		for _, day := range []int{3, 11, 19, 27} {
			s.SetTime(time.Date(2026, 12, day, 21, 0, 0, 0, place.loc))
			for _, tg := range targets {
				s.selected = tg.sel
				laidOut(s)
				for i := 0; i < len(s.cardLinkBoxes); i++ {
					if s.cardLinkBoxes == nil {
						laidOut(s)
					}
					l := s.cardLinkBoxes[i]
					if l.kind == linkBest || l.kind == linkTonight {
						continue
					}
					at := s.when
					s.followLink(float64(l.box.pos.X+1), float64(l.box.pos.Y+1))
					if !s.Time().Equal(l.at) {
						t.Fatalf("%s %v: jumped to %v", tg.name, l.at, s.Time())
					}
					checked++
					where := fmt.Sprintf("%s at %v (%s, %d Dec)", tg.name, l.at.In(place.loc).Format("15:04"), l.label, day)
					switch tg.sel.kind {
					case selPlanet:
						alt := s.planets[tg.sel.planet].alt
						if math.Abs(alt) > 0.15 {
							t.Errorf("%s: %.3f° from the horizon", where, alt)
						}
						if s.planetVisibility(tg.sel.planet, faintLimit+1.5, nil) <= 0 {
							t.Errorf("%s: not drawn", where)
						}
					case selMoon:
						if top := s.moonApp + astro.MoonRadius(s.moonDist); math.Abs(top) > 0.2 {
							t.Errorf("%s: upper edge %.3f° from the horizon", where, top)
						}
					case selStar:
						jd := astro.JulianDate(l.at)
						alt, _, up := starAltAz(s.stars[tg.sel.star], jd, astro.LST(jd, place.site.Lon), place.site.Lat)
						if math.Abs(alt) > 0.15 || !up {
							t.Errorf("%s: %.3f° from the horizon, drawn %v", where, alt, up)
						}
					}
					s.SetTime(at)
					laidOut(s)
				}
			}
		}
	}
	if checked < 150 {
		t.Errorf("only %d rises and sets checked", checked)
	}
}
