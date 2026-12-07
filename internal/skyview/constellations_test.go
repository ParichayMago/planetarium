package skyview

import (
	"bytes"
	"math"
	"os"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/catalog"
)

func withConstellations(t *testing.T, s *Sky) {
	t.Helper()
	open := func(name string) *os.File {
		f, err := os.Open("../../data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	figs, err := catalog.ParseFigures(open("constellations.lines.json"))
	if err != nil {
		t.Fatal(err)
	}
	names, err := catalog.ParseConstellationNames(open("constellations.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.SetConstellations(figs, names)
}

func constellationTestSky(t *testing.T) *Sky {
	t.Helper()
	s := newTestSky(t)
	withConstellations(t, s)
	// Orion is up in the south in the evening at the new year.
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 180, Alt: 40, FOV: 90})
	return s
}

func textObjects(s *Sky) map[string]*canvas.Text {
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	out := map[string]*canvas.Text{}
	for _, o := range r.Objects() {
		if txt, ok := o.(*canvas.Text); ok {
			out[txt.Text] = txt
		}
	}
	return out
}

func TestFiguresToggle(t *testing.T) {
	s := constellationTestSky(t)
	if !s.Figures() {
		t.Fatal("figures should start on")
	}
	on := renderPixels(s)
	s.SetFigures(false)
	if s.Figures() {
		t.Fatal("figures should be off")
	}
	if bytes.Equal(on.Pix, renderPixels(s).Pix) {
		t.Error("switching the figures off changed nothing")
	}
}

func TestFiguresDoNotDisturbTheGrid(t *testing.T) {
	// With figures off the picture is the one a sky with no figures draws.
	s := constellationTestSky(t)
	s.SetFigures(false)
	bare := newTestSky(t)
	bare.SetTime(s.Time())
	bare.SetView(s.View())
	if !bytes.Equal(renderPixels(s).Pix, renderPixels(bare).Pix) {
		t.Error("figures off still changes the picture")
	}
}

func TestConstellationNamesFollowTheSwitch(t *testing.T) {
	s := constellationTestSky(t)
	if _, ok := textObjects(s)["Orion"]; !ok {
		t.Fatal("no Orion label with Orion in view")
	}
	s.SetFigures(false)
	if _, ok := textObjects(s)["Orion"]; ok {
		t.Error("Orion label still there with figures off")
	}
}

func TestConstellationNameSitsOnItsConstellation(t *testing.T) {
	s := constellationTestSky(t)
	txt := textObjects(s)["Orion"]
	if txt == nil {
		t.Fatal("no Orion label")
	}
	// Betelgeuse (HR 2061) is in Orion, and so should be within a few degrees of the name.
	az := s.altAz(t, 2061)
	p := newProjection(s.View(), 1000, 700)
	bx, by, ok := p.project(direction(az[0], az[1]))
	if !ok {
		t.Fatal("Betelgeuse not projectable")
	}
	cx := float64(txt.Position().X + txt.MinSize().Width/2)
	cy := float64(txt.Position().Y + txt.MinSize().Height/2)
	if d := math.Hypot(bx-cx, by-cy); d > 150 {
		t.Errorf("Orion label %.0f px from Betelgeuse, want it on the constellation", d)
	}
}

func TestConstellationNamesNotBelowHorizonOrOffScreen(t *testing.T) {
	s := constellationTestSky(t)
	s.SetView(View{Az: 0, Alt: 20, FOV: 60}) // facing north: Orion is behind
	if _, ok := textObjects(s)["Orion"]; ok {
		t.Error("Orion labelled while behind the viewer")
	}
	for name, txt := range textObjects(s) {
		if txt.Position().X < 0 || txt.Position().X+txt.MinSize().Width > 1000 {
			t.Errorf("%q runs off the side of the view", name)
		}
	}
}

func TestConstellationNamesDoNotOverlap(t *testing.T) {
	s := constellationTestSky(t)
	s.SetView(View{Az: 180, Alt: 45, FOV: 160})
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	var names []*canvas.Text
	for _, o := range r.Objects() {
		if txt, ok := o.(*canvas.Text); ok && txt.TextStyle.Italic {
			names = append(names, txt)
		}
	}
	if len(names) < 5 {
		t.Fatalf("only %d names in a wide view", len(names))
	}
	for i, a := range names {
		for _, b := range names[i+1:] {
			if a.Position().X < b.Position().X+b.MinSize().Width && b.Position().X < a.Position().X+a.MinSize().Width &&
				a.Position().Y < b.Position().Y+b.MinSize().Height && b.Position().Y < a.Position().Y+a.MinSize().Height {
				t.Errorf("%q overlaps %q", a.Text, b.Text)
			}
		}
	}
}

func TestFiguresFadeOutByDay(t *testing.T) {
	s := constellationTestSky(t)
	if v := figureVisibility(-30); v != 1 {
		t.Errorf("visibility at night = %v, want 1", v)
	}
	if v := figureVisibility(20); v != 0 {
		t.Errorf("visibility by day = %v, want 0", v)
	}
	// Midday 2026-12-07 in Hexham: no names, and the picture is the same with the figures off.
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	if _, ok := textObjects(s)["Orion"]; ok {
		t.Error("constellation name drawn by day")
	}
	day := renderPixels(s)
	s.SetFigures(false)
	if !bytes.Equal(day.Pix, renderPixels(s).Pix) {
		t.Error("figures drawn by day")
	}
}

func TestFigureLinesStopAtTheHorizon(t *testing.T) {
	p := newProjection(View{Az: 180, Alt: 20, FOV: 120}, 1000, 700)
	// One line from 30° up to 30° down, due south.
	lines := [][][3]float64{{direction(30, 180), direction(-30, 180)}}
	n := 0
	figureSegments(&p, lines, func(x0, y0, x1, y1 float64) {
		n++
		for _, q := range [][2]float64{{x0, y0}, {x1, y1}} {
			if p.horizonTerm(q[0], q[1]) < -1e-6 {
				t.Errorf("piece reaches (%.1f, %.1f), below the horizon", q[0], q[1])
			}
		}
	})
	if n == 0 {
		t.Fatal("nothing drawn")
	}
	// The last piece ends on the horizon.
	var lastY float64
	figureSegments(&p, lines, func(_, _, _, y1 float64) { lastY = y1 })
	_, hy, _ := p.project(direction(0, 180))
	near(t, "end of line", lastY, hy, 0.01)

	// A line wholly below the horizon draws nothing.
	figureSegments(&p, [][][3]float64{{direction(-10, 170), direction(-20, 190)}}, func(_, _, _, _ float64) {
		t.Error("piece drawn below the horizon")
	})
}

func TestFigureLinesFollowTheGreatCircle(t *testing.T) {
	// A long line is broken into short pieces so that it bends with the
	// projection instead of being cut straight across it.
	p := newProjection(View{Az: 180, Alt: 45, FOV: 140}, 1000, 700)
	a, b := direction(60, 120), direction(60, 240)
	n := 0
	figureSegments(&p, [][][3]float64{{a, b}}, func(x0, y0, x1, y1 float64) {
		n++
		if math.Hypot(x1-x0, y1-y0) > 120 {
			t.Errorf("piece is %.0f px long", math.Hypot(x1-x0, y1-y0))
		}
	})
	// The arc is about 52°, so at most 2° a piece takes at least 26.
	if n < 26 {
		t.Errorf("only %d pieces for a 52° line", n)
	}
}

func TestFiguresAreDrawnNextToTheirStars(t *testing.T) {
	// Orion's belt: the line from Alnitak (HR 1948) to Alnilam (HR 1903) is drawn.
	s := constellationTestSky(t)
	with := renderPixels(s)
	s.SetFigures(false)
	without := renderPixels(s)
	a1, a2 := s.altAz(t, 1948), s.altAz(t, 1903)
	p := newProjection(s.View(), 1000, 700)
	x1, y1, _ := p.project(direction(a1[0], a1[1]))
	x2, y2, _ := p.project(direction(a2[0], a2[1]))
	// Look half way between the two stars, a little way from either.
	mx, my := (x1+x2)/2, (y1+y2)/2
	changed := false
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if brightness(with, mx+float64(dx), my+float64(dy)) != brightness(without, mx+float64(dx), my+float64(dy)) {
				changed = true
			}
		}
	}
	if !changed {
		t.Errorf("no line between Alnitak and Alnilam at (%.0f, %.0f)", mx, my)
	}
}

// southAtNine is the view the program opens on, at 21:00 on the test night.
func southAtNine(t *testing.T) *Sky {
	t.Helper()
	s := newTestSky(t)
	withConstellations(t, s)
	s.SetTime(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	s.SetView(DefaultView())
	return s
}

func TestEveryFigureWellInViewIsNamed(t *testing.T) {
	for _, grid := range []bool{true, false} {
		s := southAtNine(t)
		s.SetGrid(grid)
		objs := textObjects(s)
		for _, name := range []string{"Cetus", "Pisces", "Aquarius", "Eridanus", "Fornax", "Pegasus"} {
			if objs[name] == nil {
				t.Errorf("grid %v: %s is well in view but has no name", grid, name)
			}
		}
	}
}

func TestNamesStayClearOfOtherText(t *testing.T) {
	s := southAtNine(t)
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
				t.Errorf("%q overlaps %q", a.Text, b.Text)
			}
		}
	}
}

func TestNameIsBesideTheShowingPartOfItsFigure(t *testing.T) {
	s := southAtNine(t)
	p := newProjection(s.View(), 1000, 700)
	objs := textObjects(s)
	for _, l := range s.figureLabels {
		txt := objs[l.name]
		if txt == nil {
			continue
		}
		cx := float64(txt.Position().X + txt.MinSize().Width/2)
		cy := float64(txt.Position().Y + txt.MinSize().Height/2)
		if p.horizonTerm(cx, cy) < 0 {
			t.Errorf("%s is written on the ground", l.name)
		}
		near := math.Inf(1)
		figureSegments(&p, l.lines, func(x0, y0, x1, y1 float64) {
			for _, q := range [][2]float64{{x0, y0}, {(x0 + x1) / 2, (y0 + y1) / 2}, {x1, y1}} {
				near = math.Min(near, math.Hypot(q[0]-cx, q[1]-cy))
			}
		})
		// Beside the line, or at the figure's own spot in a gap of it; either
		// way, close to the part showing.
		if near > 150 {
			t.Errorf("%s is %.0f px from its figure", l.name, near)
		}
	}
}

func TestSliverOfAFigureGetsNoName(t *testing.T) {
	s := southAtNine(t)
	// Aries only just shows at the top edge of this view.
	if textObjects(s)["Aries"] != nil {
		t.Error("Aries named with only a sliver in view")
	}
}

func TestNamingIsFastEnoughToDragBy(t *testing.T) {
	s := southAtNine(t)
	s.SetView(View{Az: 150, Alt: 50, FOV: 160})
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700)) // loads the fonts
	start := time.Now()
	for i := 0; i < 10; i++ {
		r.Layout(fyne.NewSize(1000+float32(i), 700))
	}
	per := time.Since(start) / 10
	t.Logf("layout %v", per)
	if per > 40*time.Millisecond {
		t.Errorf("laying out names takes %v", per)
	}
}
