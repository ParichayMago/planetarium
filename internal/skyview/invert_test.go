package skyview

import (
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

func TestInvertedProjectionIsTheOrdinaryOneTurnedThroughHalfARevolution(t *testing.T) {
	v := View{Az: 200, Alt: 35, FOV: 70}
	vi := v
	vi.Inverted = true
	p, q := newProjection(v, 1000, 700), newProjection(vi, 1000, 700)
	for _, d := range [][3]float64{direction(35, 200), direction(50, 180), direction(10, 230), direction(60, 150), direction(0, 200)} {
		x, y, ok := p.project(d)
		xi, yi, oki := q.project(d)
		if ok != oki {
			t.Fatalf("visibility differs for %v", d)
		}
		near(t, "x", xi, 1000-x, 1e-9)
		near(t, "y", yi, 700-y, 1e-9)
		// And a pixel looks at the same sky the other way up.
		back := q.unproject(xi, yi)
		for i := range back {
			near(t, "round trip", back[i], d[i], 1e-9)
		}
	}
	// The horizon in the turned picture is the ordinary one's, turned.
	for _, c := range [][2]float64{{500, 650}, {500, 50}, {100, 600}, {900, 100}} {
		near(t, "horizon term", q.horizonTerm(1000-c[0], 700-c[1]), p.horizonTerm(c[0], c[1]), 1e-9)
	}
}

func TestInvertedPictureHasTheGroundAtTheTop(t *testing.T) {
	s := newTestSky(t)
	s.SetView(DefaultView())
	// Ground is nearly black, the sky bluish. Columns clear of the captions.
	isGround := func(x, y int) bool {
		_, _, b, _ := renderSky(s).At(x, y).RGBA()
		return b>>8 < 0x14
	}
	if isGround(900, 5) || !isGround(900, 640) {
		t.Fatal("the ordinary view should have sky at the top and ground at the bottom")
	}
	s.SetInverted(true)
	if !s.Inverted() || !s.View().Inverted {
		t.Fatal("not inverted")
	}
	if !isGround(900, 60) || isGround(900, 695) {
		t.Error("the inverted view should have ground at the top and sky at the bottom")
	}
	s.SetInverted(false)
	if isGround(900, 60) || !isGround(900, 640) {
		t.Error("view not restored")
	}
}

func TestInvertedViewKeepsWhereItLooksAndTheSkyPositions(t *testing.T) {
	s := andromedaNight(t)
	v := s.View()
	before := s.messierPos[messierNumber(t, s, 31)]
	s.SetInverted(true)
	if got := s.View(); got.Az != v.Az || got.Alt != v.Alt || got.FOV != v.FOV {
		t.Errorf("view %+v became %+v", v, got)
	}
	after := s.messierPos[messierNumber(t, s, 31)]
	if before != after {
		t.Errorf("M31 moved on the sky: %+v then %+v", before, after)
	}
	// What is in the middle of the window is still in the middle.
	revealMessier(t, s, "M31")
	x, y := messierPixel(t, s, 31)
	if math.Hypot(x-500, y-350) > 1 {
		t.Errorf("M31 at (%.1f, %.1f) after Find in an inverted view", x, y)
	}
	if !s.View().Inverted {
		t.Error("Find turned the picture back")
	}
	// So do the other things that turn the view.
	s.FrameField()
	if !s.View().Inverted {
		t.Error("FrameField turned the picture back")
	}
	s.faceHorizonAt(s.Time())
	if !s.View().Inverted {
		t.Error("facing a rising turned the picture back")
	}
	s.SetView(View{Az: 10, Alt: 20, FOV: 50})
	s.SetInverted(true)
	if !s.View().Inverted {
		t.Error("SetInverted lost")
	}
}

func TestDraggingAnInvertedViewMovesTheSkyWithThePointer(t *testing.T) {
	drag := func(inverted bool, d fyne.Delta) View {
		s := newTestSky(t)
		s.Resize(testSize)
		s.SetView(View{Az: 150, Alt: 40, FOV: 60, Inverted: inverted})
		s.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(500, 350)}, Dragged: d})
		return s.View()
	}
	for _, d := range []fyne.Delta{{DX: 40, DY: 0}, {DX: 0, DY: -25}, {DX: -30, DY: 20}} {
		// The picture is turned, so the sky follows the pointer when the view moves the other way.
		ordinary, inverted := drag(false, fyne.Delta{DX: -d.DX, DY: -d.DY}), drag(true, d)
		near(t, "az", inverted.Az, ordinary.Az, 1e-9)
		near(t, "alt", inverted.Alt, ordinary.Alt, 1e-9)
		if !inverted.Inverted {
			t.Error("dragging turned the picture back")
		}
		if ordinary.Az == 150 && ordinary.Alt == 40 {
			t.Errorf("drag %v moved nothing", d)
		}
	}
	// What was under the pointer stays under it.
	s := newTestSky(t)
	s.Resize(testSize)
	s.SetView(View{Az: 150, Alt: 40, FOV: 20, Inverted: true})
	pointer := fyne.NewPos(500, 350)
	before := newProjection(s.View(), 1000, 700)
	under := before.unproject(500, 350)
	s.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: pointer}, Dragged: fyne.Delta{DX: 30, DY: 10}})
	after := newProjection(s.View(), 1000, 700)
	x, y, _ := after.project(under)
	// A drag turns the view by a fixed angle per pixel, which only approximates keeping
	// the sky under the pointer; the other way round it would end 60 px off.
	if math.Hypot(x-530, y-360) > 12 {
		t.Errorf("sky under the pointer ends at (%.1f, %.1f), want about (530, 360)", x, y)
	}
}

func TestZoomAboutKeepsThePointerDirectionWhenInverted(t *testing.T) {
	v := View{Az: 160, Alt: 35, FOV: 90, Inverted: true}
	for _, c := range [][2]float64{{500, 350}, {200, 200}, {800, 500}, {300, 600}} {
		before := newProjection(v, 1000, 700)
		anchor := before.unproject(c[0], c[1])
		z := ZoomAbout(v, 40, c[0], c[1], 1000, 700)
		if !z.Inverted {
			t.Fatal("zoom turned the picture back")
		}
		after := newProjection(z, 1000, 700)
		x, y, _ := after.project(anchor)
		if math.Hypot(x-c[0], y-c[1]) > 1 {
			t.Errorf("pointer at %v: sky at (%.1f, %.1f) after zoom", c, x, y)
		}
	}
}

func TestInvertedHopAgreesWithTheScreen(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	g0, _ := s.selectedGuide()
	text0 := infoText(s)
	s.SetInverted(true)
	g1, ok := s.selectedGuide()
	if !ok || g1.star != g0.star {
		t.Fatalf("guide %+v then %+v", g0, g1)
	}
	// The position angle on the sky is what it was; the direction on the screen is turned half a revolution.
	near(t, "position angle", g1.pa, g0.pa, 0)
	near(t, "sep", g1.sep, g0.sep, 0)
	d := math.Mod(g1.angle-g0.angle+360, 360)
	near(t, "screen angle turned by", d, 180, 1e-9)
	// And it is what the pixels of the inverted picture show.
	p := newProjection(s.View(), float64(testSize.Width), float64(testSize.Height))
	sx, sy, _ := p.project(g1.dir)
	mx, my := messierPixel(t, s, 31)
	px := math.Mod(math.Atan2(mx-sx, sy-my)*180/math.Pi+360, 360)
	diff := math.Abs(px - g1.angle)
	if math.Min(diff, 360-diff) > 5 {
		t.Errorf("hop looks %.1f° clockwise from up on the inverted screen, the card works out %.1f°", px, g1.angle)
	}
	text1 := infoText(s)
	if !strings.Contains(text1, "Hop 1.4° west: position angle 279°") {
		t.Errorf("position angle line changed:\n%s", text1)
	}
	if !strings.Contains(text0, "that is up and to the right") || !strings.Contains(text1, "turned through 180°, that is down and to the left") {
		t.Errorf("on-screen direction:\n%s\n---\n%s", text0, text1)
	}
	// The label on the line gives the sky direction, which is the same.
	if textObjects(s)["1.4° west"] == nil {
		t.Error("hop label missing in the inverted view")
	}
}

func TestInvertedClicksPickWhatIsDrawnThere(t *testing.T) {
	s := andromedaNight(t)
	s.SetInverted(true)
	x, y := messierPixel(t, s, 31)
	s.selectAt(x+1, y+1, testSize)
	if s.Selected() != "Andromeda Galaxy (M31)" {
		t.Errorf("click on M31 in the inverted view selected %q", s.Selected())
	}
}

func TestInvertedGridLabelsStayInTheWindowAndOffTheDrawingOfOthers(t *testing.T) {
	s := orionNight(t, View{Az: 180, Alt: 22, FOV: 100, Inverted: true})
	r := s.CreateRenderer()
	r.Layout(testSize)
	n := 0
	for _, o := range r.Objects() {
		if txt, ok := asText(o); ok && strings.HasSuffix(txt.Text, "°") {
			n++
			pos, size := txt.Position(), txt.MinSize()
			if pos.X < -2 || pos.Y < -2 || pos.X+size.Width > testSize.Width+2 || pos.Y+size.Height > testSize.Height+2 {
				t.Errorf("grid label %q at %v is outside the window", txt.Text, pos)
			}
		}
	}
	if n < 5 {
		t.Errorf("only %d degree labels in the inverted view", n)
	}
}

func asText(o fyne.CanvasObject) (*canvas.Text, bool) {
	t, ok := o.(*canvas.Text)
	return t, ok
}
