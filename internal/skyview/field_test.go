package skyview

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"
)

func renderSky(s *Sky) image.Image {
	return software.Render(container.NewGridWrap(fyne.NewSize(1000, 700), s), test.Theme())
}

// fieldPixel is a pixel the colour of the field circle's line: green stands
// out from white stars and the violet markers.
func isFieldColour(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return g>>8 > 0xb0 && r>>8 > 0x70 && r>>8 < 0xd0 && b>>8 < 0xa0 && g>>8 > r>>8+20
}

// onCircle counts how many of the circle's points are drawn, looking at the
// pixels beside each.
func onCircle(t *testing.T, img image.Image, s *Sky, line [][3]float64, lit func(image.Image, int, int) bool) (hit, total int) {
	t.Helper()
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	for _, d := range line {
		x, y, ok := p.project(d)
		if !ok || x < 2 || y < 2 || x > float64(testSize.Width)-2 || y > float64(testSize.Height)-2 {
			continue
		}
		total++
		found := false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if lit(img, int(x)+dx, int(y)+dy) {
					found = true
				}
			}
		}
		if found {
			hit++
		}
	}
	return hit, total
}

func TestCircleOnSkyIsAtTheRightAngleEverywhere(t *testing.T) {
	for _, c := range [][3]float64{direction(40, 100), direction(89.9, 0), direction(0, 270), direction(-30, 10)} {
		line := circleOnSky(c, 0.5)
		if len(line) < 3 || line[0] != line[len(line)-1] && math.Abs(line[0][0]-line[len(line)-1][0]) > 1e-9 {
			t.Fatalf("circle isn't closed: %d points", len(line))
		}
		for _, d := range line {
			near(t, "angle to centre", math.Acos(dot3(c, d))*180/math.Pi, 0.5, 1e-6)
			near(t, "length", math.Sqrt(dot3(d, d)), 1, 1e-9)
		}
	}
}

func TestFieldCircleIsDrawnCentredOnTheSelectionAndToggles(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	if s.Field() || len(s.FieldDiameters()) != 1 || s.FieldDiameters()[0] != 1 {
		t.Fatalf("field starts on=%v, %v°", s.Field(), s.FieldDiameters())
	}
	s.SetField(true)
	s.FrameField()
	circles := s.fieldCircles()
	if len(circles) != 2 {
		t.Fatalf("%d circles for M31 with the field on, want the field and the galaxy's length", len(circles))
	}
	img := renderSky(s)
	hit, total := onCircle(t, img, s, circles[0].line, isFieldColour)
	if total < 80 || hit < total*9/10 {
		t.Errorf("field circle drawn at %d of %d points", hit, total)
	}
	// M31 is in the middle of it.
	x, y := messierPixel(t, s, 31)
	if math.Hypot(x-500, y-350) > 1 {
		t.Errorf("M31 at (%.1f, %.1f) after framing", x, y)
	}
	if isFieldColour(img, 500, 350) {
		t.Error("the middle of the field circle is filled")
	}
	s.SetField(false)
	if len(s.fieldCircles()) != 0 {
		t.Error("circles with the field off")
	}
	if hit, _ := onCircle(t, renderSky(s), s, circles[0].line, isFieldColour); hit != 0 {
		t.Errorf("%d points still drawn with the field off", hit)
	}
}

func TestGalaxyAndFieldCirclesShareOneScale(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	s.SetField(true)
	s.SetFieldDiameters(1)
	s.FrameField()
	circles := s.fieldCircles()
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	// The widest the circle gets across the window, in pixels.
	width := func(line [][3]float64) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, d := range line {
			x, _, ok := p.project(d)
			if !ok {
				t.Fatal("circle not projectable")
			}
			lo, hi = math.Min(lo, x), math.Max(hi, x)
		}
		return hi - lo
	}
	field, galaxy := width(circles[0].line), width(circles[1].line)
	// 190′ is 3.1667° against 1°.
	near(t, "galaxy width over field width", galaxy/field, 190.0/60, 0.03)
	// The field fills a good part of the window, as it was framed to.
	if field < 100 || field > 600 {
		t.Errorf("field circle is %.0f px across", field)
	}
	// The whole galaxy circle is in the window.
	if galaxy > float64(testSize.Height) {
		t.Errorf("galaxy circle %.0f px across does not fit the %v px window", galaxy, testSize.Height)
	}
}

func TestFrameFieldHoldsTheGalaxyWhenItIsBiggerThanTheField(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	s.SetField(true)
	s.SetFieldDiameters(0.5)
	s.FrameField()
	small := s.View().FOV
	s.SetFieldDiameters(5)
	s.FrameField()
	if big := s.View().FOV; big <= small {
		t.Errorf("field of view %.1f° for a 5° field, %.1f° for a 0.5° one", big, small)
	}
	// A 0.5° field is smaller than the galaxy, so the galaxy sets the zoom: no
	// closer than it would be with a 3.2° field.
	s.SetFieldDiameters(3.2)
	s.FrameField()
	near(t, "zoom for a field the galaxy's length", small, s.View().FOV, 0.01)
}

func TestFieldCircleAndGalaxyAreLabelled(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	s.SetField(true)
	s.FrameField()
	objs := textObjects(s)
	if objs["1° field"] == nil {
		t.Error("the field circle has no label")
	}
	if objs["M31, 190′ long"] == nil {
		t.Error("the galaxy's circle has no label")
	}
	s.SetFieldDiameters(0.25)
	if textObjects(s)["0.25° field"] == nil {
		t.Error("label doesn't follow the diameter")
	}
}

func TestFieldCircleWithNothingSelectedIsAtTheMiddleOfTheView(t *testing.T) {
	s := andromedaNight(t)
	s.SetView(View{Az: 200, Alt: 40, FOV: 20})
	s.SetField(true)
	if got := s.FieldCentreName(); got != "the middle of the view" {
		t.Errorf("centre is %q", got)
	}
	c := s.fieldCircles()
	if len(c) != 1 {
		t.Fatalf("%d circles", len(c))
	}
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	var sx, sy float64
	for _, d := range c[0].line {
		x, y, _ := p.project(d)
		sx, sy = sx+x, sy+y
	}
	n := float64(len(c[0].line))
	if math.Hypot(sx/n-500, sy/n-350) > 1 {
		t.Errorf("circle centred at (%.1f, %.1f)", sx/n, sy/n)
	}
	// With a star selected it follows the star.
	s.Reveal(messierIndex(s).Search("Mizar")[0])
	if got := s.FieldCentreName(); got != "Mizar" {
		t.Errorf("centre is %q", got)
	}
	// A constellation has no place of its own.
	s.Reveal(messierIndex(s).Search("Lyra")[0])
	if got := s.FieldCentreName(); got != "the middle of the view" {
		t.Errorf("centre is %q", got)
	}
}

func TestFieldCardLineSaysHowMuchOfTheGalaxyAFieldTakes(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	if strings.Contains(infoText(s), "Longest side") {
		t.Errorf("the card compares sizes with the field off:\n%s", infoText(s))
	}
	s.SetField(true)
	if text := infoText(s); !strings.Contains(text, "Longest side 3.17°: a 1° field spans 32% of it") {
		t.Errorf("card:\n%s", text)
	}
	s.SetFieldDiameters(4)
	if text := infoText(s); !strings.Contains(text, "Longest side 3.17°: fits within a 4° field") {
		t.Errorf("card:\n%s", text)
	}
	// M57 is a smoke ring of 1′; M40 has no size at all.
	revealMessier(t, s, "M40")
	if strings.Contains(infoText(s), "Longest side") || len(s.fieldCircles()) != 1 {
		t.Errorf("M40 has no size to compare:\n%s", infoText(s))
	}
}

func TestParseFieldDiameters(t *testing.T) {
	for in, want := range map[string][]float64{
		"1": {1}, " 0.5 ": {0.5}, "1°": {1}, "2 deg": {2}, "0.25 degrees": {0.25}, "30": {30}, "0.05": {0.05},
		"5, 1": {5, 1}, "1 5": {5, 1}, "5°, 1°": {5, 1}, "5 deg 1 deg": {5, 1}, "1;5": {5, 1},
		"1, 5, 1": {5, 1}, "5,, ": {5}, "0.5, 8, 2, 1": {8, 2, 1, 0.5},
	} {
		got, err := ParseFieldDiameters(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "  ", "abc", "0", "-1", "31", "0.01", "NaN", "Inf", "5, x", "1 2 3 4 5", "5, 31"} {
		if got, err := ParseFieldDiameters(in); err == nil {
			t.Errorf("%q parsed as %v", in, got)
		}
	}
}

func TestFieldDiametersAreHeldInRangeWidestFirst(t *testing.T) {
	s := andromedaNight(t)
	s.SetFieldDiameters(1000, 0, 1, 1)
	if got := s.FieldDiameters(); !slices.Equal(got, []float64{MaxFieldDiameter, 1, MinFieldDiameter}) {
		t.Errorf("got %v", got)
	}
	s.SetFieldDiameters(1, 2, 3, 4, 5, 6)
	if got := s.FieldDiameters(); !slices.Equal(got, []float64{6, 5, 4, 3}) {
		t.Errorf("got %v", got)
	}
	s.SetFieldDiameters()
	if got := s.FieldDiameters(); !slices.Equal(got, []float64{DefaultFieldDiameter}) {
		t.Errorf("got %v", got)
	}
	// The caller's list is not shared.
	s.FieldDiameters()[0] = 99
	if s.FieldDiameters()[0] == 99 {
		t.Error("FieldDiameters hands out its own slice")
	}
}

func TestFinderAndEyepieceCirclesShareACentreAndScale(t *testing.T) {
	s := andromedaNight(t)
	s.Reveal(messierIndex(s).Search("Mizar")[0])
	s.SetField(true)
	s.SetFieldDiameters(1, 5)
	s.FrameField()
	circles := s.fieldCircles()
	if len(circles) != 2 || circles[0].text != "5° field" || circles[1].text != "1° field" {
		t.Fatalf("circles: %+v", circles)
	}
	if circles[0].colour == circles[1].colour {
		t.Error("the circles share a colour")
	}
	// The same centre: Mizar's direction is at the middle of both.
	c := s.fieldCentre()
	for _, ci := range circles {
		var sum [3]float64
		for _, d := range ci.line[:len(ci.line)-1] {
			for i := range sum {
				sum[i] += d[i]
			}
		}
		n := math.Sqrt(dot3(sum, sum))
		near(t, ci.text+" centre", dot3(scale3(sum, 1/n), c), 1, 1e-9)
	}
	// 5° across the window is five times a degree.
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	width := func(line [][3]float64) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, d := range line {
			x, _, _ := p.project(d)
			lo, hi = math.Min(lo, x), math.Max(hi, x)
		}
		return hi - lo
	}
	near(t, "5° over 1°", width(circles[0].line)/width(circles[1].line), 5, 0.1)
	// Framing holds the wider one.
	if w := width(circles[0].line); w > float64(testSize.Height) || w < 300 {
		t.Errorf("the 5° circle is %.0f px across", w)
	}
	objs := textObjects(s)
	if objs["5° field"] == nil || objs["1° field"] == nil {
		t.Errorf("labels missing: 5° %v, 1° %v", objs["5° field"] != nil, objs["1° field"] != nil)
	}
	// Both are drawn, in their own colours.
	img := renderSky(s)
	for _, ci := range circles {
		col := ci.colour
		lit := func(img image.Image, x, y int) bool {
			r, g, b, _ := img.At(x, y).RGBA()
			return math.Abs(float64(r>>8)-col[0]*fieldAlpha) < 40+0.1*col[0] && math.Abs(float64(g>>8)-col[1]*fieldAlpha) < 40+0.1*col[1] && math.Abs(float64(b>>8)-col[2]*fieldAlpha) < 40+0.1*col[2]
		}
		hit, total := onCircle(t, img, s, ci.line, lit)
		if total < 60 || hit < total*8/10 {
			t.Errorf("%s drawn at %d of %d points", ci.text, hit, total)
		}
	}
}

func TestEveryFieldCircleGetsALineOnTheCard(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	s.SetField(true)
	s.SetFieldDiameters(5, 1)
	if text := infoText(s); !strings.Contains(text, "Longest side 3.17°: fits within a 5° field, a 1° field spans 32% of it") {
		t.Errorf("card:\n%s", text)
	}
	// Three circles for M31: two fields and the galaxy's length.
	if n := len(s.fieldCircles()); n != 3 {
		t.Errorf("%d circles", n)
	}
}
