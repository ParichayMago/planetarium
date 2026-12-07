package skyview

import (
	"math"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

var testSize = fyne.NewSize(1000, 700)

// pixelOf is where the star with the given HR number is drawn.
func pixelOf(t *testing.T, s *Sky, hr int) (x, y float64) {
	t.Helper()
	a := s.altAz(t, hr)
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	x, y, ok := p.project(direction(astro.Apparent(a[0]), a[1]))
	if !ok {
		t.Fatalf("HR %d not projectable", hr)
	}
	return x, y
}

// centreOn turns the view to put a star in the middle of it.
func centreOn(t *testing.T, s *Sky, hr int, fov float64) {
	t.Helper()
	a := s.altAz(t, hr)
	s.SetView(View{Az: a[1], Alt: astro.Apparent(a[0]), FOV: fov})
}

func infoText(s *Sky) string { return strings.Join(s.Info(), "\n") }

func TestFormatRAAndDec(t *testing.T) {
	for _, c := range []struct {
		deg  float64
		want string
	}{
		{88.79292, "5h 55m 10.3s"},
		{0, "0h 00m 00.0s"},
		{359.9999999, "0h 00m 00.0s"},
		{15.0125, "1h 00m 03.0s"},
	} {
		if got := FormatRA(c.deg); got != c.want {
			t.Errorf("FormatRA(%v) = %q, want %q", c.deg, got, c.want)
		}
	}
	for _, c := range []struct {
		deg  float64
		want string
	}{
		{7 + 24.0/60 + 25.0/3600, "+7° 24′ 25″"},
		{-(30.0/60 + 11.0/3600), "−0° 30′ 11″"},
		{89.2641, "+89° 15′ 51″"},
		{59.99999, "+60° 00′ 00″"},
	} {
		if got := FormatDec(c.deg); got != c.want {
			t.Errorf("FormatDec(%v) = %q, want %q", c.deg, got, c.want)
		}
	}
}

func TestClickingBetelgeuseDescribesIt(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x+2, y-1, testSize)
	text := infoText(s)
	for _, want := range []string{
		"Betelgeuse", "α Orionis (58 Orionis)", "HR 2061", "magnitude 0.50",
		"RA 5h 55m 10.3s", "Dec +7° 24′ 25″", "(J2000)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("info lacks %q:\n%s", want, text)
		}
	}
	// Altitude and azimuth are those the grid reads at the star.
	a := s.altAz(t, 2061)
	wantLine := altAzText(astro.Apparent(a[0]), a[1])
	if !strings.Contains(text, wantLine) {
		t.Errorf("info lacks %q:\n%s", wantLine, text)
	}
	if s.Selected() != "Betelgeuse" {
		t.Errorf("Selected = %q", s.Selected())
	}
}

func TestClickingAStarWithOnlyABayerLetterOrAFlamsteedNumber(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	// The star just under Tabit (π3 Orionis) is π4.
	x, y := pixelOf(t, s, 1552)
	s.selectAt(x, y, testSize)
	if text := infoText(s); !strings.HasPrefix(text, "π⁴ Orionis") || !strings.Contains(text, "HR 1552") {
		t.Errorf("clicked π4 Ori, got:\n%s", text)
	}
	// Tabit is a near neighbour and still comes out as itself.
	x, y = pixelOf(t, s, 1543)
	s.selectAt(x, y, testSize)
	if text := infoText(s); !strings.HasPrefix(text, "Tabit\nπ³ Orionis") {
		t.Errorf("clicked Tabit, got:\n%s", text)
	}
}

func TestClickingAStarWithNoDesignationSaysSo(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	hr := 0
	for _, i := range s.visible {
		st := s.stars[i.star]
		p := newProjection(s.View(), 1000, 700)
		if x, y, ok := p.project(i.dir); ok && st.Con == "" && st.Proper == "" && x > 100 && x < 900 && y > 150 && y < 600 {
			hr = st.HR
			break
		}
	}
	if hr == 0 {
		t.Fatal("no undesignated star in view")
	}
	x, y := pixelOf(t, s, hr)
	s.selectAt(x, y, testSize)
	text := infoText(s)
	if !strings.HasPrefix(text, "HR ") || !strings.Contains(text, "no Bayer letter or Flamsteed number") ||
		!strings.Contains(text, "RA ") || !strings.Contains(text, "Altitude ") {
		t.Errorf("got:\n%s", text)
	}
}

func TestClickOnEmptySkyClears(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	if s.Selected() == "" {
		t.Fatal("nothing selected on Betelgeuse")
	}
	// A spot at least 40 px from every star.
	p := newProjection(s.View(), 1000, 700)
	ex, ey, found := 0.0, 0.0, false
	for gy := 100.0; gy < 600 && !found; gy += 20 {
		for gx := 100.0; gx < 900 && !found; gx += 20 {
			clear := true
			for _, st := range s.visible {
				if sx, sy, ok := p.project(st.dir); ok && math.Hypot(sx-gx, sy-gy) < 40 {
					clear = false
					break
				}
			}
			ex, ey, found = gx, gy, clear
		}
	}
	if !found {
		t.Fatal("no empty spot")
	}
	s.selectAt(ex, ey, testSize)
	if s.Selected() != "" {
		t.Errorf("click on empty sky selected %q", s.Selected())
	}
	s.selectAt(x, y, testSize)
	s.Deselect()
	if s.Selected() != "" {
		t.Error("Deselect left a selection")
	}
}

func TestTappedUsesWidgetPosition(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	s.Resize(testSize)
	x, y := pixelOf(t, s, 2061)
	s.Tapped(&fyne.PointEvent{Position: fyne.NewPos(float32(x), float32(y))})
	if s.Selected() != "Betelgeuse" {
		t.Errorf("tap selected %q", s.Selected())
	}
}

func TestDraggingOrScrollingKeepsTheSelection(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	s.SetView(View{Az: 20, Alt: 30, FOV: 60})
	if s.Selected() != "Betelgeuse" {
		t.Errorf("turning round lost the selection: %q", s.Selected())
	}
}

func TestSelectedStarTracksTheClock(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	before := infoText(s)
	s.SetTime(s.Time().Add(time.Hour))
	after := infoText(s)
	if before == after {
		t.Fatal("altitude and azimuth did not change an hour later")
	}
	a := s.altAz(t, 2061)
	if !strings.Contains(after, altAzText(astro.Apparent(a[0]), a[1])) {
		t.Errorf("after an hour:\n%s", after)
	}
	// Still described after it has set.
	s.SetTime(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	if text := infoText(s); !strings.HasPrefix(text, "Betelgeuse") || !strings.Contains(text, "below the horizon") {
		t.Errorf("set star:\n%s", text)
	}
}

func TestClickingTheSun(t *testing.T) {
	s := newTestSky(t)
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 180, Alt: 10, FOV: 60})
	p := newProjection(s.View(), 1000, 700)
	x, y, rad, ok := s.sunOnScreen(&p, 6*math.Pow(100/s.view.FOV, 0.25))
	if !ok {
		t.Fatal("Sun not in view")
	}
	s.selectAt(x+rad/2, y, testSize)
	text := infoText(s)
	jd := astro.JulianDate(s.Time())
	ra, dec := astro.Sun(jd)
	for _, want := range []string{"Sun\n", "above the horizon", "RA " + FormatRA(ra), "Dec " + FormatDec(dec), "(of date)", "Altitude", "azimuth"} {
		if !strings.Contains(text, want) {
			t.Errorf("Sun info lacks %q:\n%s", want, text)
		}
	}
}

func TestClickingTheMoon(t *testing.T) {
	s := moonTestSky(t, View{Az: 193, Alt: 31, FOV: 60})
	p := newProjection(s.View(), 1000, 700)
	m, ok := s.moonOnScreen(&p, moonMinRadius*math.Pow(100/s.view.FOV, 0.25))
	if !ok {
		t.Fatal("Moon not in view")
	}
	s.selectAt(m.x, m.y, testSize)
	text := infoText(s)
	lit, waxing := s.MoonLit()
	for _, want := range []string{"Moon\n", "% lit", astro.MoonPhaseName(lit, waxing), "km away", "RA ", "(of date)", "Altitude"} {
		if !strings.Contains(text, want) {
			t.Errorf("Moon info lacks %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, altAzText(s.moonApp, math.Atan2(s.moonDir[0], s.moonDir[1])*180/math.Pi)) {
		t.Errorf("Moon altitude/azimuth wrong:\n%s", text)
	}
}

func TestStarsLostInTheDaylightCannotBeClicked(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	x, y := pixelOf(t, s, 2061)
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)) // Betelgeuse is below the horizon then, and the sky too bright
	s.selectAt(x, y, testSize)
	if s.Selected() != "" {
		t.Errorf("selected %q by day", s.Selected())
	}
}

func TestCardAndRingAppearForTheSelection(t *testing.T) {
	s := orionNight(t, View{Az: 165, Alt: 40, FOV: 30})
	centreOn(t, s, 2061, 30)
	count := func() (circles int, texts map[string]*canvas.Text) {
		r := s.CreateRenderer()
		r.Layout(testSize)
		texts = map[string]*canvas.Text{}
		for _, o := range r.Objects() {
			switch o := o.(type) {
			case *canvas.Circle:
				circles++
			case *canvas.Text:
				texts[o.Text] = o
			}
		}
		return
	}
	if c, _ := count(); c != 0 {
		t.Errorf("%d rings with nothing selected", c)
	}
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	c, texts := count()
	if c != 1 {
		t.Errorf("%d rings with a star selected", c)
	}
	title := texts["Betelgeuse"]
	// The star name beside it and the card's title are both "Betelgeuse"; the
	// card's is the bold one, in the top right.
	found := false
	for _, o := range func() []fyne.CanvasObject { r := s.CreateRenderer(); r.Layout(testSize); return r.Objects() }() {
		if txt, ok := o.(*canvas.Text); ok && txt.Text == "Betelgeuse" && txt.TextStyle.Bold && txt.Position().X > 600 && txt.Position().Y < 40 {
			found = true
		}
	}
	if !found || title == nil {
		t.Error("no card in the top right corner")
	}
	// Turned away from it, the card stays but the ring goes.
	s.SetView(View{Az: 0, Alt: 30, FOV: 60})
	if c, _ := count(); c != 0 {
		t.Errorf("%d rings with the star behind the viewer", c)
	}
}

func TestNamesKeepClearOfTheCard(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 160})
	x, y := pixelOf(t, s, 2061)
	s.selectAt(x, y, testSize)
	r := s.CreateRenderer()
	r.Layout(testSize)
	var card *canvas.Rectangle
	for _, o := range r.Objects() {
		if rc, ok := o.(*canvas.Rectangle); ok && rc.StrokeWidth == 1 {
			card = rc
		}
	}
	if card == nil {
		t.Fatal("no card")
	}
	for _, o := range r.Objects() {
		txt, ok := o.(*canvas.Text)
		if !ok || txt.Position().X < card.Position().X || txt.Position().Y > card.Position().Y+card.Size().Height {
			continue
		}
		// Text inside the card is the card's own; anything straddling its edge is not.
		inside := txt.Position().X >= card.Position().X && txt.Position().X+txt.MinSize().Width <= card.Position().X+card.Size().Width &&
			txt.Position().Y >= card.Position().Y && txt.Position().Y+txt.MinSize().Height <= card.Position().Y+card.Size().Height
		overlap := txt.Position().X < card.Position().X+card.Size().Width && txt.Position().X+txt.MinSize().Width > card.Position().X &&
			txt.Position().Y < card.Position().Y+card.Size().Height && txt.Position().Y+txt.MinSize().Height > card.Position().Y
		if overlap && !inside {
			t.Errorf("%q runs over the card", txt.Text)
		}
	}
}
