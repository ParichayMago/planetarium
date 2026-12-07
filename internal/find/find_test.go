package find

import (
	"os"
	"testing"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

func realIndex(t *testing.T) (*Index, []catalog.Star, []catalog.ConstellationName) {
	t.Helper()
	open := func(name string) *os.File {
		f, err := os.Open("../../data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	stars, err := catalog.Parse(open("bsc5.dat"))
	if err != nil {
		t.Fatal(err)
	}
	proper, err := catalog.ParseStarNames(open("starnames.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalog.AttachNames(stars, proper)
	cons, err := catalog.ParseConstellationNames(open("constellations.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewIndex(stars, cons), stars, cons
}

// best returns what a query finds first, as a star's HR number or a
// constellation's name.
func best(t *testing.T, ix *Index, stars []catalog.Star, cons []catalog.ConstellationName, q string) string {
	t.Helper()
	ms := ix.Search(q)
	if len(ms) == 0 {
		return ""
	}
	switch m := ms[0]; m.Kind {
	case Star:
		return "HR " + itoa(stars[m.Index].HR)
	case Constellation:
		return cons[m.Index].Name
	case Sun:
		return "Sun"
	default:
		return "Moon"
	}
}

func itoa(n int) string {
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestSearchFindsWhatPeopleType(t *testing.T) {
	ix, stars, cons := realIndex(t)
	for q, want := range map[string]string{
		"Mizar":             "HR 5054",
		"mizar":             "HR 5054",
		"  MIZAR ":          "HR 5054",
		"61 Cygni":          "HR 8085",
		"61 cyg":            "HR 8085",
		"Betelgeuse":        "HR 2061",
		"alpha orionis":     "HR 2061",
		"α Ori":             "HR 2061",
		"alp ori":           "HR 2061",
		"58 Orionis":        "HR 2061",
		"pi3 ori":           "HR 1543",
		"π³ Orionis":        "HR 1543",
		"pi 3 orionis":      "HR 1543",
		"Tabit":             "HR 1543",
		"Vega":              "HR 7001",
		"alpha lyrae":       "HR 7001",
		"HR 7001":           "HR 7001",
		"hr7001":            "HR 7001",
		"HD 172167":         "HR 7001",
		"Alcor":             "HR 5062",
		"80 Ursae Majoris":  "HR 5062",
		"Rigil Kentaurus":   "HR 5459",
		"kentaurus":         "HR 5459",
		"alpha centauri":    "HR 5459", // α¹ and α²: the brighter first
		"Lyra":              "Lyra",
		"lyr":               "Lyra",
		"Ursa Major":        "Ursa Major",
		"big dipper":        "Ursa Major",
		"Bootes":            "Boötes",
		"Boötes":            "Boötes",
		"canis major":       "Canis Major",
		"CMa":               "Canis Major",
		"Sun":               "Sun",
		"moon":              "Moon",
		"Kapteyns star":     "",
		"xyzzy":             "",
		"":                  "",
		"61":                "",
		"alpha":             "HR 3748", // Alphard, the brightest of the names that start so
		"alpha nonexistent": "",
	} {
		if got := best(t, ix, stars, cons, q); got != want {
			t.Errorf("%q finds %q, want %q", q, got, want)
		}
	}
}

func TestSearchOrdersExactBeforePrefixAndBrightFirst(t *testing.T) {
	ix, stars, _ := realIndex(t)
	// "alk" starts several names; the brightest comes first.
	ms := ix.Search("alk")
	if len(ms) < 2 {
		t.Fatalf("alk finds %d", len(ms))
	}
	for i := 1; i < len(ms); i++ {
		if ms[i].Kind == Star && ms[i-1].Kind == Star && stars[ms[i].Index].Mag < stars[ms[i-1].Index].Mag {
			t.Errorf("%s (%.2f) after %s (%.2f)", ms[i].Label, stars[ms[i].Index].Mag, ms[i-1].Label, stars[ms[i-1].Index].Mag)
		}
	}
	if ms[0].Label != "Alkaid" {
		t.Errorf("alk finds %s first", ms[0].Label)
	}
	// Two stars share α Centauri's letter and both are found.
	if got := ix.Search("alpha centauri"); len(got) != 2 {
		t.Errorf("alpha centauri finds %d, want 2", len(got))
	}
	// A component number picks one.
	if got := ix.Search("alpha2 cen"); len(got) != 1 || got[0].Label != "Toliman" {
		t.Errorf("alpha2 cen finds %+v", got)
	}
	// Ursa matches both bears, the bigger first.
	if got := ix.Search("ursa"); len(got) != 2 || got[0].Label != "Ursa Major" {
		t.Errorf("ursa finds %+v", got)
	}
}

func TestSearchLabels(t *testing.T) {
	ix, _, _ := realIndex(t)
	for q, want := range map[string]string{"HR 1552": "π⁴ Orionis", "HR 7001": "Vega", "61 cygni": "61 Cygni", "80 uma": "Alcor"} {
		ms := ix.Search(q)
		if len(ms) == 0 || ms[0].Label != want {
			t.Errorf("%q labelled %+v, want %q", q, ms, want)
		}
	}
}

func TestSearchFindsEveryNamedStarAndConstellation(t *testing.T) {
	ix, stars, cons := realIndex(t)
	for _, s := range stars {
		if s.Proper == "" {
			continue
		}
		found := false
		for _, m := range ix.Search(s.Proper) {
			if m.Kind == Star && stars[m.Index].HR == s.HR {
				found = true
			}
		}
		if !found {
			t.Errorf("%s (HR %d) not found by its own name", s.Proper, s.HR)
		}
	}
	for i, c := range cons {
		found := false
		for _, m := range ix.Search(c.Name) {
			if m.Kind == Constellation && m.Index == i {
				found = true
			}
		}
		if !found {
			t.Errorf("%s not found by its own name", c.Name)
		}
	}
}

func TestSearchFindsPlanets(t *testing.T) {
	ix, _, _ := realIndex(t)
	for q, want := range map[string]astro.Planet{
		"Saturn": astro.Saturn, " saturn ": astro.Saturn, "mercury": astro.Mercury,
		"Neptune": astro.Neptune, "mars": astro.Mars, "jup": astro.Jupiter, "ven": astro.Venus,
	} {
		ms := ix.Search(q)
		if len(ms) == 0 || ms[0].Kind != Planet || astro.Planet(ms[0].Index) != want || ms[0].Label != want.String() {
			t.Errorf("Search(%q) = %+v, want %v first", q, ms, want)
		}
	}
}

func messierIndex(t *testing.T) (*Index, []catalog.Messier) {
	t.Helper()
	ix, _, _ := realIndex(t)
	f, err := os.Open("../../data/messier.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	objs, err := catalog.ParseMessier(f)
	if err != nil {
		t.Fatal(err)
	}
	ix.SetMessier(objs)
	return ix, objs
}

func TestSearchFindsMessierObjects(t *testing.T) {
	ix, objs := messierIndex(t)
	for q, want := range map[string]int{
		"M31": 31, "m31": 31, "M 31": 31, "Messier 31": 31, "messier31": 31, "M.31": 31,
		"NGC 224": 31, "ngc224": 31,
		"Andromeda Galaxy": 31, "andromeda galaxy": 31,
		"M1": 1, "Crab Nebula": 1, "crab neb": 1,
		"M45": 45, "pleiades": 45, "praesepe": 44,
		"NGC 5194": 51, "NGC 5195": 51, // M51 is catalogued as NGC 5194/5
		"IC 4725":       25,
		"Bode's Galaxy": 81, "bodes galaxy": 81,
		"sombrero": 104, "M110": 110,
	} {
		ms := ix.Search(q)
		if len(ms) == 0 || ms[0].Kind != Messier || objs[ms[0].Index].Number != want {
			t.Errorf("%q finds %+v, want M%d first", q, ms, want)
		}
	}
	for _, q := range []string{"M111", "M0", "NGC 99999", "WN 4"} {
		for _, m := range ix.Search(q) {
			if m.Kind == Messier {
				t.Errorf("%q finds %s", q, m.Label)
			}
		}
	}
}

func TestSearchAndromedaIsTheConstellationAndTheGalaxy(t *testing.T) {
	ix, objs := messierIndex(t)
	ms := ix.Search("Andromeda")
	if len(ms) < 2 || ms[0].Kind != Constellation || ms[0].Label != "Andromeda" {
		t.Fatalf("andromeda finds %+v", ms)
	}
	found := false
	for _, m := range ms[1:] {
		if m.Kind == Messier && objs[m.Index].Number == 31 {
			found = true
		}
	}
	if !found {
		t.Errorf("andromeda doesn't also find M31: %+v", ms)
	}
	if ms[1].Label != "Andromeda Galaxy (M31)" {
		t.Errorf("second match is %q", ms[1].Label)
	}
}

func TestMessierDoesNotDisturbOtherSearches(t *testing.T) {
	plain, _, _ := realIndex(t)
	withM, _ := messierIndex(t)
	for _, q := range []string{"Orion", "Lyra", "Mizar", "alk", "alpha centauri", "61 cygni", "Saturn", "moon", "ursa", "HR 5054"} {
		a, b := plain.Search(q), withM.Search(q)
		if len(a) != len(b) {
			t.Errorf("%q finds %d, and %d once Messier objects are known: %+v", q, len(a), len(b), b)
			continue
		}
		for i := range a {
			if a[i].Kind != b[i].Kind || a[i].Index != b[i].Index {
				t.Errorf("%q: match %d differs: %+v and %+v", q, i, a[i], b[i])
			}
		}
	}
}

func TestSearchBrightMessierFirstAmongPrefixes(t *testing.T) {
	ix, objs := messierIndex(t)
	ms := ix.Search("galaxy")
	if len(ms) < 5 || objs[ms[0].Index].Number != 31 {
		t.Fatalf("galaxy finds %d, first %+v", len(ms), ms[0])
	}
	for i := 1; i < len(ms); i++ {
		if objs[ms[i].Index].Mag < objs[ms[i-1].Index].Mag {
			t.Errorf("%s after %s", ms[i].Label, ms[i-1].Label)
		}
	}
}
