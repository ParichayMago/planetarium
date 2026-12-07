package skyview

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"planetarium/internal/settings"
)

// hopCard is the lines of M31's card that say how to hop to it.
func hopCard(s *Sky) []string {
	var out []string
	for _, l := range s.Info() {
		if strings.HasPrefix(l, "Guide star") || strings.HasPrefix(l, "Hop ") || strings.HasPrefix(l, "As the view is drawn") || strings.Contains(l, "No guide star") {
			out = append(out, l)
		}
	}
	return out
}

func TestFinderSettingsComeBackAfterReopeningAndTheHopStillReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "planetarium", "settings.json")

	// The first run: the finder is set up, M31 is chosen and the settings kept.
	first := andromedaNight(t)
	first.SetInverted(true)
	first.SetFieldDiameters(5, 1)
	first.SetField(true)
	first.SetLimitingMagnitude(4.5)
	first.SetMagnitudeLimit(true)
	revealMessier(t, first, "M31")
	first.FrameField()
	want := hopCard(first)
	if len(want) != 4 {
		t.Fatalf("the hop on the first run: %q", want)
	}
	if err := settings.Save(path, first.Settings()); err != nil {
		t.Fatal(err)
	}

	// The next run starts afresh and loads them.
	second := andromedaNight(t)
	saved, warning := settings.Load(path)
	if warning != "" {
		t.Fatal(warning)
	}
	view := second.View()
	second.ApplySettings(saved)
	if got := second.View(); got.Az != view.Az || got.Alt != view.Alt || got.FOV != view.FOV {
		t.Errorf("the settings moved the view: %+v became %+v", view, got)
	}
	if !second.Inverted() || !second.Field() || !second.MagnitudeLimitOn() ||
		!slices.Equal(second.FieldDiameters(), []float64{5, 1}) || second.LimitingMagnitude() != 4.5 {
		t.Fatalf("settings came back as %+v", second.Settings())
	}
	revealMessier(t, second, "M31")
	second.FrameField()
	got := hopCard(second)
	if !slices.Equal(got, want) {
		t.Errorf("the hop reads differently after reopening:\n%q\nwas\n%q", got, want)
	}
	text := strings.Join(got, "\n")
	for _, line := range []string{
		"Guide star μ Andromedae (magnitude 3.9), 3.9° away", // ν Andromedae (4.53) is past the limit of 4.5
		"Hop 3.9° north-west: position angle 317°, from north through east",
		"As the view is drawn, turned through 180°, that is down",
		"Guide star and M31 fit together in the 5° field, not in the 1° field",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("after reopening the card lacks %q:\n%s", line, text)
		}
	}
	// The hop is drawn the same way: labelled, with the guide in the picture.
	if textObjects(first)["3.9° north-west"] == nil || textObjects(second)["3.9° north-west"] == nil {
		t.Errorf("hop label missing: first run %v, after reopening %v", textObjects(first)["3.9° north-west"] != nil, textObjects(second)["3.9° north-west"] != nil)
	}
	if a, b := first.View(), second.View(); a != b {
		t.Errorf("framing differs: %+v and %+v", a, b)
	}
	if _, ok := second.selectedGuide(); !ok {
		t.Error("no guide after reopening")
	}
	// And the picture is the same one, turned.
	a, b := renderSky(first), renderSky(second)
	if a.Bounds() != b.Bounds() {
		t.Fatal("different sizes")
	}
	differ := 0
	for y := 0; y < 700; y += 7 {
		for x := 0; x < 1000; x += 7 {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				differ++
			}
		}
	}
	// Same view and same selection give the same picture; only the drawn selection ring and
	// framing, set separately, could differ.
	if differ > 20 {
		t.Errorf("the reopened picture differs from the first run's at %d sampled pixels", differ)
	}
}

func TestFirstRunHasTheOrdinaryFinder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := andromedaNight(t)
	saved, warning := settings.Load(path)
	s.ApplySettings(saved)
	if warning != "" || s.Inverted() || s.Field() || s.MagnitudeLimitOn() {
		t.Fatalf("a first run has %+v, %q", s.Settings(), warning)
	}
	revealMessier(t, s, "M31")
	text := strings.Join(hopCard(s), "\n")
	if !strings.Contains(text, "Guide star ν Andromedae (magnitude 4.5), 1.4° away") || !strings.Contains(text, "As the view is drawn, that is up and to the right") ||
		strings.Contains(text, "turned") || strings.Contains(text, "fit together") {
		t.Errorf("the ordinary hop:\n%s", text)
	}
}

func TestSettingsRoundTripThroughTheSky(t *testing.T) {
	s := andromedaNight(t)
	for _, in := range []settings.Settings{
		{Inverted: true, FieldOn: true, FieldWidths: []float64{8, 2, 0.5}, LimitOn: true, LimitMagnitude: 0},
		{FieldWidths: []float64{1}, LimitMagnitude: -1},
		{LimitOn: true, FieldWidths: []float64{30, 0.05}, LimitMagnitude: 15},
	} {
		s.ApplySettings(in)
		if out := s.Settings(); out.Inverted != in.Inverted || out.FieldOn != in.FieldOn || out.LimitOn != in.LimitOn ||
			out.LimitMagnitude != in.LimitMagnitude || !slices.Equal(out.FieldWidths, in.FieldWidths) {
			t.Errorf("%+v came back as %+v", in, out)
		}
	}
	// Out-of-range values from a hand-edited file are held in range, as typing them is.
	s.ApplySettings(settings.Settings{FieldWidths: []float64{500, 0}, LimitMagnitude: 99})
	if got := s.FieldDiameters(); !slices.Equal(got, []float64{MaxFieldDiameter, MinFieldDiameter}) || s.LimitingMagnitude() != MaxLimitingMagnitude {
		t.Errorf("out of range: %v, %v", got, s.LimitingMagnitude())
	}
	// A limiting magnitude of 0 is a limit of 0, not the default.
	s.SetLimitingMagnitude(0)
	if s.LimitingMagnitude() != 0 {
		t.Errorf("a limit of 0 reads as %v", s.LimitingMagnitude())
	}
}
