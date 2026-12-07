package catalog

import (
	"os"
	"strings"
	"testing"
)

func realMessier(t *testing.T) []Messier {
	t.Helper()
	f, err := os.Open("../../data/messier.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	objs, err := ParseMessier(f)
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

func TestParseRealMessier(t *testing.T) {
	objs := realMessier(t)
	if len(objs) != 110 {
		t.Fatalf("got %d objects, want 110", len(objs))
	}
	byNumber := map[int]Messier{}
	for _, m := range objs {
		byNumber[m.Number] = m
	}
	for n := 1; n <= 110; n++ {
		if _, ok := byNumber[n]; !ok {
			t.Errorf("M%d is missing", n)
		}
	}
	m31 := byNumber[31]
	if m31.Desig != "NGC 224" || m31.Type != "s" || m31.Mag != 3.4 || m31.Dim != "190x60" {
		t.Errorf("M31 = %+v", m31)
	}
	// 00h 42m 44s, +41° 16′ in J2000.
	if d := m31.Pos.RA - 10.6751; d < -1e-9 || d > 1e-9 || m31.Pos.Dec != 41.2667 {
		t.Errorf("M31 at %+v", m31.Pos)
	}
	// M3 is at 13h 42m, whose longitude in the file is negative.
	if ra := byNumber[3].Pos.RA; ra < 205 || ra > 206 {
		t.Errorf("M3 RA = %v, want about 205.5", ra)
	}
	for _, m := range objs {
		if strings.Contains(m.Alt, "´") {
			t.Errorf("%s keeps the acute accent: %q", m.ID(), m.Alt)
		}
	}
	if got := byNumber[81].Alt; got != "Bode’s Galaxy" {
		t.Errorf("M81 = %q", got)
	}
}

func TestMessierNamesAndLabels(t *testing.T) {
	byNumber := map[int]Messier{}
	for _, m := range realMessier(t) {
		byNumber[m.Number] = m
	}
	for n, want := range map[int][2]string{
		31: {"Andromeda Galaxy", "Andromeda Galaxy (M31)"},
		42: {"Orion Nebula", "Orion Nebula (M42)"},
		81: {"Bode’s Galaxy", "Bode’s Galaxy (M81)"},
		82: {"Cigar Galaxy", "Cigar Galaxy (M82)"},
		45: {"Pleiades", "Pleiades (M45)"},
		2:  {"", "M2"},
	} {
		if m := byNumber[n]; m.Name() != want[0] || m.Label() != want[1] {
			t.Errorf("M%d: name %q, label %q, want %q, %q", n, m.Name(), m.Label(), want[0], want[1])
		}
	}
	m31 := byNumber[31]
	if m31.ID() != "M31" || m31.TypeName() != "Spiral galaxy" || m31.Size() != "190′ × 60′" {
		t.Errorf("M31: %q, %q, %q", m31.ID(), m31.TypeName(), m31.Size())
	}
	if got := byNumber[13].Size(); got != "17′" {
		t.Errorf("M13 size = %q", got)
	}
	if got := byNumber[40].Size(); got != "" {
		t.Errorf("M40 size = %q, want none", got)
	}
}

func TestParseMessierRejectsWhatIsNotMessier(t *testing.T) {
	for _, in := range []string{
		`{`,
		`{"features":[{"id":"X1","geometry":{"type":"Point","coordinates":[1,2]}}]}`,
		`{"features":[{"id":"M1","geometry":{"type":"Polygon","coordinates":[1,2]}}]}`,
		`{"features":[{"id":"M1","geometry":{"type":"Point","coordinates":[1]}}]}`,
	} {
		if _, err := ParseMessier(strings.NewReader(in)); err == nil {
			t.Errorf("%s parsed", in)
		}
	}
}

func TestMessierExtent(t *testing.T) {
	for dim, want := range map[string][3]float64{"190x60": {190, 60, 1}, "15": {15, 15, 1}, "6x9": {9, 6, 1}, "": {0, 0, 0}, "x": {0, 0, 0}} {
		major, minor, ok := Messier{Dim: dim}.Extent()
		if ok != (want[2] == 1) || (ok && (major != want[0] || minor != want[1])) {
			t.Errorf("%q = %v, %v, %v", dim, major, minor, ok)
		}
	}
}
