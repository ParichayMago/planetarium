package skyview

import (
	"math"
	"testing"
	"time"
)

// at returns a unit vector at the given altitude and azimuth in degrees.
func at(alt, az float64) [3]float64 { return direction(alt, az) }

func angle(a, b [3]float64) float64 {
	return math.Acos(math.Max(-1, math.Min(1, a[0]*b[0]+a[1]*b[1]+a[2]*b[2]))) * 180 / math.Pi
}

func TestNoMoonlightWhenTheMoonIsDownOrTheSunIsUp(t *testing.T) {
	d := at(30, 180)
	if m := newMoonlight(d, -10, 10, -40); m != nil {
		t.Error("moonlight from a Moon well below the horizon")
	}
	if m := newMoonlight(d, 40, 10, 20); m != nil {
		t.Error("moonlight in full daylight")
	}
	if m := newMoonlight(d, 40, 10, -40); m == nil {
		t.Error("no moonlight from a full Moon high in a dark sky")
	}
	// New Moon: phase angle near 180° gives almost no light.
	if m := newMoonlight(d, 40, 179, -40); m != nil {
		if b := m.brightness(at(40, 180)); b > 5 {
			t.Errorf("new Moon lights the sky by %.1f nL", b)
		}
	}
}

func TestMoonlightBrightnessTrends(t *testing.T) {
	moonDir := at(40, 180)

	// Closer to the Moon is brighter, out to about 40°.
	m := newMoonlight(moonDir, 40, 83, -40)
	prev := math.Inf(1)
	for _, rho := range []float64{3, 10, 20, 40} {
		// A point rho degrees from the Moon, straight up from it.
		b := m.brightness(at(40+rho, 180))
		if b >= prev {
			t.Errorf("sky %v° from the Moon (%.0f nL) is no darker than nearer (%.0f nL)", rho, b, prev)
		}
		prev = b
	}

	probe := at(60, 180)
	// A fuller Moon is brighter: phase angle 120° (a crescent) < 83° < 0° (full).
	var last float64
	for _, alpha := range []float64{150, 120, 83, 40, 5} {
		b := newMoonlight(moonDir, 40, alpha, -40).brightness(probe)
		if b <= last {
			t.Errorf("phase angle %v° gives %.0f nL, not more than a thinner Moon's %.0f", alpha, b, last)
		}
		last = b
	}

	// A higher Moon is brighter, and one on the horizon gives little.
	last = 0
	for _, alt := range []float64{2, 10, 25, 50, 80} {
		b := newMoonlight(at(alt, 180), alt, 83, -40).brightness(at(70, 0))
		if b <= last {
			t.Errorf("Moon at %v° gives %.0f nL, not more than a lower Moon's %.0f", alt, b, last)
		}
		last = b
	}
}

func TestMoonlightFadesAsTheSunRises(t *testing.T) {
	moonDir := at(40, 180)
	probe := at(60, 180)
	last := math.Inf(1)
	for _, sun := range []float64{-30, -18, -14, -10, -7, -4} {
		m := newMoonlight(moonDir, 40, 5, sun)
		b := 0.0
		if m != nil {
			b = m.brightness(probe)
		}
		if b > last+1e-9 {
			t.Errorf("Sun at %v°: moonlight %.0f nL, brighter than with the Sun lower", sun, b)
		}
		last = b
	}
	if last != 0 {
		t.Errorf("moonlight still %.1f nL at the end of civil twilight", last)
	}
}

func TestLimitingMagnitudes(t *testing.T) {
	if got := limitingMag(darkSkyNL); math.Abs(got-faintLimit) > 1e-6 {
		t.Errorf("limit in a moonless sky %.2f, want %.1f", got, faintLimit)
	}
	// A full Moon high in the sky leaves about 3.5-4.5 away from it.
	full := newMoonlight(at(50, 180), 50, 5, -40)
	lm := limitingMag(darkSkyNL + full.brightness(at(50, 0)))
	if lm < 3.3 || lm > 4.6 {
		t.Errorf("full Moon limiting magnitude %.2f, want about 4", lm)
	}
	// Near it the sky is worse.
	if near := limitingMag(darkSkyNL + full.brightness(at(55, 180))); near >= lm {
		t.Errorf("limit %.2f beside the Moon is no worse than %.2f far from it", near, lm)
	}
	// Brightness can only hide stars: it can't raise the limit or make it absurd.
	for _, b := range []float64{0, 10, 1e3, 1e6} {
		if l := limitingMag(darkSkyNL + b); l > faintLimit || l < -5 {
			t.Errorf("limit %.2f for %v nL", l, b)
		}
	}
}

func TestStarFadeAt(t *testing.T) {
	if f := starFadeAt(5, faintLimit+moonSkyLimit); f != 1 {
		t.Errorf("fade %v in a dark sky", f)
	}
	if f := starFadeAt(5, 3+moonSkyLimit); f != 0 {
		t.Errorf("a mag 5 star with a limit of 3 fades to %v, want gone", f)
	}
	if starFadeAt(5, 5) != 0 || starFadeAt(3.5, 5) != 1 {
		t.Error("fade should run from 1 to 0 over 1.5 magnitudes below the limit")
	}
}

// darkestIn is the smallest brightness in a size x size patch centred on (x, y),
// which finds the sky between the stars.
func darkestIn(img interface{ PixOffset(x, y int) int }, pix []uint8, x, y, size int) int {
	best := 1 << 30
	for dy := -size / 2; dy < size/2; dy++ {
		for dx := -size / 2; dx < size/2; dx++ {
			i := img.PixOffset(x+dx, y+dy)
			if b := int(pix[i]) + int(pix[i+1]) + int(pix[i+2]); b < best {
				best = b
			}
		}
	}
	return best
}

func TestMoonBrightensTheSkyNearItAndHidesFaintStars(t *testing.T) {
	s := newTestSky(t)
	// 2026-12-17 18:00 UTC: Sun 18° down, Moon 55% lit and 38° up in the south.
	s.SetTime(time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC))
	if s.MoonAltitude() < 35 || s.MoonAltitude() > 40 {
		t.Fatalf("Moon at %.1f°", s.MoonAltitude())
	}
	s.SetView(View{Az: 190, Alt: 40, FOV: 80})
	p := newProjection(s.view, 1000, 700)
	m, ok := s.moonOnScreen(&p, moonMinRadius)
	if !ok {
		t.Fatal("Moon not on screen")
	}
	img := renderPixels(s)
	nearSky := darkestIn(img, img.Pix, int(m.x)-30, int(m.y)+40, 20)
	farSky := darkestIn(img, img.Pix, 880, 640, 20)
	if nearSky <= farSky+25 {
		t.Errorf("sky beside the Moon %d is not clearly brighter than far from it %d", nearSky, farSky)
	}

	// The same moment with no Moon, for comparison: put it below the horizon.
	moonless := newTestSky(t)
	moonless.SetTime(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC))
	if moonless.MoonAltitude() > -2 {
		t.Skip("Moon up in the comparison sky")
	}
	if ml := newMoonlight(moonless.moonDir, moonless.moonApp, moonless.moonPhase, moonless.sunAlt); ml != nil {
		t.Error("moonlight with the Moon down")
	}

	// Stars: count those that survive within 20° of the Moon, against those
	// that would in a moonless sky.
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	if ml == nil {
		t.Fatal("no moonlight at 18:00 on the 17th")
	}
	var withMoon, without int
	for _, st := range s.visible {
		if angle(st.dir, s.moonDir) > 20 {
			continue
		}
		if starFadeAt(st.mag, ml.starLimit(st.dir)) > 0 {
			withMoon++
		}
		if starFadeAt(st.mag, faintLimit+moonSkyLimit) > 0 {
			without++
		}
	}
	if without < 20 || withMoon >= without*3/4 {
		t.Errorf("within 20° of the Moon %d stars show, against %d in a moonless sky", withMoon, without)
	}
	// And the faintest stars are all but gone right beside the Moon.
	for _, st := range s.visible {
		if angle(st.dir, s.moonDir) < 8 && st.mag > 5.5 && starFadeAt(st.mag, ml.starLimit(st.dir)) > 0.35 {
			t.Errorf("a mag %.1f star is still at %.0f%% %.1f° from the Moon", st.mag,
				100*starFadeAt(st.mag, ml.starLimit(st.dir)), angle(st.dir, s.moonDir))
		}
	}
}

func TestMoonlessNightIsUnchanged(t *testing.T) {
	// 7 Dec 21:00: the Moon is down, so the sky is exactly the plain night sky.
	s := newTestSky(t)
	if ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt); ml != nil {
		t.Skip("Moon is up at the test time")
	}
	img := renderPixels(s)
	p := newProjection(DefaultView(), 1000, 700)
	_ = p
	b := darkestIn(img, img.Pix, 500, 150, 10)
	want := int(skyColour[0] + skyColour[1] + skyColour[2])
	if b < want-3 || b > want+3 {
		t.Errorf("moonless sky brightness %d, want the night sky %d", b, want)
	}
}

func TestLiftGridMatchesDirectCalculation(t *testing.T) {
	s := newTestSky(t)
	s.SetTime(time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 190, Alt: 40, FOV: 80})
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	if ml == nil {
		t.Fatal("no moonlight")
	}
	const w, h = 1000, 700
	p := newProjection(s.view, w, h)
	g := newLiftGrid(ml, &p, w, h)
	worst := 0.0
	for _, pt := range [][2]int{{0, 0}, {999, 699}, {0, 699}, {999, 0}, {500, 350}, {333, 361}, {7, 8}, {123, 456}, {890, 12}, {640, 640}} {
		want := ml.lift(p.unproject(float64(pt[0])+0.5, float64(pt[1])+0.5))
		worst = math.Max(worst, math.Abs(g.at(pt[0], pt[1])-want))
	}
	if worst > 0.03 {
		t.Errorf("interpolated lift is up to %.3f from the exact value", worst)
	}
}
