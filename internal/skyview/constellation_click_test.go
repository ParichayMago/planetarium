package skyview

import (
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
	"planetarium/internal/find"
)

// laidOut puts the names on the sky, as drawing does, so they can be clicked.
func laidOut(s *Sky) []fyne.CanvasObject {
	r := s.CreateRenderer()
	r.Layout(testSize)
	return r.Objects()
}

func centreOf(txt *canvas.Text) (x, y float64) {
	return float64(txt.Position().X + txt.MinSize().Width/2), float64(txt.Position().Y + txt.MinSize().Height/2)
}

// nameText finds the italic constellation name written for a constellation.
func nameText(objs []fyne.CanvasObject, name string) *canvas.Text {
	for _, o := range objs {
		if txt, ok := o.(*canvas.Text); ok && txt.Text == name && txt.TextStyle.Italic {
			return txt
		}
	}
	return nil
}

// findCard is the card Find gives for a name, as a sky of its own shows it.
func findCard(t *testing.T, s *Sky, name string) []string {
	t.Helper()
	other := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	ms := find.NewIndex(other.stars, other.names).Search(name)
	if _, ok := other.Reveal(ms[0]); !ok {
		t.Fatal("no reveal")
	}
	return other.Info()
}

func TestClickingAConstellationsNameOpensItsCard(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	// Something else is open to begin with.
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	if s.Selected() != "Betelgeuse" {
		t.Fatalf("selected %q", s.Selected())
	}
	txt := nameText(laidOut(s), "Orion")
	if txt == nil {
		t.Fatal("Orion's name isn't written")
	}
	cx, cy := centreOf(txt)
	s.selectAt(cx, cy, testSize)
	if got := infoText(s); !strings.HasPrefix(got, "Orion\n") {
		t.Fatalf("card after clicking Orion:\n%s", got)
	}
	want := findCard(t, s, "Orion")
	if got := s.Info(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("card isn't the one Find gives:\n%s\n\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(infoText(s), "Brightest star: Rigel") {
		t.Errorf("card lacks the brightest star:\n%s", infoText(s))
	}
}

func TestClickingAConstellationNameDoesNotMoveTheView(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	before := s.View()
	txt := nameText(laidOut(s), "Orion")
	cx, cy := centreOf(txt)
	s.selectAt(cx, cy, testSize)
	if s.View() != before {
		t.Errorf("view changed from %+v to %+v", before, s.View())
	}
}

func TestClickingEveryNameOpensThatConstellation(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	objs := laidOut(s)
	n := 0
	for _, c := range s.names {
		txt := nameText(objs, c.Name)
		if txt == nil {
			continue
		}
		n++
		cx, cy := centreOf(txt)
		s.selectAt(cx, cy, testSize)
		if !strings.HasPrefix(infoText(s), c.Name+"\n") {
			t.Errorf("clicking %s gave:\n%s", c.Name, infoText(s))
		}
	}
	if n < 10 {
		t.Errorf("only %d names to click", n)
	}
}

func TestClickingAStarsNameSelectsTheStar(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	var rigel *canvas.Text
	for _, o := range laidOut(s) {
		if txt, ok := o.(*canvas.Text); ok && txt.Text == "Rigel" && !txt.TextStyle.Bold {
			rigel = txt
		}
	}
	if rigel == nil {
		t.Fatal("Rigel isn't named")
	}
	cx, cy := centreOf(rigel)
	s.selectAt(cx, cy, testSize)
	if s.Selected() != "Rigel" {
		t.Errorf("selected %q", s.Selected())
	}
}

// aLineOfOrion finds a point on a figure line that is clear of every star and
// every name, and the pixel it is at.
func aLineOfOrion(t *testing.T, s *Sky) (x, y float64) {
	t.Helper()
	p := newProjection(s.View(), 1000, 700)
	fig := s.figureFor(findCon(t, s, "Orion"))
	found := false
	figureSegments(&p, fig.lines, func(x0, y0, x1, y1 float64) {
		if found {
			return
		}
		mx, my := (x0+x1)/2, (y0+y1)/2
		if mx < 20 || mx > 980 || my < 20 || my > 680 || math.Hypot(x1-x0, y1-y0) < 12 {
			return
		}
		for _, st := range s.visible {
			if sx, sy, ok := p.project(st.dir); ok && math.Hypot(sx-mx, sy-my) < 14 {
				return
			}
		}
		for _, h := range s.nameHits {
			if mx > float64(h.box.pos.X)-6 && mx < float64(h.box.pos.X+h.box.size.Width)+6 &&
				my > float64(h.box.pos.Y)-6 && my < float64(h.box.pos.Y+h.box.size.Height)+6 {
				return
			}
		}
		x, y, found = mx, my, true
	})
	if !found {
		t.Fatal("no clear stretch of Orion's lines")
	}
	return x, y
}

func TestClickingALineOfAFigureOpensItsConstellation(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	laidOut(s)
	x, y := aLineOfOrion(t, s)
	s.selectAt(x+2, y+2, testSize)
	if got := infoText(s); !strings.HasPrefix(got, "Orion\n") {
		t.Fatalf("clicking a line of Orion gave:\n%s", got)
	}
	want := findCard(t, s, "Orion")
	if strings.Join(s.Info(), "\n") != strings.Join(want, "\n") {
		t.Error("card isn't the one Find gives")
	}
	// Well away from the line it opens nothing, and closes what was open.
	s.selectAt(x+60, y+60, testSize)
	if s.Selected() == "Orion" {
		t.Errorf("selected Orion from 85 px off its line")
	}
}

func TestStarOnAFigureStillWinsOverItsLines(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	laidOut(s)
	x, y := pixelOf(t, s, 1713) // Rigel, a corner of Orion
	s.selectAt(x, y, testSize)
	if s.Selected() != "Rigel" {
		t.Errorf("clicking Rigel selected %q", s.Selected())
	}
}

func TestFigureAndNameClicksNeedThemToBeShown(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	laidOut(s)
	x, y := aLineOfOrion(t, s)
	txt := nameText(laidOut(s), "Orion")
	cx, cy := centreOf(txt)
	s.SetFigures(false)
	laidOut(s)
	for _, pt := range [][2]float64{{x, y}, {cx, cy}} {
		s.selectAt(pt[0], pt[1], testSize)
		if strings.HasPrefix(infoText(s), "Orion\n") {
			t.Errorf("selected Orion at (%.0f, %.0f) with the figures off", pt[0], pt[1])
		}
	}
}

func TestClickingTheCardsOwnNameIsNotNeeded(t *testing.T) {
	// A click on empty sky still closes the card.
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	laidOut(s)
	x, y := aLineOfOrion(t, s)
	s.selectAt(x, y, testSize)
	if s.Selected() != "Orion" {
		t.Fatalf("selected %q", s.Selected())
	}
	s.Deselect()
	if s.Selected() != "" {
		t.Error("still open")
	}
}

func TestConstellationCardReadsTheFiguresCentreNotTheNamePoint(t *testing.T) {
	// Orion's name is written at RA 84°, Dec +13°, but the middle of its figure
	// is at 83°, +6°, and that is what the card's coordinates and altitude give.
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 100})
	ms := find.NewIndex(s.stars, s.names).Search("Orion")
	if _, ok := s.Reveal(ms[0]); !ok {
		t.Fatal("no reveal")
	}
	text := infoText(s)
	if want := "Middle of it: RA " + FormatRA(83) + "  Dec " + FormatDec(6) + " (J2000)"; !strings.Contains(text, want) {
		t.Errorf("card lacks %q:\n%s", want, text)
	}
	if strings.Contains(text, FormatRA(84)) || strings.Contains(text, FormatDec(13)) {
		t.Errorf("card gives the name point:\n%s", text)
	}
	jd := astro.JulianDate(s.Time())
	ra, dec := astro.Precess(83, 6, jd)
	alt, az := astro.Horizontal(ra, dec, astro.LST(jd, s.site.Lon), s.site.Lat)
	if want := "Middle of it: " + lowerFirst(altAzText(astro.Apparent(alt), az)); !strings.Contains(text, want) {
		t.Errorf("card lacks %q:\n%s", want, text)
	}

	// The name itself stays where the catalogue puts it for reading: the
	// label's direction is the name point.
	for _, f := range s.figureLabels {
		if f.name != "Orion" {
			continue
		}
		ra, dec := astro.Precess(84, 13, jd)
		alt, az := astro.Horizontal(ra, dec, astro.LST(jd, s.site.Lon), s.site.Lat)
		want := direction(astro.Apparent(alt), az)
		for i := range want {
			near(t, "name direction", f.dir[i], want[i], 1e-9)
		}
	}
}
