package skyview

import (
	"image/png"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

func TestProject(t *testing.T) {
	x, y := Project(90, 123)
	if math.Abs(x) > 1e-12 || math.Abs(y) > 1e-12 {
		t.Errorf("zenith at (%g, %g), want centre", x, y)
	}
	for _, c := range []struct {
		az, wx, wy float64
	}{{0, 0, -1}, {90, -1, 0}, {180, 0, 1}, {270, 1, 0}} {
		x, y := Project(0, c.az)
		if math.Abs(x-c.wx) > 1e-12 || math.Abs(y-c.wy) > 1e-12 {
			t.Errorf("horizon az %g at (%g, %g), want (%g, %g)", c.az, x, y, c.wx, c.wy)
		}
	}
}

func TestBrighterStarsAreBigger(t *testing.T) {
	prev := float32(0)
	for m := 6.5; m >= -1.5; m -= 0.5 {
		r := StarRadius(m)
		if r <= prev && m < 6.5 {
			t.Fatalf("radius at mag %.1f = %g, not larger than %g", m, r, prev)
		}
		prev = r
	}
}

func TestRenderSnapshot(t *testing.T) {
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
	when := time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)
	site := astro.Site{Lat: 54.97, Lon: -2.10}
	sky := New(stars, site, "Hexham  "+FormatSite(site), time.UTC, when)
	img := software.Render(container.NewGridWrap(fyne.NewSize(860, 860), sky), test.Theme())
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
	if !strings.Contains(FormatSite(site), "54.97°N 2.10°W") {
		t.Errorf("FormatSite = %q", FormatSite(site))
	}
}
