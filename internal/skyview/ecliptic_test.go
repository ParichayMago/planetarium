package skyview

import (
	"math"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

// angleToEcliptic is the least angle in degrees from direction d to the
// ecliptic, found from its points.
func angleToEcliptic(s *Sky, d [3]float64) float64 {
	best := 180.0
	for _, e := range s.eclipticLine {
		best = math.Min(best, angle(d, e))
	}
	return best
}

func dawnSky(t *testing.T) *Sky {
	s := newTestSky(t)
	s.SetTime(time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 135, Alt: 35, FOV: 110})
	return s
}

func TestPlanetsAndMoonKeepToTheEcliptic(t *testing.T) {
	s := dawnSky(t)
	for p := astro.Mercury; p < astro.NumPlanets; p++ {
		// The sample points are 2° apart, and the planets lie up to about 7° off it.
		if a := angleToEcliptic(s, s.planets[p].dir); a > 8 {
			t.Errorf("%v is %.1f° from the ecliptic", p, a)
		}
	}
	// The Moon strays up to 5.3°, and parallax can lower it by up to a degree.
	for day := 1; day <= 28; day++ {
		s.SetTime(time.Date(2026, 12, day, 18, 30, 0, 0, time.UTC))
		if a := angleToEcliptic(s, s.moonDir); a > 7.5 {
			t.Errorf("%d Dec: the Moon is %.1f° from the ecliptic", day, a)
		}
	}
	s.SetTime(time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC))
	if a := angleToEcliptic(s, s.sunDir); a > 1.5 {
		t.Errorf("the Sun is %.1f° from the ecliptic", a)
	}
}

func TestEclipticIsDrawnAsALineOfItsOwnAndSwitchesOff(t *testing.T) {
	s := dawnSky(t)
	if !s.Ecliptic() {
		t.Fatal("ecliptic off by default")
	}
	// Find a point of the line well inside the picture.
	p := newProjection(s.view, 1000, 700)
	var x, y float64
	found := false
	for i := 0; i+1 < len(s.eclipticLine) && !found; i++ {
		d := slerp(s.eclipticLine[i], s.eclipticLine[i+1], 0.5)
		if d[2] < 0.3 {
			continue
		}
		if px, py, ok := p.project(d); ok && px > 300 && px < 700 && py > 200 && py < 500 {
			x, y, found = px, py, true
		}
	}
	if !found {
		t.Fatal("no part of the ecliptic in view")
	}
	on := renderPixels(s)
	s.SetEcliptic(false)
	off := renderPixels(s)
	if s.Ecliptic() {
		t.Error("SetEcliptic(false) left it on")
	}
	// Along the line the pixels are tinted towards its amber and differ from
	// the plain sky; the sampled pixel or one beside it carries the line.
	changed := false
	for dx := -1; dx <= 1 && !changed; dx++ {
		for dy := -1; dy <= 1; dy++ {
			a, b := on.RGBAAt(int(x)+dx, int(y)+dy), off.RGBAAt(int(x)+dx, int(y)+dy)
			if a.R > b.R+40 && a.R > a.B { // amber: red rises well above blue
				changed = true
			}
		}
	}
	if !changed {
		t.Errorf("no amber line at (%.0f, %.0f): on %v, off %v", x, y, on.RGBAAt(int(x), int(y)), off.RGBAAt(int(x), int(y)))
	}
}

func eclipticLabel(s *Sky) *canvas.Text {
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	for _, o := range r.Objects() {
		if txt, ok := o.(*canvas.Text); ok && txt.Text == "Ecliptic" {
			return txt
		}
	}
	return nil
}

func TestEclipticIsNamedWhileItIsInViewAndOn(t *testing.T) {
	s := dawnSky(t)
	if eclipticLabel(s) == nil {
		t.Error("no Ecliptic label with the line across the view")
	}
	s.SetEcliptic(false)
	if eclipticLabel(s) != nil {
		t.Error("Ecliptic label with the line switched off")
	}
	// Zoomed in on empty sky away from the line.
	s.SetEcliptic(true)
	s.SetView(View{Az: 0, Alt: 60, FOV: 20})
	if eclipticLabel(s) != nil {
		t.Error("Ecliptic label with no line in view")
	}
}

func TestEclipticStaysAboveTheHorizon(t *testing.T) {
	s := dawnSky(t)
	r := s.CreateRenderer().(*renderer)
	r.size = fyne.NewSize(1000, 700)
	p := newProjection(s.view, 1000, 700)
	for _, sg := range s.eclipticSegments(&p, r.size) {
		for _, q := range [][2]float64{{sg.x0, sg.y0}, {sg.x1, sg.y1}} {
			if p.horizonTerm(q[0], q[1]) < -1e-6 {
				t.Fatalf("ecliptic segment at (%.0f, %.0f) is below the horizon", q[0], q[1])
			}
		}
	}
}
