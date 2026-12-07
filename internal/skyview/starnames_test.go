package skyview

import (
	"math"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

func properStar(t *testing.T, s *Sky, name string) (hr int, mag float64) {
	t.Helper()
	for _, st := range s.stars {
		if st.Proper == name {
			return st.HR, st.Mag
		}
	}
	t.Fatalf("no star called %s", name)
	return 0, 0
}

// orionNight is Orion high in the south on the test night.
func orionNight(t *testing.T, v View) *Sky {
	t.Helper()
	s := newTestSky(t)
	withConstellations(t, s)
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	s.SetView(v)
	return s
}

func TestStarNameLimitGrowsAsYouZoomIn(t *testing.T) {
	near(t, "widest", starNameLimit(maxFOV), 1.5, 1e-9)
	near(t, "closest", starNameLimit(minFOV), 6.5, 1e-9)
	prev := starNameLimit(maxFOV)
	for fov := maxFOV; fov >= minFOV; fov -= 4 {
		l := starNameLimit(fov)
		if l < prev {
			t.Errorf("limit fell from %.2f to %.2f at %v°", prev, l, fov)
		}
		prev = l
	}
	// At the opening view the first-magnitude and second-magnitude stars are in.
	if l := starNameLimit(100); l < 2 || l > 3 {
		t.Errorf("limit at 100° = %.2f", l)
	}
}

func TestBrightStarsAreNamedBesideThem(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	p := newProjection(s.View(), 1000, 700)
	objs := textObjects(s)
	for _, name := range []string{"Betelgeuse", "Rigel", "Aldebaran", "Sirius", "Capella"} {
		txt := objs[name]
		if txt == nil {
			t.Errorf("%s has no name written", name)
			continue
		}
		hr, _ := properStar(t, s, name)
		a := s.altAz(t, hr)
		sx, sy, _ := p.project(direction(a[0], a[1]))
		x0, y0 := float64(txt.Position().X), float64(txt.Position().Y)
		x1, y1 := x0+float64(txt.MinSize().Width), y0+float64(txt.MinSize().Height)
		if sx >= x0 && sx <= x1 && sy >= y0 && sy <= y1 {
			t.Errorf("%s is written over its star", name)
		}
		d := math.Hypot(sx-math.Max(x0, math.Min(sx, x1)), sy-math.Max(y0, math.Min(sy, y1)))
		if d > 20 {
			t.Errorf("%s is %.0f px from its star", name, d)
		}
	}
}

func TestFainterNamesComeInAsYouZoom(t *testing.T) {
	// Tabit (Pi3 Orionis, magnitude 3.2) is too faint to name across the sky
	// and is named once zoomed in on it.
	_, mag := properStar(t, newTestSky(t), "Tabit")
	if mag < 3 || mag > 3.4 {
		t.Fatalf("Tabit is magnitude %.2f", mag)
	}
	if textObjects(orionNight(t, View{Az: 150, Alt: 50, FOV: 160}))["Tabit"] != nil {
		t.Error("Tabit named in the widest view")
	}
	if textObjects(orionNight(t, View{Az: 165, Alt: 40, FOV: 30}))["Tabit"] == nil {
		t.Error("Tabit not named at 30°")
	}
	// The widest view stays uncluttered.
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	n := 0
	for name := range textObjects(s) {
		for _, st := range s.stars {
			if st.Proper == name {
				n++
			}
		}
	}
	if n < 5 || n > 25 {
		t.Errorf("%d star names in the widest view", n)
	}
}

func TestStarNamesAvoidAllOtherText(t *testing.T) {
	for _, v := range []View{{Az: 150, Alt: 50, FOV: 160}, {Az: 180, Alt: 22, FOV: 100}, {Az: 165, Alt: 40, FOV: 30}, {Az: 170, Alt: 30, FOV: 8}} {
		s := orionNight(t, v)
		r := s.CreateRenderer()
		r.Layout(fyne.NewSize(1000, 700))
		var texts []*canvas.Text
		for _, o := range r.Objects() {
			if txt, ok := o.(*canvas.Text); ok {
				texts = append(texts, txt)
			}
		}
		for i, a := range texts {
			for _, b := range texts[i+1:] {
				if a.Position().X < b.Position().X+b.MinSize().Width && b.Position().X < a.Position().X+a.MinSize().Width &&
					a.Position().Y < b.Position().Y+b.MinSize().Height && b.Position().Y < a.Position().Y+a.MinSize().Height {
					t.Errorf("view %+v: %q overlaps %q", v, a.Text, b.Text)
				}
			}
		}
	}
}

func TestStarNamesFollowTheSwitch(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	if !s.StarNames() {
		t.Fatal("star names should start on")
	}
	s.SetStarNames(false)
	if s.StarNames() {
		t.Fatal("star names should be off")
	}
	objs := textObjects(s)
	for _, name := range []string{"Betelgeuse", "Rigel", "Sirius"} {
		if objs[name] != nil {
			t.Errorf("%s still named with star names off", name)
		}
	}
	if objs["Orion"] == nil {
		t.Error("constellation names went with the star names")
	}
	s.SetStarNames(true)
	s.SetFigures(false)
	if textObjects(s)["Betelgeuse"] == nil {
		t.Error("star names went with the constellation names")
	}
}

func TestStarNamesFadeWithTheStars(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	// Midday: no stars, so no names.
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	for _, name := range []string{"Betelgeuse", "Rigel", "Sirius", "Capella"} {
		if textObjects(s)[name] != nil {
			t.Errorf("%s named by day", name)
		}
	}
}

func TestNamesNotWrittenOnTheGround(t *testing.T) {
	// The horizon crosses the view, so some stars are just above it.
	s := orionNight(t, View{Az: 150, Alt: 5, FOV: 60})
	p := newProjection(s.View(), 1000, 700)
	isName := map[string]bool{}
	for _, st := range s.stars {
		if st.Proper != "" {
			isName[st.Proper] = true
		}
	}
	for _, l := range s.figureLabels {
		isName[l.name] = true
	}
	n := 0
	for name, txt := range textObjects(s) {
		if !isName[name] {
			continue
		}
		n++
		bottom := float64(txt.Position().Y + txt.MinSize().Height)
		for _, x := range []float64{float64(txt.Position().X), float64(txt.Position().X + txt.MinSize().Width)} {
			if p.horizonTerm(x, bottom) < 0 {
				t.Errorf("%q reaches below the horizon", name)
			}
		}
	}
	if n == 0 {
		t.Error("no names in the view")
	}
}
