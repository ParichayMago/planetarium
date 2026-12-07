package skyview

import (
	"math"
	"strings"
	"testing"
	"time"

	"planetarium/internal/astro"
)

func TestPositionAngleIsMeasuredFromNorthThroughEast(t *testing.T) {
	for _, c := range []struct {
		ra, dec, want float64
	}{
		{100, 20, 0},   // due north
		{101, 20, 90},  // east is greater right ascension; near enough 90 at small steps
		{100, 19, 180}, // south
		{99, 20, 270},  // west
	} {
		got := positionAngle(100, 20, c.ra, c.dec)
		// A step of 1° in right ascension at 20° is a little north of east.
		tol := 0.1
		if c.want == 90 || c.want == 270 {
			tol = 1.5
		}
		if math.Abs(got-c.want) > tol {
			t.Errorf("to (%v, %v): %.2f, want %.1f", c.ra, c.dec, got, c.want)
		}
	}
	// Across the pole, due north reaches the far side: from RA 0 over the pole to RA 180.
	near(t, "over the pole", positionAngle(0, 89, 180, 89), 0, 1e-6)
	// Wrapping through right ascension 0.
	if pa := positionAngle(359.5, 0, 0.5, 0); math.Abs(pa-90) > 1e-6 {
		t.Errorf("across RA 0: %v", pa)
	}
	for _, c := range []struct {
		pa   float64
		want string
	}{{0, "north"}, {20, "north"}, {23, "north-east"}, {90, "east"}, {180, "south"}, {279, "west"}, {350, "north"}, {330, "north-west"}} {
		if got := skyDirection(c.pa); got != c.want {
			t.Errorf("PA %v is %q, want %q", c.pa, got, c.want)
		}
	}
}

func TestViewAngleAgreesWithThePixelsOfTheView(t *testing.T) {
	// Where the view draws one place from another, the angle clockwise from up
	// matches the direction on the screen.
	for _, c := range []struct{ alt, az, dAlt, dAz float64 }{
		{40, 180, 1, 0}, {40, 180, 0, 1}, {40, 180, -1, -1}, {70, 100, 0.5, 1}, {10, 300, -0.5, 0.5}, {80, 0, 0.3, 0.3},
	} {
		from := direction(c.alt, c.az)
		to := direction(c.alt+c.dAlt, c.az+c.dAz)
		got, ok := viewAngle(from, to)
		if !ok {
			t.Fatalf("no angle at %v", c)
		}
		p := newProjection(View{Az: c.az, Alt: c.alt, FOV: 8}, 1000, 700)
		x0, y0, _ := p.project(from)
		x1, y1, _ := p.project(to)
		// Clockwise from up on the screen, y growing downward.
		want := math.Mod(math.Atan2(x1-x0, y0-y1)*180/math.Pi+360, 360)
		// The view is not rolled, so near its middle the screen's up is the zenith's
		// to within the convergence of the verticals.
		d := math.Abs(got - want)
		d = math.Min(d, 360-d)
		if d > 1 {
			t.Errorf("%+v: view angle %.2f, on the screen %.2f", c, got, want)
		}
	}
	if _, ok := viewAngle(direction(90, 0), direction(89, 10)); ok {
		t.Error("an angle from the zenith")
	}
	for _, c := range []struct {
		a    float64
		want string
	}{{0, "up"}, {44, "up and to the right"}, {90, "to the right"}, {180, "down"}, {260, "to the left"}, {350, "up"}} {
		if got := viewDirection(c.a); got != c.want {
			t.Errorf("angle %v is %q, want %q", c.a, got, c.want)
		}
	}
}

func TestGuideStarForAndromedaAndTheCardSaysHowToHop(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	g, ok := s.guideFor(messierNumber(t, s, 31))
	if !ok || s.starLabel(g.star) != "ν Andromedae" {
		t.Fatalf("guide %+v ok=%v", g, ok)
	}
	near(t, "separation", g.sep, 1.4, 0.1)
	// M31 is west of ν Andromedae, a little north of it.
	near(t, "position angle", g.pa, 279, 2)
	// The view's pixels say the same: M31 is above and to the right of the star.
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	sx, sy, _ := p.project(g.dir)
	mx, my := messierPixel(t, s, 31)
	px := math.Mod(math.Atan2(mx-sx, sy-my)*180/math.Pi+360, 360)
	d := math.Abs(px - g.angle)
	if math.Min(d, 360-d) > 5 {
		t.Errorf("hop looks %.1f° clockwise from up on the screen, the card works out %.1f°", px, g.angle)
	}
	text := infoText(s)
	for _, want := range []string{"Guide star ν Andromedae (magnitude 4.5), 1.4° away", "Hop 1.4° west: position angle 279°"} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "fit together") {
		t.Errorf("fields mentioned with the field circles off:\n%s", text)
	}
}

func TestGuideStarMustBeSeeableNow(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	i := messierNumber(t, s, 31)
	g, ok := s.guideFor(i)
	if !ok {
		t.Fatal("no guide at night")
	}
	// A limit that rules out the usual star picks a brighter one, further off.
	s.SetLimitingMagnitude(4)
	s.SetMagnitudeLimit(true)
	g2, ok := s.guideFor(i)
	if !ok || g2.star == g.star || s.stars[g2.star].Mag > 4 || g2.sep <= g.sep {
		t.Errorf("limit 4: %+v ok=%v, was %+v", g2, ok, g)
	}
	// A limit with no star within reach leaves no guide, and the card says so.
	s.SetLimitingMagnitude(1)
	if _, ok := s.guideFor(i); ok {
		t.Error("a guide star brighter than magnitude 1 near M31")
	}
	if text := infoText(s); !strings.Contains(text, "No guide star within 15°") || strings.Contains(text, "Hop ") {
		t.Errorf("card:\n%s", text)
	}
	if ring, label := s.guideObjectsFor(t); ring != nil || label != nil {
		t.Error("guide drawn with no guide star")
	}
	s.SetMagnitudeLimit(false)
	// By day the sky hides the guide star.
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	if _, ok := s.guideFor(i); ok {
		t.Error("a guide star in daylight")
	}
	// A star that has set cannot be a guide: M4's neighbourhood at midnight in December is below Hexham's horizon.
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	if g, ok := s.guideFor(messierNumber(t, s, 4)); ok {
		if alt, _, _ := starAltAz(s.stars[g.star], astro.JulianDate(s.when), astro.LST(astro.JulianDate(s.when), s.site.Lon), s.site.Lat); alt < -horizonSlack {
			t.Errorf("guide star %s is below the horizon", s.starLabel(g.star))
		}
	}
}

func TestGuideFieldLineSaysWhichFieldsHoldBoth(t *testing.T) {
	s := andromedaNight(t)
	s.SetField(true)
	for _, c := range []struct {
		fields []float64
		sep    float64
		want   string
	}{
		{[]float64{5, 1}, 1.4, "Guide star and M31 fit together in the 5° field, not in the 1° field"},
		{[]float64{5}, 4.9, "Guide star and M31 fit together in the 5° field"},
		{[]float64{5, 1}, 0.8, "Guide star and M31 fit together in the 5° and 1° fields"},
		{[]float64{2, 1}, 7.4, "Guide star and M31 are too far apart for the 2° and 1° fields"},
		{[]float64{1}, 1.4, "Guide star and M31 are too far apart for the 1° field"},
	} {
		s.SetFieldDiameters(c.fields...)
		if got := s.guideFieldLine("M31", c.sep); got != c.want {
			t.Errorf("%v at %v: %q, want %q", c.fields, c.sep, got, c.want)
		}
	}
	revealMessier(t, s, "M31")
	s.SetFieldDiameters(5, 1)
	if text := infoText(s); !strings.Contains(text, "Guide star and M31 fit together in the 5° field, not in the 1° field") {
		t.Errorf("card:\n%s", text)
	}
}

func TestHopIsDrawnAndLabelled(t *testing.T) {
	s := andromedaNight(t)
	if textObjects(s)["1.4° west"] != nil {
		t.Error("a hop is labelled with nothing selected")
	}
	revealMessier(t, s, "M31")
	g, _ := s.selectedGuide()
	s.SetView(View{Az: 146, Alt: 74, FOV: 8})
	objs := textObjects(s)
	if objs["1.4° west"] == nil {
		t.Errorf("hop has no label")
	}
	// The line is drawn between the two, in the guide colour, as in the middle of the hop.
	img := renderSky(s)
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	lit, n := 0, 0
	for _, f := range []float64{0.3, 0.4, 0.6, 0.7} { // clear of the markers at the ends and the label
		x, y, _ := p.project(slerp(g.dir, s.messierPos[messierNumber(t, s, 31)].dir, f))
		n++
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				r, gg, b, _ := img.At(int(x)+dx, int(y)+dy).RGBA()
				if r>>8 > 0xb0 && gg>>8 > 0x60 && gg>>8 < 0xb0 && b>>8 > 0x60 && b>>8 < 0xb0 && r>>8 > gg>>8+30 {
					lit++
					dx, dy = 2, 2
				}
			}
		}
	}
	if lit < 3 {
		t.Errorf("the hop line is drawn at %d of %d points", lit, n)
	}
	s.Deselect()
	if textObjects(s)["1.4° west"] != nil {
		t.Error("hop label stays after deselecting")
	}
}

// guideObjectsFor runs the guide's ring and label for the current view.
func (s *Sky) guideObjectsFor(t *testing.T) (ringObj, labelObj any) {
	t.Helper()
	r := s.CreateRenderer().(*renderer)
	r.Layout(testSize)
	p := newProjection(s.view, float64(testSize.Width), float64(testSize.Height))
	ring, label := r.guideObjects(&p, newPlacer(&p, testSize, nil, nil))
	if ring != nil {
		ringObj = ring
	}
	if label != nil {
		labelObj = label
	}
	return
}

func TestFrameFieldHoldsTheGuideStarSoTheHopShows(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	s.SetLimitingMagnitude(4.5) // rules out ν Andromedae (4.53), leaving μ Andromedae 3.9° off
	s.SetMagnitudeLimit(true)
	s.SetField(true)
	s.SetFieldDiameters(1)
	s.FrameField()
	g, ok := s.selectedGuide()
	if !ok || g.sep < 3 {
		t.Fatalf("guide %+v ok=%v", g, ok)
	}
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	x, y, _ := p.project(g.dir)
	if x < 0 || y < 0 || x > float64(testSize.Width) || y > float64(testSize.Height) {
		t.Errorf("the guide star %s is off the window at (%.0f, %.0f) after framing", s.starLabel(g.star), x, y)
	}
	// With no field circle in question the guide still sets the zoom.
	s.SetFieldDiameters(0.5)
	s.FrameField()
	p = newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	if x, y, _ := p.project(g.dir); x < 0 || y < 0 || x > float64(testSize.Width) || y > float64(testSize.Height) {
		t.Errorf("guide off the window with a 0.5° field at (%.0f, %.0f)", x, y)
	}
}
