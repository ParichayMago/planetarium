package skyview

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestParseLimitingMagnitude(t *testing.T) {
	for in, want := range map[string]float64{"4.5": 4.5, " 4 ": 4, "4.5 mag": 4.5, "mag 5": 5, "Magnitude 3": 3, "6.5 magnitudes": 6.5, "-1": -1, "15": 15} {
		if got, err := ParseLimitingMagnitude(in); err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "x", "16", "-3", "NaN", "Inf", "4,5", "mag"} {
		if got, err := ParseLimitingMagnitude(in); err == nil {
			t.Errorf("%q parsed as %v", in, got)
		}
	}
}

func TestCatalogueFaintestStar(t *testing.T) {
	s := newTestSky(t)
	near(t, "faintest", s.FaintestStar(), 7.96, 1e-9)
}

func TestLimitHidesFainterStarsOnlyWhileOn(t *testing.T) {
	s := andromedaNight(t)
	sunLimit := frame(s.sunAlt).starLimit
	var faint, bright *visibleStar
	for i := range s.visible {
		v := &s.visible[i]
		if faint == nil && v.mag > 5 && v.mag < 6 {
			faint = v
		}
		if bright == nil && v.mag > 1.5 && v.mag < 2.5 {
			bright = v
		}
	}
	if faint == nil || bright == nil {
		t.Fatal("no test stars")
	}
	vis := func(v *visibleStar) float64 { return s.starVisibility(v.mag, v.dir, sunLimit, nil) }
	if vis(faint) <= 0 || vis(bright) <= 0 {
		t.Fatalf("stars hidden with no limit: %v, %v", vis(faint), vis(bright))
	}
	s.SetLimitingMagnitude(3)
	if vis(faint) <= 0 {
		t.Error("the limit works while off")
	}
	s.SetMagnitudeLimit(true)
	if vis(faint) != 0 {
		t.Errorf("a magnitude %.2f star shows with the limit at 3", faint.mag)
	}
	if vis(bright) <= 0 {
		t.Errorf("a magnitude %.2f star is hidden with the limit at 3", bright.mag)
	}
	// A star exactly at the limit stays.
	s.SetLimitingMagnitude(bright.mag)
	if vis(bright) <= 0 {
		t.Error("a star at the limit is hidden")
	}
	s.SetMagnitudeLimit(false)
	if vis(faint) <= 0 {
		t.Error("star still hidden after the limit is turned off")
	}
}

// litPixels counts the pixels of the rendered sky brighter than the sky, the
// stars and little else with the lines and names off.
func litPixels(s *Sky) int {
	img := renderSky(s)
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 > 150 && g>>8 > 150 && bl>>8 > 150 {
				n++
			}
		}
	}
	return n
}

func TestLimitRemovesFaintStarsFromTheDrawing(t *testing.T) {
	s := newTestSky(t)
	s.SetGrid(false)
	s.SetFigures(false)
	s.SetEcliptic(false)
	s.SetStarNames(false)
	s.SetView(View{Az: 180, Alt: 40, FOV: 100})
	all := litPixels(s)
	s.SetLimitingMagnitude(3)
	s.SetMagnitudeLimit(true)
	some := litPixels(s)
	s.SetLimitingMagnitude(1)
	few := litPixels(s)
	if !(all > some && some > few && few > 0) {
		t.Errorf("bright pixels with no limit %d, limit 3: %d, limit 1: %d", all, some, few)
	}
	// Stars to the catalogue's own limit are all of them.
	s.SetLimitingMagnitude(MaxLimitingMagnitude)
	if got := litPixels(s); got != all {
		t.Errorf("limit 15 draws %d bright pixels, want %d as with no limit", got, all)
	}
}

func TestLimitHidesNamesAndPicks(t *testing.T) {
	s := orionNight(t, View{Az: 150, Alt: 50, FOV: 120})
	if textObjects(s)["Betelgeuse"] == nil || textObjects(s)["Rigel"] == nil {
		t.Skip("names not in view")
	}
	s.SetLimitingMagnitude(0.3) // Rigel is 0.13, Betelgeuse about 0.5
	s.SetMagnitudeLimit(true)
	objs := textObjects(s)
	if objs["Rigel"] == nil {
		t.Error("Rigel (0.13) lost its name with the limit at 0.3")
	}
	if objs["Betelgeuse"] != nil {
		t.Error("Betelgeuse (about 0.5) is named with the limit at 0.3")
	}
	x, y := pixelOf(t, s, 2061) // Betelgeuse, HR 2061
	s.selectAt(x, y, testSize)
	if s.Selected() == "Betelgeuse" {
		t.Error("clicked a star hidden by the limit")
	}
	s.SetMagnitudeLimit(false)
	s.selectAt(x, y, testSize)
	if s.Selected() != "Betelgeuse" {
		t.Errorf("without the limit the click selected %q", s.Selected())
	}
}

func TestLimitCaptionAndNoteSayWhenTheCatalogueLimitIsReached(t *testing.T) {
	s := andromedaNight(t)
	if _, _, ok := s.limitCaption(); ok || s.MagnitudeLimitNote() != "" {
		t.Error("caption or note with the limit off")
	}
	s.SetMagnitudeLimit(true)
	for _, c := range []struct {
		mag            float64
		level          limitLevel
		caption, note  string
		hasCount       bool
		notContainNote string
	}{
		{4.5, limitInside, "Stars to magnitude 4.5 (", "Showing stars to magnitude 4.5.", true, "catalogue"},
		{6.4, limitInside, "Stars to magnitude 6.4 (", "Showing stars to magnitude 6.4.", true, "catalogue"},
		{6.5, limitComplete, "catalogue complete only to 6.5", "at or past where the catalogue is complete (6.5)", true, ""},
		{7, limitComplete, "catalogue complete only to 6.5, fainter ones are partial", "only some of the stars between 6.5 and 7.96", true, ""},
		{7.95, limitComplete, "partial", "thinner than the real one", true, ""},
		{7.96, limitAll, "CATALOGUE LIMIT, it has nothing fainter than 7.96", "at the catalogue's own limit: its faintest star is 7.96", true, ""},
		{12, limitAll, "CATALOGUE LIMIT", "raising the limit shows nothing more", true, ""},
	} {
		s.SetLimitingMagnitude(c.mag)
		if got := s.limitLevel(); got != c.level {
			t.Errorf("limit %v: level %v, want %v", c.mag, got, c.level)
		}
		text, col, ok := s.limitCaption()
		if !ok || !strings.Contains(text, c.caption) {
			t.Errorf("limit %v: caption %q, want it to contain %q", c.mag, text, c.caption)
		}
		if (c.level == limitInside) != (col == textCol) {
			t.Errorf("limit %v: caption colour %v marks the catalogue limit wrongly", c.mag, col)
		}
		note := s.MagnitudeLimitNote()
		if !strings.Contains(note, c.note) || !strings.Contains(note, "stars above the horizon.") {
			t.Errorf("limit %v: note %q, want it to contain %q and a count", c.mag, note, c.note)
		}
		if c.notContainNote != "" && strings.Contains(note, c.notContainNote) {
			t.Errorf("limit %v: note %q mentions the catalogue", c.mag, note)
		}
	}
	// The caption is written on the sky, and the warning colour differs between the two kinds.
	s.SetLimitingMagnitude(7)
	_, c1, _ := s.limitCaption()
	s.SetLimitingMagnitude(9)
	_, c2, _ := s.limitCaption()
	if c1 == c2 {
		t.Error("past the complete limit and past the faintest star look the same")
	}
	text, _, _ := s.limitCaption()
	if textObjects(s)[text] == nil {
		t.Errorf("caption %q is not on the sky", text)
	}
	s.SetMagnitudeLimit(false)
	if textObjects(s)[text] != nil {
		t.Error("caption stays with the limit off")
	}
}

func TestLimitCountFollowsTheLimit(t *testing.T) {
	s := andromedaNight(t)
	s.SetMagnitudeLimit(true)
	last := math.MaxInt
	for _, m := range []float64{8, 6.5, 5, 4, 3, 2, 1} {
		s.SetLimitingMagnitude(m)
		n := s.starsWithin()
		if n > last {
			t.Errorf("%d stars at %v, more than %d at a fainter limit", n, m, last)
		}
		last = n
	}
	s.SetLimitingMagnitude(MaxLimitingMagnitude)
	if s.starsWithin() != len(s.visible) {
		t.Errorf("%d of %d stars within the top limit", s.starsWithin(), len(s.visible))
	}
	if !strings.Contains(s.MagnitudeLimitNote(), "stars above the horizon.") {
		t.Errorf("note %q", s.MagnitudeLimitNote())
	}
}

func TestRevealSaysWhenTheStarIsFainterThanTheLimit(t *testing.T) {
	s := orionNight(t, View{Az: 20, Alt: 10, FOV: 70})
	s.SetLimitingMagnitude(3)
	s.SetMagnitudeLimit(true)
	r := reveal(t, s, "Alcor") // 80 Ursae Majoris, magnitude 4
	if r.Vis != Above || !r.BelowLimit || r.Mag < 3.9 || r.Limit != 3 {
		t.Fatalf("Alcor: %+v", r)
	}
	if got := r.Describe("23:00"); !strings.Contains(got, "fainter than your limit of 3.0, so it isn't drawn") {
		t.Errorf("describe: %s", got)
	}
	// Mizar is brighter than the limit and says nothing of it.
	r = reveal(t, s, "Mizar")
	if r.BelowLimit || strings.Contains(r.Describe("23:00"), "limit") {
		t.Errorf("Mizar: %+v %s", r, r.Describe("23:00"))
	}
	// The card and ring still work for what the limit hides.
	reveal(t, s, "Alcor")
	if !strings.Contains(infoText(s), "80 Ursae Majoris") {
		t.Errorf("card:\n%s", infoText(s))
	}
}

func TestLimitLeavesMessierMarkersAndPlanetsAlone(t *testing.T) {
	s := andromedaNight(t)
	sunLimit := frame(s.sunAlt).starLimit
	i := messierNumber(t, s, 31)
	before := s.messierVisibility(i, sunLimit, nil)
	s.SetLimitingMagnitude(-1)
	s.SetMagnitudeLimit(true)
	if before <= 0 || s.messierVisibility(i, sunLimit, nil) != before {
		t.Errorf("M31's marker changed with the star limit: %v then %v", before, s.messierVisibility(i, sunLimit, nil))
	}
}

func TestMessierCardNamesOnlyNearStarsWithinTheLimit(t *testing.T) {
	s := andromedaNight(t)
	revealMessier(t, s, "M31")
	if !strings.Contains(infoText(s), "Guide star ν Andromedae (magnitude 4.5)") {
		t.Fatalf("card:\n%s", infoText(s))
	}
	s.SetLimitingMagnitude(4)
	s.SetMagnitudeLimit(true)
	text := infoText(s)
	if strings.Contains(text, "ν Andromedae") {
		t.Errorf("the card names a star fainter than the limit:\n%s", text)
	}
	for _, line := range s.Info() {
		if m := nearLine.FindStringSubmatch(line); m != nil {
			if mag, _ := strconv.ParseFloat(m[1], 64); mag > 4 {
				t.Errorf("%q names a star of magnitude %v", line, mag)
			}
		}
	}
}

var nearLine = regexp.MustCompile(`^Guide star .* \(magnitude (-?[0-9.]+)\)`)
