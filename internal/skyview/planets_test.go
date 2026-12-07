package skyview

import (
	"math"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
	"planetarium/internal/find"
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
