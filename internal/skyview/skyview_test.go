package skyview

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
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
	v := DefaultView()
	if env := os.Getenv("SKY_VIEW"); env != "" {
		if _, err := fmt.Sscanf(env, "%g,%g,%g", &v.Az, &v.Alt, &v.FOV); err != nil {
			t.Fatal(err)
		}
	}
	s.SetView(v)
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
