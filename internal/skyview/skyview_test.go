package skyview

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
	"planetarium/internal/night"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f ± %.4f", name, got, want, tol)
	}
}

func TestProjectionCentreAndOrientation(t *testing.T) {
	// Facing north with the horizon level: north is the centre, east is to
	// the right, west to the left, and higher altitudes are higher up.
	p := newProjection(View{Az: 0, Alt: 0, FOV: 90}, 800, 600)
	x, y, ok := p.project(direction(0, 0))
	if !ok {
		t.Fatal("centre not visible")
	}
	near(t, "centre x", x, 400, 1e-9)
	near(t, "centre y", y, 300, 1e-9)

	xe, _, _ := p.project(direction(0, 30))
	xw, _, _ := p.project(direction(0, 330))
	if !(xe > 400 && xw < 400) {
		t.Errorf("east at x=%.1f and west at x=%.1f, want east right of centre and west left", xe, xw)
	}
	_, yu, _ := p.project(direction(20, 0))
	if yu >= 300 {
		t.Errorf("altitude 20 at y=%.1f, want above the centre (smaller y)", yu)
	}

	// The field of view is the angle spanned by the full width.
	xl, _, _ := p.project(direction(0, 315))
	xr, _, _ := p.project(direction(0, 45))
	near(t, "left edge", xl, 0, 1e-6)
	near(t, "right edge", xr, 800, 1e-6)
}

func TestHorizonTermMatchesProjectedHorizon(t *testing.T) {
	p := newProjection(View{Az: 200, Alt: 25, FOV: 100}, 900, 600)
	for az := 0.0; az < 360; az += 7 {
		x, y, ok := p.project(direction(0, az))
		if !ok {
			continue
		}
		near(t, "horizon term on the horizon", p.horizonTerm(x, y), 0, 1e-9)
		// A point a little above is sky (positive), a little below is ground.
		xu, yu, _ := p.project(direction(2, az))
		xd, yd, _ := p.project(direction(-2, az))
		if p.horizonTerm(xu, yu) <= 0 || p.horizonTerm(xd, yd) >= 0 {
			t.Errorf("az %.0f: sky/ground sides wrong", az)
		}
	}
	// Looking at the zenith the whole view is sky.
	z := newProjection(View{Az: 0, Alt: 90, FOV: 60}, 800, 600)
	if z.horizonTerm(400, 300) <= 0 {
		t.Error("zenith should be sky")
	}
}

func TestHorizonLineDistanceInPixels(t *testing.T) {
	p := newProjection(View{Az: 180, Alt: 20, FOV: 60}, 1000, 700)
	// Find the horizon on the centre column and step 3 pixels off it.
	x := 500.0
	lo, hi := 350.0, 700.0
	for i := 0; i < 60; i++ {
		mid := (lo + hi) / 2
		if p.horizonTerm(x, mid) > 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	d := math.Abs(p.horizonTerm(x, hi+3)) * p.scale / 4
	near(t, "distance 3px below horizon", d, 3, 0.15)
}

func TestClampAndCompass(t *testing.T) {
	v := View{Az: -10, Alt: 200, FOV: 1}.Clamped()
	near(t, "az", v.Az, 350, 1e-9)
	near(t, "alt", v.Alt, maxAlt, 0)
	near(t, "fov", v.FOV, minFOV, 0)
	v = View{Az: 725, Alt: -90, FOV: 999}.Clamped()
	near(t, "az", v.Az, 5, 1e-9)
	near(t, "alt", v.Alt, minAlt, 0)
	near(t, "fov", v.FOV, maxFOV, 0)

	for az, want := range map[float64]string{0: "N", 359: "N", 11: "N", 12: "NNE", 90: "E", 157: "SSE", 180: "S", 270: "W", 337: "NNW"} {
		if got := CompassName(az); got != want {
			t.Errorf("CompassName(%g) = %s, want %s", az, got, want)
		}
	}
}

func newTestSky(t *testing.T) *Sky {
	t.Helper()
	f, err := os.Open("../../data/bsc5.dat")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stars, err := catalog.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	names, err := os.Open("../../data/starnames.json")
	if err != nil {
		t.Fatal(err)
	}
	defer names.Close()
	proper, err := catalog.ParseStarNames(names)
	if err != nil {
		t.Fatal(err)
	}
	catalog.AttachNames(stars, proper)
	test.NewApp()
	site := astro.Site{Lat: 54.97, Lon: -2.10}
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	return New(stars, site, "Hexham  "+FormatSite(site), time.UTC, when)
}

func TestDragAndScroll(t *testing.T) {
	s := newTestSky(t)
	s.Resize(fyne.NewSize(800, 600))
	before := s.View()

	// Dragging right pulls the sky right, so the view turns left (az falls).
	s.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(80, 0)})
	if got := s.View(); got.Az >= before.Az || got.Alt != before.Alt {
		t.Errorf("drag right: %+v -> %+v, want az to fall", before, got)
	}
	// Dragging down pulls the sky down, so the view tilts up.
	mid := s.View()
	s.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(0, 40)})
	if got := s.View(); got.Alt <= mid.Alt {
		t.Errorf("drag down: alt %.1f -> %.1f, want it to rise", mid.Alt, got.Alt)
	}
	// Dragging far enough stops at the zenith.
	s.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(0, 5000)})
	near(t, "alt clamped", s.View().Alt, maxAlt, 0)

	fov := s.View().FOV
	s.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, 25)})
	if got := s.View().FOV; got >= fov {
		t.Errorf("scroll up: fov %.1f -> %.1f, want zoom in", fov, got)
	}
	s.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, -2500)})
	near(t, "fov clamped", s.View().FOV, maxFOV, 0)
}

func TestRenderSnapshot(t *testing.T) {
	s := newTestSky(t)
	withConstellations(t, s)
	withMessier(t, s)
	v := DefaultView()
	if env := os.Getenv("SKY_VIEW"); env != "" {
		if _, err := fmt.Sscanf(env, "%g,%g,%g", &v.Az, &v.Alt, &v.FOV); err != nil {
			t.Fatal(err)
		}
	}
	s.SetView(v)
	if env := os.Getenv("SKY_TIME"); env != "" {
		when, err := time.Parse(time.RFC3339, env)
		if err != nil {
			t.Fatal(err)
		}
		s.SetTime(when)
	}
	if q := os.Getenv("SKY_FIND"); q != "" {
		ms := messierIndex(s).Search(q)
		if len(ms) == 0 {
			t.Fatalf("%q finds nothing", q)
		}
		r, _ := s.Reveal(ms[0])
		t.Log(r.Describe("the time shown"))
	}
	if os.Getenv("SKY_INVERT") != "" {
		s.SetInverted(true)
	}
	if env := os.Getenv("SKY_LIMIT"); env != "" { // limiting magnitude
		m, err := ParseLimitingMagnitude(env)
		if err != nil {
			t.Fatal(err)
		}
		s.SetLimitingMagnitude(m)
		s.SetMagnitudeLimit(true)
		t.Log(s.MagnitudeLimitNote())
	}
	if env := os.Getenv("SKY_FIELD"); env != "" { // field circle diameters in degrees, framed
		degs, err := ParseFieldDiameters(env)
		if err != nil {
			t.Fatal(err)
		}
		s.SetFieldDiameters(degs...)
		s.SetField(true)
		s.FrameField()
	}
	if env := os.Getenv("SKY_CLICK"); env != "" {
		var x, y float64
		if _, err := fmt.Sscanf(env, "%g,%g", &x, &y); err != nil {
			t.Fatal(err)
		}
		s.CreateRenderer().Layout(fyne.NewSize(1000, 700)) // places the names, which can be clicked
		s.selectAt(x, y, fyne.NewSize(1000, 700))
	}
	img := software.Render(container.NewGridWrap(fyne.NewSize(1000, 700), s), test.Theme())
	if img.Bounds().Dx() == 0 {
		t.Fatal("empty render")
	}
	if out := os.Getenv("SKY_PNG"); out != "" {
		w, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if err := png.Encode(w, img); err != nil {
			t.Fatal(err)
		}
	}
}

// reachable reports whether some view with no roll can put the sky now under
// the pointer back under it at the new field of view. Near the zenith with a
// very wide field it can't, and ZoomAbout then gets as close as it can.
func reachable(v View, fov, px, py, w, h float64) bool {
	before := newProjection(v, w, h)
	anchor := before.unproject(px, py)
	v.FOV = fov
	after := newProjection(v, w, h)
	x, y := (px-after.cx)/after.scale, (after.cy-py)/after.scale
	d := 4 + x*x + y*y
	return math.Abs(anchor[2]) <= math.Hypot(4*y/d, (4-x*x-y*y)/d)
}

func TestZoomAboutKeepsPointerDirection(t *testing.T) {
	const w, h = 1000.0, 700.0
	views := []View{
		{Az: 180, Alt: 22, FOV: 100},
		{Az: 110, Alt: 8, FOV: 70},
		{Az: 350, Alt: 45, FOV: 40},
		{Az: 20, Alt: 70, FOV: 120},
	}
	pointers := [][2]float64{{500, 350}, {120, 90}, {900, 600}, {50, 650}, {700, 40}}
	skipped := 0
	for _, v := range views {
		for _, ptr := range pointers {
			for _, fov := range []float64{v.FOV * 0.5, v.FOV * 0.85, v.FOV * 1.2} {
				before := newProjection(v, w, h)
				want := before.unproject(ptr[0], ptr[1])
				got := ZoomAbout(v, fov, ptr[0], ptr[1], w, h)
				near(t, "fov", got.FOV, fov, 1e-9)
				if got.Alt >= maxAlt-1e-9 || got.Alt <= minAlt+1e-9 || !reachable(v, fov, ptr[0], ptr[1], w, h) {
					skipped++
					continue // tilt limit reached: the anchor can't be held exactly
				}
				after := newProjection(got, w, h)
				x, y, ok := after.project(want)
				if !ok {
					t.Errorf("view %+v pointer %v fov %.1f: anchor not visible", v, ptr, fov)
					continue
				}
				if math.Hypot(x-ptr[0], y-ptr[1]) > 1e-6 {
					t.Errorf("view %+v pointer %v fov %.1f: anchor moved to (%.3f, %.3f)", v, ptr, fov, x, y)
				}
			}
		}
	}
	if skipped > 6 {
		t.Errorf("%d of 60 cases skipped as unreachable; the test is too weak", skipped)
	}
}

func TestZoomAboutCentreKeepsDirection(t *testing.T) {
	v := View{Az: 133, Alt: 31, FOV: 90}
	got := ZoomAbout(v, 45, 500, 350, 1000, 700)
	near(t, "az", got.Az, v.Az, 1e-6)
	near(t, "alt", got.Alt, v.Alt, 1e-6)
}

func TestScrollZoomsTowardPointer(t *testing.T) {
	s := newTestSky(t)
	s.Resize(fyne.NewSize(1000, 700))
	s.SetView(View{Az: 110, Alt: 20, FOV: 80})
	pos := fyne.NewPos(250, 300) // left of centre, above it
	p := newProjection(s.View(), 1000, 700)
	anchor := p.unproject(float64(pos.X), float64(pos.Y))
	for i := 0; i < 6; i++ {
		s.Scrolled(&fyne.ScrollEvent{
			PointEvent: fyne.PointEvent{Position: pos},
			Scrolled:   fyne.NewDelta(0, 25),
		})
	}
	if s.View().FOV >= 80*0.5 {
		t.Fatalf("fov %.1f after six notches, expected well under 40", s.View().FOV)
	}
	q := newProjection(s.View(), 1000, 700)
	x, y, ok := q.project(anchor)
	if !ok || math.Hypot(x-float64(pos.X), y-float64(pos.Y)) > 1e-6 {
		t.Errorf("anchor ended at (%.2f, %.2f), want (%v, %v)", x, y, pos.X, pos.Y)
	}
}

func TestGridStepShrinksAsYouZoomIn(t *testing.T) {
	prev := math.Inf(1)
	for fov := maxFOV; fov >= minFOV; fov -= 4 {
		s := gridStep(fov, 1000)
		if s > prev {
			t.Fatalf("step grew from %g to %g zooming in to fov %g", prev, s, fov)
		}
		prev = s
	}
	if got := gridStep(100, 1000); got != 15 {
		t.Errorf("step at fov 100 = %g, want 15", got)
	}
	if got := gridStep(8, 1000); got > 2 {
		t.Errorf("step at fov 8 = %g, want 2 or less", got)
	}
}

func TestGridLabelsStayOnTheView(t *testing.T) {
	// Zoomed on Orion the horizon is far below the window, but labels must
	// still say how high and which way: altitude and azimuth values near the view.
	v := View{Az: 120, Alt: 35, FOV: 30}
	p := newProjection(v, 1000, 700)
	labels := gridLabels(gridLines(&p, gridStep(v.FOV, 1000)), 1000, 700)
	have := map[string]bool{}
	for _, l := range labels {
		have[l.text] = true
		if l.x < 0 || l.x > 1000 || l.y < 0 || l.y > 700 {
			t.Errorf("label %q off the window at (%.0f, %.0f)", l.text, l.x, l.y)
		}
	}
	for _, want := range []string{"30°", "35°", "40°", "115°", "120°", "125°"} {
		if !have[want] {
			t.Errorf("missing label %q; have %v", want, have)
		}
	}
}

func TestGridLabelsNotAtZenith(t *testing.T) {
	v := View{Az: 0, Alt: 90, FOV: 60}
	p := newProjection(v, 1000, 700)
	for _, l := range gridLabels(gridLines(&p, gridStep(v.FOV, 1000)), 1000, 700) {
		if l.text == "N 0°" && math.Hypot(l.x-500, l.y-350) < 20 {
			t.Errorf("azimuth label %q written on the zenith", l.text)
		}
	}
}

func TestGridLineEndsOnHorizon(t *testing.T) {
	v := View{Az: 180, Alt: 20, FOV: 100}
	p := newProjection(v, 1000, 700)
	for _, l := range gridLines(&p, 15) {
		if l.isAlt {
			continue
		}
		start := l.pts[0]
		near(t, "azimuth line starts at the horizon", p.horizonTerm(start.x, start.y), 0, 1e-9)
	}
}

func TestWuLineAndClip(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	wuLine(img, 2, 10, 17, 10, [3]float64{255, 255, 255}, 1)
	lit := 0
	for x := 0; x < 20; x++ {
		for y := 0; y < 20; y++ {
			if img.Pix[y*img.Stride+4*x] > 0 {
				lit++
				if x < 2 || x > 17 || y < 9 || y > 10 {
					t.Errorf("stray pixel at (%d, %d)", x, y)
				}
			}
		}
	}
	if lit < 15 {
		t.Errorf("only %d pixels lit", lit)
	}
	if _, _, _, _, ok := clipLine(-50, -50, -10, -5, 0, 0, 19, 19); ok {
		t.Error("segment wholly outside was kept")
	}
	x0, y0, x1, y1, ok := clipLine(-10, 10, 100, 10, 0, 0, 19, 19)
	if !ok || x0 != 0 || math.Abs(x1-19) > 1e-9 || y0 != 10 || y1 != 10 {
		t.Errorf("clip = %v %v %v %v %v", x0, y0, x1, y1, ok)
	}
}

func TestGridToggle(t *testing.T) {
	s := newTestSky(t)
	if !s.Grid() {
		t.Fatal("grid should start on")
	}
	img := func() *image.RGBA {
		r := s.CreateRenderer().(*renderer)
		r.size = fyne.NewSize(1000, 700)
		return r.draw(1000, 700).(*image.RGBA)
	}
	on := img()
	s.SetGrid(false)
	if s.Grid() {
		t.Fatal("grid should be off")
	}
	off := img()
	if bytes.Equal(on.Pix, off.Pix) {
		t.Error("switching the grid off changed nothing")
	}
}

func TestGridToggleHidesLabels(t *testing.T) {
	s := newTestSky(t)
	r := s.CreateRenderer()
	r.Layout(fyne.NewSize(1000, 700))
	with := len(r.Objects())
	s.SetGrid(false)
	r.Layout(fyne.NewSize(1000, 700))
	without := len(r.Objects())
	if with <= without {
		t.Errorf("objects with grid %d, without %d: labels were not removed", with, without)
	}
}

func TestSetPlaceRedrawsForNewSite(t *testing.T) {
	s := newTestSky(t)
	hexham := len(s.visible)
	when := s.Time()

	sydney, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	s.SetPlace(astro.Site{Lat: -33.87, Lon: 151.21}, "Sydney", sydney)
	if s.Time() != when {
		t.Errorf("moment changed from %v to %v", when, s.Time())
	}
	if len(s.visible) == hexham {
		t.Error("same stars visible from Sydney as from Hexham")
	}

	// Rigel at 21:00 UTC on 2026-12-07 is 14.7° up and at azimuth 129° from
	// Hexham (the user's own figures); from Kielder it should be close by.
	s.SetPlace(astro.Site{Lat: 54.97, Lon: -2.10}, "Hexham", time.UTC)
	rigel := s.altAz(t, 1713)
	near(t, "Rigel alt from Hexham", rigel[0], 14.7, 0.15)
	near(t, "Rigel az from Hexham", rigel[1], 129, 0.5)
	s.SetPlace(astro.Site{Lat: 55.23, Lon: -2.59}, "Kielder", time.UTC)
	k := s.altAz(t, 1713)
	if math.Abs(k[0]-rigel[0]) > 0.5 || math.Abs(k[0]-rigel[0]) < 0.001 {
		t.Errorf("Rigel altitude from Kielder %.3f vs Hexham %.3f", k[0], rigel[0])
	}
}

// altAz returns the altitude and azimuth of the catalogue star with the
// given HR number for the sky's current site and time.
func (s *Sky) altAz(t *testing.T, hr int) [2]float64 {
	t.Helper()
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	for _, st := range s.stars {
		if st.HR == hr {
			ra, dec := astro.Precess(st.RA, st.Dec, jd)
			alt, az := astro.Horizontal(ra, dec, lst, s.site.Lat)
			return [2]float64{alt, az}
		}
	}
	t.Fatalf("HR %d not in catalogue", hr)
	return [2]float64{}
}

func TestSunAndSkyBrightnessThroughTheDay(t *testing.T) {
	s := newTestSky(t)
	at := func(h, m int) {
		s.SetTime(time.Date(2026, 12, 7, h, m, 0, 0, time.UTC))
	}
	at(13, 45)
	if a := s.SunAltitude(); a < 5 || a > 12 {
		t.Errorf("Sun altitude at 13:45 = %.1f, want 5-12", a)
	}
	// The Sun is in the south-west at that hour, and above the horizon.
	if d := s.sunDir; d[2] <= 0 || d[0] >= 0 || d[1] >= 0 {
		t.Errorf("Sun direction at 13:45 = %v, want south-west and up", d)
	}
	at(21, 0)
	if a := s.SunAltitude(); a > -18 {
		t.Errorf("Sun altitude at 21:00 = %.1f, want below -18", a)
	}

	// Sunset at Hexham is about 15:35; properly dark (Sun below -18°) is
	// about 18:00. The sky only ever gets darker through the evening.
	lum := func(c [3]float64) float64 { return c[0] + c[1] + c[2] }
	prevLum, prevAlt := math.Inf(1), math.Inf(1)
	var dark time.Time
	for tm := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC); tm.Hour() < 22; tm = tm.Add(5 * time.Minute) {
		s.SetTime(tm)
		l := lum(skyColourAt(s.SunAltitude()))
		if l > prevLum+1e-9 || s.SunAltitude() > prevAlt {
			t.Fatalf("sky got brighter at %v", tm)
		}
		prevLum, prevAlt = l, s.SunAltitude()
		if dark.IsZero() && s.SunAltitude() < -18 {
			dark = tm
		}
	}
	if dark.Hour() != 17 && dark.Hour() != 18 {
		t.Errorf("properly dark from %v, want about 18:00", dark)
	}
}

func TestSkyColourAndStarFade(t *testing.T) {
	if got := skyColourAt(-40); got != skyColour {
		t.Errorf("night sky %v, want %v", got, skyColour)
	}
	if skyColourAt(30)[2] <= skyColourAt(-40)[2]+100 {
		t.Error("day sky is not much brighter than night")
	}
	// Night-time stars, including the faintest drawn, are untouched.
	for _, m := range []float64{-1.4, 3, faintLimit} {
		if f := starFade(m, -40); f != 1 {
			t.Errorf("mag %v at night fades to %v", m, f)
		}
	}
	// By day nothing shows; at the end of civil twilight only the brightest do.
	if f := starFade(-1.46, 30); f != 0 {
		t.Errorf("Sirius in full day fades to %v, want 0", f)
	}
	if f := starFade(4, -6); f != 0 {
		t.Errorf("mag 4 at -6° fades to %v, want 0", f)
	}
	if f := starFade(-1, -6); f <= 0 {
		t.Errorf("mag -1 at -6° fades to %v, want visible", f)
	}
	// A faint star disappears before a bright one as the sky brightens.
	for alt := -18.0; alt < 8; alt += 0.5 {
		if starFade(5, alt) > starFade(2, alt) {
			t.Errorf("at %v° a mag 5 star is more visible than mag 2", alt)
		}
	}
}

func TestSunIsDrawnByDayAndNotByNight(t *testing.T) {
	s := newTestSky(t)
	s.SetView(View{Az: 225, Alt: 10, FOV: 100})
	s.SetTime(time.Date(2026, 12, 7, 13, 45, 0, 0, time.UTC))
	size := fyne.NewSize(1000, 700)
	day := software.Render(container.NewGridWrap(size, s), test.Theme())
	p := newProjection(s.view, float64(day.Bounds().Dx()), float64(day.Bounds().Dy()))
	x, y, ok := p.project(s.sunDir)
	if !ok {
		t.Fatal("Sun not in view")
	}
	r, g, b, _ := day.At(int(x), int(y)).RGBA()
	if r>>8 < 0xe0 || g>>8 < 0xe0 || b>>8 < 0x90 {
		t.Errorf("pixel at the Sun is %02x%02x%02x, want a pale disc", r>>8, g>>8, b>>8)
	}
	if r, g, b, _ := day.At(700, 40).RGBA(); b>>8 < 0x60 || (r>>8) > (b>>8) {
		t.Errorf("daytime sky is %02x%02x%02x, want blue", r>>8, g>>8, b>>8)
	}
	s.SetTime(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	night := software.Render(container.NewGridWrap(size, s), test.Theme())
	if r, g, b, _ := night.At(500, 100).RGBA(); r>>8 > 0x40 || g>>8 > 0x40 || b>>8 > 0x60 {
		t.Errorf("night sky is %02x%02x%02x, want dark", r>>8, g>>8, b>>8)
	}
}

func TestSunCaption(t *testing.T) {
	for _, c := range []struct {
		app, trueAlt float64
		want         string
	}{
		{8.46, 8.0, "Sun 8.5° above the horizon"},
		{-0.2, -0.8, "Sun on the horizon, its upper edge still showing"},
		{-3, -3.2, "Sun 3.0° below the horizon: civil twilight"},
		{-20, -20, "Sun 20.0° below the horizon: night"},
	} {
		if got := sunCaption(c.app, c.trueAlt); got != c.want {
			t.Errorf("sunCaption(%v, %v) = %q, want %q", c.app, c.trueAlt, got, c.want)
		}
	}
}

// moonTestSky shows the first-quarter-ish Moon of 2026-12-16 18:30 UTC from
// Hexham, 31° up in the south, with the Sun well below the western horizon.
func moonTestSky(t *testing.T, v View) *Sky {
	s := newTestSky(t)
	s.SetTime(time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC))
	s.SetView(v)
	return s
}

func renderPixels(s *Sky) *image.RGBA {
	r := s.CreateRenderer().(*renderer)
	r.size = fyne.NewSize(1000, 700)
	return r.draw(1000, 700).(*image.RGBA)
}

func brightness(img *image.RGBA, x, y float64) int {
	i := img.PixOffset(int(x), int(y))
	return int(img.Pix[i]) + int(img.Pix[i+1]) + int(img.Pix[i+2])
}

func TestMoonPhaseAndPosition(t *testing.T) {
	s := moonTestSky(t, View{Az: 193, Alt: 31, FOV: 12})
	lit, waxing := s.MoonLit()
	if !waxing || lit < 0.40 || lit > 0.50 {
		t.Errorf("Moon lit %.2f waxing %v, want about 45%% and waxing", lit, waxing)
	}
	if a := s.MoonAltitude(); a < 29 || a > 34 {
		t.Errorf("Moon altitude %.1f, want about 31", a)
	}
}

func TestMoonLitEdgeFacesTheSun(t *testing.T) {
	s := moonTestSky(t, View{Az: 193, Alt: 31, FOV: 12})
	p := newProjection(s.view, 1000, 700)
	m, ok := s.moonOnScreen(&p, moonMinRadius)
	if !ok {
		t.Fatal("Moon not on screen")
	}
	if m.rad < 15 || m.rad > 30 {
		t.Errorf("Moon radius %.1f px at a 12° field, want the true half degree, about 22", m.rad)
	}
	img := renderPixels(s)
	towards := brightness(img, m.x+0.7*m.rad*m.dx, m.y+0.7*m.rad*m.dy)
	away := brightness(img, m.x-0.7*m.rad*m.dx, m.y-0.7*m.rad*m.dy)
	if towards < 450 || away > 250 {
		t.Errorf("brightness towards the Sun %d and away %d: the lit edge should face the Sun", towards, away)
	}
	// The Sun is low in the south-west, so the lit edge points down and to the right.
	if m.dx <= 0 || m.dy <= 0 {
		t.Errorf("lit edge direction (%.2f, %.2f), want down and right on screen", m.dx, m.dy)
	}
}

func TestMoonLitEdgeFollowsTheSunAcrossTheSky(t *testing.T) {
	// Whatever the view, the screen direction of the lit edge must agree
	// with the screen direction of the great circle to the Sun.
	for _, v := range []View{{Az: 193, Alt: 31, FOV: 60}, {Az: 150, Alt: 60, FOV: 90}, {Az: 250, Alt: 10, FOV: 100}} {
		s := moonTestSky(t, v)
		p := newProjection(s.view, 1000, 700)
		m, ok := s.moonOnScreen(&p, moonMinRadius)
		if !ok {
			continue
		}
		// Walk 1° towards the Sun from the Moon and see where that lands.
		sun, mo := s.sunDir, s.moonDir
		dot := mo[0]*sun[0] + mo[1]*sun[1] + mo[2]*sun[2]
		var q [3]float64
		var n float64
		for i := range q {
			q[i] = sun[i] - dot*mo[i]
			n += q[i] * q[i]
		}
		n = math.Sqrt(n)
		a := math.Pi / 180
		var w [3]float64
		for i := range w {
			w[i] = mo[i]*math.Cos(a) + q[i]/n*math.Sin(a)
		}
		x, y, ok := p.project(w)
		if !ok {
			t.Fatal("not projectable")
		}
		l := math.Hypot(x-m.x, y-m.y)
		near(t, "dx", m.dx, (x-m.x)/l, 0.02)
		near(t, "dy", m.dy, (y-m.y)/l, 0.02)
	}
}

func TestMoonIsLabelledOnlyWhenInView(t *testing.T) {
	hasMoon := func(s *Sky) bool {
		r := s.CreateRenderer()
		r.Layout(fyne.NewSize(1000, 700))
		for _, o := range r.Objects() {
			if txt, ok := o.(*canvas.Text); ok && txt.Text == "Moon" {
				return true
			}
		}
		return false
	}
	if !hasMoon(moonTestSky(t, View{Az: 193, Alt: 31, FOV: 60})) {
		t.Error("no Moon label with the Moon in view")
	}
	if hasMoon(moonTestSky(t, View{Az: 0, Alt: 30, FOV: 60})) {
		t.Error("Moon label with the Moon behind the viewer")
	}
	// Below the horizon: 2026-12-16 06:00 UTC, Moon about 40° down.
	s := newTestSky(t)
	s.SetTime(time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 193, Alt: 20, FOV: 100})
	if hasMoon(s) {
		t.Error("Moon label with the Moon below the horizon")
	}
}

func TestMoonParallaxLowersIt(t *testing.T) {
	s := moonTestSky(t, View{Az: 193, Alt: 31, FOV: 60})
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	ra, dec, _ := astro.MoonEquatorial(jd)
	geo, _ := astro.Horizontal(ra, dec, lst, s.site.Lat)
	if drop := geo - s.MoonAltitude(); drop < 0.6 || drop > 1.0 {
		t.Errorf("topocentric Moon is %.2f° below the geocentric one, want 0.6-1.0", drop)
	}
}

func TestMoonCaption(t *testing.T) {
	for _, c := range []struct {
		alt, lit float64
		waxing   bool
		want     string
	}{
		{31.44, 0.452, true, "Moon 45% lit, waxing crescent, 31.4° above the horizon"},
		{-8.2, 0.996, false, "Moon 100% lit, full moon, 8.2° below the horizon"},
		{5, 0.0, false, "Moon 0% lit, new moon, 5.0° above the horizon"},
	} {
		if got := moonCaption(c.alt, c.lit, c.waxing); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestFullMoonIsLitAllOver(t *testing.T) {
	s := newTestSky(t)
	// Full Moon, 2026-12-24 about 01:28 UTC; it is up in the west-north-west
	// before dawn.
	s.SetTime(time.Date(2026, 12, 24, 1, 28, 0, 0, time.UTC))
	d := s.moonDir
	alt := math.Asin(d[2]) * 180 / math.Pi
	az := math.Mod(math.Atan2(d[0], d[1])*180/math.Pi+360, 360)
	if lit, _ := s.MoonLit(); lit < 0.99 {
		t.Fatalf("lit %.3f at full moon", lit)
	}
	s.SetView(View{Az: az, Alt: alt, FOV: 12})
	p := newProjection(s.view, 1000, 700)
	m, ok := s.moonOnScreen(&p, moonMinRadius)
	if !ok {
		t.Fatalf("Moon not on screen (alt %.1f az %.1f)", alt, az)
	}
	img := renderPixels(s)
	for _, o := range [][2]float64{{0, 0}, {0.6, 0}, {-0.6, 0}, {0, 0.6}, {0, -0.6}} {
		if b := brightness(img, m.x+o[0]*m.rad, m.y+o[1]*m.rad); b < 450 {
			t.Errorf("full Moon at offset %v has brightness %d, want it all lit", o, b)
		}
	}
}

// bodyEdges are checked at the moments the Night list gives for them: the
// upper edge of the Sun or Moon should be on the drawn horizon.
func TestListedRiseAndSetPutTheUpperEdgeOnTheHorizon(t *testing.T) {
	s := newTestSky(t)
	for _, day := range []int{7, 13, 17, 30} {
		n := night.Compute(time.Date(2026, 12, day, 14, 0, 0, 0, time.UTC), s.site, time.UTC)
		for _, e := range append(append([]night.Event{}, n.Evening[:1]...), n.Morning[len(n.Morning)-1:]...) {
			s.SetTime(e.Time)
			// Rounded to the minute the Sun can have moved 0.1° either way.
			if top := s.sunApp + astro.SunRadius; math.Abs(top) > 0.12 {
				t.Errorf("%d Dec %s %v: Sun's upper edge %.3f° from the horizon", day, e.Name, e.Time.Format("15:04"), top)
			}
			if got := sunCaption(s.sunApp, s.sunAlt); e.Name == "Sunset" && s.sunApp < -astro.SunRadius-0.12 {
				t.Errorf("%d Dec sunset caption %q: Sun well below the horizon", day, got)
			}
		}
		for _, e := range n.Moon {
			s.SetTime(e.Time)
			// The Moon moves up to 0.25° a minute against the horizon.
			if top := s.moonApp + astro.MoonRadius(s.moonDist); math.Abs(top) > 0.2 {
				t.Errorf("%d Dec %s %v: Moon's upper edge %.3f° from the horizon", day, e.Name, e.Time.Format("15:04"), top)
			}
		}
	}
}

func TestSunIsDrawnAtTheListedSunsetAndGoneAfter(t *testing.T) {
	s := newTestSky(t)
	n := night.Compute(time.Date(2026, 12, 17, 14, 0, 0, 0, time.UTC), s.site, time.UTC)
	sunset := n.Evening[0].Time
	s.SetView(View{Az: 220, Alt: 10, FOV: 40})
	hasLabel := func() bool {
		r := s.CreateRenderer()
		r.Layout(fyne.NewSize(1000, 700))
		for _, o := range r.Objects() {
			if txt, ok := o.(*canvas.Text); ok && txt.Text == "Sun" {
				return true
			}
		}
		return false
	}
	s.SetTime(sunset.Add(-time.Minute))
	if !hasLabel() {
		t.Error("no Sun a minute before the listed sunset")
	}
	s.SetTime(sunset)
	if !hasLabel() {
		t.Errorf("no Sun at the listed sunset, %v (centre %.2f°)", sunset, s.sunApp)
	}
	s.SetTime(sunset.Add(4 * time.Minute))
	if hasLabel() {
		t.Error("the Sun is still drawn four minutes after sunset")
	}
	if got := sunCaption(s.sunApp, s.sunAlt); !strings.Contains(got, "civil twilight") {
		t.Errorf("caption four minutes after sunset %q", got)
	}
}

func TestStarsJustBelowTheHorizonAreLiftedIntoView(t *testing.T) {
	// Refraction lifts a star by about half a degree at the horizon: those up
	// to about 0.6° below it are drawn, just above it, and none lower than
	// about 0.7° (the slack of horizonSlack lets in one a hair lower).
	s := newTestSky(t)
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	lifted, tooLow := 0, 0
	for _, st := range s.stars {
		ra, dec := astro.Precess(st.RA, st.Dec, jd)
		alt, az := astro.Horizontal(ra, dec, lst, s.site.Lat)
		d := direction(astro.Apparent(alt), az)
		shown := false
		for _, v := range s.visible {
			if v.dir == d && v.mag == st.Mag {
				shown = true
				break
			}
		}
		switch {
		case alt < 0 && alt > -0.5 && shown:
			lifted++
		case alt < -0.85 && shown:
			tooLow++
		}
	}
	if lifted == 0 {
		t.Error("no star just below the horizon was lifted into view")
	}
	if tooLow != 0 {
		t.Errorf("%d stars more than 0.85° below the horizon are drawn", tooLow)
	}
	// A star is drawn down to horizonSlack below the horizon, so that it is
	// there at its rise or set time listed to the nearest minute.
	for _, v := range s.visible {
		if v.dir[2] < -math.Sin(horizonSlack*math.Pi/180)-1e-9 {
			t.Fatalf("a star is drawn below the horizon: %v", v.dir)
		}
	}
}
