package skyview

import (
	"image"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"

	"planetarium/internal/catalog"
	"planetarium/internal/find"
)

func withMessier(t *testing.T, s *Sky) {
	t.Helper()
	f, err := os.Open("../../data/messier.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	objs, err := catalog.ParseMessier(f)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMessier(objs)
}

func messierIndex(s *Sky) *find.Index {
	ix := find.NewIndex(s.stars, s.names)
	ix.SetMessier(s.messier)
	return ix
}

func messierNumber(t *testing.T, s *Sky, n int) int {
	t.Helper()
	for i, m := range s.messier {
		if m.Number == n {
			return i
		}
	}
	t.Fatalf("no M%d", n)
	return -1
}

// andromedaNight is M31 high in the south-east on the evening of the test
// night, with the constellations drawn and the view on it.
func andromedaNight(t *testing.T) *Sky {
	t.Helper()
	s := newTestSky(t)
	withConstellations(t, s)
	withMessier(t, s)
	s.SetTime(time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC))
	s.SetView(View{Az: 146, Alt: 60, FOV: 70})
	return s
}

func revealMessier(t *testing.T, s *Sky, query string) Reveal {
	t.Helper()
	ms := messierIndex(s).Search(query)
	if len(ms) == 0 {
		t.Fatalf("%q finds nothing", query)
	}
	r, ok := s.Reveal(ms[0])
	if !ok {
		t.Fatalf("could not reveal %q", query)
	}
	return r
}

// messierPixel is where M31 is drawn.
func messierPixel(t *testing.T, s *Sky, n int) (x, y float64) {
	t.Helper()
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	x, y, ok := p.project(s.messierPos[messierNumber(t, s, n)].dir)
	if !ok {
		t.Fatalf("M%d not projectable", n)
	}
	return x, y
}

func TestRevealFindsAndromedaByNameOrNumberAndCentresIt(t *testing.T) {
	for _, q := range []string{"M31", "m 31", "Messier 31", "NGC 224", "Andromeda Galaxy"} {
		s := andromedaNight(t)
		r := revealMessier(t, s, q)
		if r.Vis != Above || r.Alt < 20 {
			t.Fatalf("%q: M31 at 19:00: %+v", q, r)
		}
		if r.Label != "Andromeda Galaxy (M31)" {
			t.Errorf("%q labelled %q", q, r.Label)
		}
		if s.View().FOV != 70 {
			t.Errorf("%q: field of view changed to %v", q, s.View().FOV)
		}
		x, y := messierPixel(t, s, 31)
		if math.Hypot(x-500, y-350) > 1 {
			t.Errorf("%q: M31 at (%.1f, %.1f), want the middle (500, 350)", q, x, y)
		}
		if s.Selected() != "Andromeda Galaxy (M31)" {
			t.Errorf("%q: card is for %q", q, s.Selected())
		}
	}
}

func TestMessierCardDescribesItAndSaysWhatItIsNear(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	text := infoText(s)
	for _, want := range []string{
		"Andromeda Galaxy (M31)",
		"Spiral galaxy, NGC 224",
		"Magnitude 3.4, 190′ × 60′ across",
		"Guide star ν Andromedae (magnitude 4.5), 1.4° away", // the usual star to hop from
		"Hop 1.4° west: position angle 279°, from north through east",
		"As the view is drawn, that is up and to the right",
		"RA 0h 42m 42.0s  Dec +41° 16′ 00″ (J2000)",
		"Altitude ",
		"Transits ", // the passage lines follow, as for a star
		"Best view tonight",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}
	// At Hexham M31 is circumpolar, so it neither rises nor sets.
	if !strings.Contains(text, "Above the horizon all night") {
		t.Errorf("card should say M31 is up all night:\n%s", text)
	}
}

func TestMessierMarkersAreDrawnAndToggle(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	x, y := messierPixel(t, s, 31)
	lit := func() int {
		img := software.Render(container.NewGridWrap(fyne.NewSize(1000, 700), s), test.Theme())
		return markerPixels(img, x, y)
	}
	if n := lit(); n < 10 {
		t.Errorf("only %d marker pixels round M31", n)
	}
	s.SetMessierMarks(false)
	if n := lit(); n != 0 {
		t.Errorf("%d marker pixels with the markers off", n)
	}
	if _, ok := textObjects(s)["M31 Andromeda Galaxy"]; ok {
		t.Error("M31 written with the markers off")
	}
}

// markerPixels counts the pixels near (x, y) tinted like the Messier markers:
// more red and blue than green.
func markerPixels(img image.Image, x, y float64) int {
	n := 0
	for py := int(y) - 20; py <= int(y)+20; py++ {
		for px := int(x) - 30; px <= int(x)+30; px++ {
			r, g, b, _ := img.At(px, py).RGBA()
			if r>>8 > 120 && b>>8 > 120 && g>>8 < (r>>8)-30 && g>>8 < (b>>8)-30 {
				n++
			}
		}
	}
	return n
}

func TestMessierNumbersAndSelectedNameAreWritten(t *testing.T) {
	s := andromedaNight(t)
	objs := textObjects(s)
	if objs["M31"] == nil {
		t.Errorf("M31 has no number written")
	}
	revealMessier(t, s, "M31")
	if textObjects(s)["M31 Andromeda Galaxy"] == nil {
		t.Errorf("the selected M31 is not written with its name")
	}
}

func TestClickingAMessierMarkerSelectsIt(t *testing.T) {
	s := andromedaNight(t)
	x, y := messierPixel(t, s, 31)
	s.selectAt(x+2, y+1, testSize)
	if s.Selected() != "Andromeda Galaxy (M31)" {
		t.Errorf("click on M31 selected %q", s.Selected())
	}
	// A click on the written number does as well.
	s.Deselect()
	s.CreateRenderer().Layout(testSize)
	for _, h := range s.nameHits {
		if h.sel.kind == selMessier && s.messier[h.sel.messier].Number == 31 {
			s.selectAt(float64(h.box.pos.X+h.box.size.Width/2), float64(h.box.pos.Y+h.box.size.Height/2), testSize)
		}
	}
	if s.Selected() != "Andromeda Galaxy (M31)" {
		t.Errorf("click on the number selected %q", s.Selected())
	}
}

func TestRevealMessierBelowTheHorizonSaysSo(t *testing.T) {
	s := andromedaNight(t)
	s.SetTime(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC)) // the globular cluster M4 is far down at night in December
	r := revealMessier(t, s, "M4")
	if r.Vis != Below || r.Alt >= 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Describe("noon"), "below the horizon") {
		t.Errorf("%q", r.Describe("noon"))
	}
	if text := infoText(s); !strings.Contains(text, "below the horizon") {
		t.Errorf("card:\n%s", text)
	}
}

func TestRevealMessierInDaylightSaysTheSkyIsTooBright(t *testing.T) {
	s := andromedaNight(t)
	s.SetTime(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	r := revealMessier(t, s, "M31")
	if r.Vis == Above && !r.Hidden {
		t.Errorf("M31 at noon, %+v", r)
	}
}

func TestMessierCardHasRiseAndSetLinks(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M2") // M2 rises and sets from Hexham on this night
	text := infoText(s)
	if !strings.Contains(text, "Rises ") || !strings.Contains(text, "Sets ") {
		t.Fatalf("card:\n%s", text)
	}
	if len(s.cardLinks(len(s.Info()))) < 3 {
		t.Errorf("the rise, set and best view lines should be links: %+v", s.cardLinks(len(s.Info())))
	}
}

func TestMessierPositionsAreInStepWithTheTime(t *testing.T) {
	s := andromedaNight(t)
	before := s.messierPos[messierNumber(t, s, 31)]
	s.SetTime(s.Time().Add(2 * time.Hour))
	after := s.messierPos[messierNumber(t, s, 31)]
	if math.Abs(after.az-before.az) < 5 {
		t.Errorf("M31 azimuth %.1f then %.1f two hours on", before.az, after.az)
	}
}
