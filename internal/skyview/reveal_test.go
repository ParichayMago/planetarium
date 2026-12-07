package skyview

import (
	"math"
	"strings"
	"testing"
	"time"

	"planetarium/internal/find"
)

func reveal(t *testing.T, s *Sky, query string) Reveal {
	t.Helper()
	ms := find.NewIndex(s.stars, s.names).Search(query)
	if len(ms) == 0 {
		t.Fatalf("%q finds nothing", query)
	}
	r, ok := s.Reveal(ms[0])
	if !ok {
		t.Fatalf("could not reveal %q", query)
	}
	return r
}

func TestRevealPutsAStarInTheMiddleWithItsCard(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	r := reveal(t, s, "Mizar")
	if r.Vis != Above || r.Alt < 0 {
		t.Fatalf("Mizar at 23:00: %+v", r)
	}
	if s.View().FOV != 70 {
		t.Errorf("field of view changed to %v", s.View().FOV)
	}
	x, y := pixelOf(t, s, 5054)
	if math.Hypot(x-500, y-350) > 1 {
		t.Errorf("Mizar at (%.1f, %.1f), want the middle (500, 350)", x, y)
	}
	if s.Selected() != "Mizar" {
		t.Errorf("card is for %q", s.Selected())
	}
	if text := infoText(s); !strings.Contains(text, "ζ Ursae Majoris") || !strings.Contains(text, "HR 5054") {
		t.Errorf("card:\n%s", text)
	}
}

func TestRevealByDesignationAndFlamsteedNumber(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	reveal(t, s, "61 Cygni")
	if text := infoText(s); !strings.HasPrefix(text, "61 Cygni") || !strings.Contains(text, "HR 8085") {
		t.Errorf("card:\n%s", text)
	}
}

func TestRevealBelowTheHorizonSaysSo(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)) // Betelgeuse is down at noon
	r := reveal(t, s, "Betelgeuse")
	if r.Vis != Below || r.Alt >= 0 {
		t.Fatalf("%+v", r)
	}
	msg := r.Describe("Mon 7 Dec 2026, 12:00 UTC")
	for _, want := range []string{"Betelgeuse", "below the horizon", "12:00 UTC", "can't be seen"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	if !strings.Contains(infoText(s), "below the horizon") {
		t.Errorf("card doesn't say it is below the horizon:\n%s", infoText(s))
	}
	// The view faces its way with the horizon where it usually sits.
	a := s.altAz(t, 2061)
	if d := math.Abs(math.Mod(s.View().Az-a[1]+540, 360) - 180); d > 0.01 {
		t.Errorf("view az %.2f, star az %.2f", s.View().Az, a[1])
	}
	if s.View().Alt != DefaultView().Alt {
		t.Errorf("view altitude %v, want %v", s.View().Alt, DefaultView().Alt)
	}
}

func TestRevealOfSomethingFarBelowKeepsTheHorizonInPlace(t *testing.T) {
	// Antares at 21:00 is about 50° below the horizon from Hexham.
	s := newTestSky(t)
	withConstellations(t, s)
	s.SetTime(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 10, Alt: 70, FOV: 80})
	hr, _ := properStar(t, s, "Antares")
	if a := s.altAz(t, hr); a[0] > -45 {
		t.Fatalf("Antares at %.1f°: not far enough down for this test", a[0])
	}
	r := reveal(t, s, "Antares")
	if r.Vis != Below {
		t.Fatalf("%+v", r)
	}
	v := s.View()
	a := s.altAz(t, hr)
	if v.Alt != DefaultView().Alt || v.FOV != 80 {
		t.Errorf("view %+v: want altitude %v and the field of view kept", v, DefaultView().Alt)
	}
	if d := math.Abs(math.Mod(v.Az-a[1]+540, 360) - 180); d > 0.01 {
		t.Errorf("facing %.2f, Antares lies %.2f", v.Az, a[1])
	}
	// The horizon is where it is in the opening view, so the ground fills no
	// more of the window than it does there.
	groundRows := func(v View) int {
		p := newProjection(v, 1000, 700)
		n := 0
		for y := 0.0; y < 700; y++ {
			if p.horizonTerm(500, y) < 0 {
				n++
			}
		}
		return n
	}
	if got, want := groundRows(v), groundRows(View{Az: v.Az, Alt: DefaultView().Alt, FOV: 80}); got != want || got > 350 {
		t.Errorf("ground fills %d rows at the middle, want %d and under half the window", got, want)
	}
	if s.Selected() != "Antares" || !strings.Contains(infoText(s), "below the horizon") {
		t.Errorf("card:\n%s", infoText(s))
	}
}

func TestRevealByDaySaysTheSkyIsTooBright(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	// Find a bright star that is above the horizon at noon.
	var name string
	for _, st := range s.stars {
		if st.Proper != "" && st.Mag < 1.5 {
			a := s.altAz(t, st.HR)
			if a[0] > 5 {
				name = st.Proper
				break
			}
		}
	}
	if name == "" {
		t.Skip("no bright star above the horizon at noon")
	}
	r := reveal(t, s, name)
	if r.Vis != Above || !r.Hidden {
		t.Errorf("%s by day: %+v", name, r)
	}
	if msg := r.Describe("noon"); !strings.Contains(msg, "too bright") || !strings.Contains(msg, "above the horizon") {
		t.Errorf("message %q", msg)
	}
}

func TestRevealConstellationCentresAndFitsIt(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 20})
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	s.Resize(testSize)
	r := reveal(t, s, "Orion")
	if r.Vis != Above {
		t.Fatalf("Orion at 23:00: %+v", r)
	}
	if s.View().FOV <= 20 {
		t.Errorf("field of view %v, want it widened to hold Orion", s.View().FOV)
	}
	// Every point of the figure is inside the window.
	p := newProjection(s.View(), 1000, 700)
	fig := s.figureFor(findCon(t, s, "Orion"))
	for _, l := range fig.lines {
		for _, d := range l {
			if x, y, ok := p.project(d); !ok || x < 0 || x > 1000 || y < 0 || y > 700 {
				t.Fatalf("a point of Orion at (%.0f, %.0f) is out of the window", x, y)
			}
		}
	}
	text := infoText(s)
	for _, want := range []string{"Orion\n", "Abbreviation Ori, genitive Orionis", "Brightest star: Rigel, magnitude 0.12", "(J2000)", "altitude", "All of its figure is above the horizon"} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	// A zoomed-out view isn't zoomed in.
	s.SetView(View{Az: 20, Alt: 10, FOV: 150})
	reveal(t, s, "Orion")
	if s.View().FOV != 150 {
		t.Errorf("field of view %v, want 150 kept", s.View().FOV)
	}
}

func findCon(t *testing.T, s *Sky, name string) int {
	t.Helper()
	for i, n := range s.names {
		if n.Name == name {
			return i
		}
	}
	t.Fatalf("no constellation %s", name)
	return -1
}

func TestRevealConstellationBelowTheHorizon(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	// The Southern Cross never rises in Hexham.
	r := reveal(t, s, "Crux")
	if r.Vis != Below {
		t.Fatalf("Crux: %+v", r)
	}
	if msg := r.Describe("then"); !strings.Contains(msg, "Crux is below the horizon") {
		t.Errorf("message %q", msg)
	}
	if !strings.Contains(infoText(s), "figure is below the horizon") {
		t.Errorf("card:\n%s", infoText(s))
	}
}

func TestRevealConstellationPartlyUp(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	// Scorpius skims the horizon from Britain; find a time it is half up.
	found := false
	for h := 0; h < 24 && !found; h++ {
		s.SetTime(time.Date(2026, 7, 7, h, 0, 0, 0, time.UTC))
		if r := reveal(t, s, "Scorpius"); r.Vis == Partly {
			found = true
			if msg := r.Describe("then"); !strings.Contains(msg, "part of its figure is below the horizon") {
				t.Errorf("message %q", msg)
			}
			if !strings.Contains(infoText(s), "Part of its figure is below the horizon") {
				t.Errorf("card:\n%s", infoText(s))
			}
		}
	}
	if !found {
		t.Error("Scorpius never straddled the horizon in a July day")
	}
}

func TestRevealSunAndMoon(t *testing.T) {
	s := moonTestSky(t, View{Az: 0, Alt: 30, FOV: 60})
	r := reveal(t, s, "moon")
	if r.Vis != Above || s.Selected() != "Moon" {
		t.Errorf("Moon: %+v, card %q", r, s.Selected())
	}
	p := newProjection(s.View(), 1000, 700)
	if x, y, ok := p.project(s.moonDir); !ok || math.Hypot(x-500, y-350) > 1 {
		t.Errorf("Moon at (%.1f, %.1f)", x, y)
	}
	r = reveal(t, s, "sun")
	if r.Vis != Below || s.Selected() != "Sun" {
		t.Errorf("Sun at night: %+v, card %q", r, s.Selected())
	}
	if msg := r.Describe("night"); !strings.Contains(msg, "Sun is below the horizon") {
		t.Errorf("message %q", msg)
	}
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	if r = reveal(t, s, "sun"); r.Vis != Above {
		t.Errorf("Sun at noon: %+v", r)
	}
}

func TestDescribeAboveTheHorizon(t *testing.T) {
	msg := Reveal{Label: "Mizar", Alt: 61.25, Vis: Above}.Describe("x")
	if msg != "Showing Mizar, 61.2° above the horizon." && msg != "Showing Mizar, 61.3° above the horizon." {
		t.Errorf("message %q", msg)
	}
}
