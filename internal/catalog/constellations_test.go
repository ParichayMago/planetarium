package catalog

import (
	"os"
	"strings"
	"testing"
)

func TestParseRealConstellations(t *testing.T) {
	open := func(name string) *os.File {
		f, err := os.Open("../../data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	figs, err := ParseFigures(open("constellations.lines.json"))
	if err != nil {
		t.Fatal(err)
	}
	names, err := ParseConstellationNames(open("constellations.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(figs) != 89 || len(names) != 89 {
		t.Errorf("got %d figures and %d names, want 89 of each", len(figs), len(names))
	}
	for _, f := range figs {
		if len(f.Lines) == 0 {
			t.Errorf("%s has no lines", f.ID)
		}
		for _, l := range f.Lines {
			for _, p := range l {
				if p.RA < 0 || p.RA >= 360 || p.Dec < -90 || p.Dec > 90 {
					t.Errorf("%s: position %+v out of range", f.ID, p)
				}
			}
		}
	}
	for _, n := range names {
		if n.Name == "" || n.Rank < 1 || n.Rank > 3 {
			t.Errorf("bad name entry %+v", n)
		}
	}
	for _, n := range names {
		if n.ID == "Ori" {
			// The name is written at (84°, +13°); the middle of the figure is (83°, +6°).
			if n.Name != "Orion" || n.Pos.RA != 84 || n.Pos.Dec != 13 || n.Centre.RA != 83 || n.Centre.Dec != 6 {
				t.Errorf("Orion = %+v", n)
			}
			return
		}
	}
	t.Error("no Orion")
}

func TestConstellationCentreFallsBackToTheNamePoint(t *testing.T) {
	names, err := ParseConstellationNames(strings.NewReader(`{"features":[
		{"id":"A","properties":{"name":"A","rank":"1","display":[-90,10,75]},"geometry":{"type":"Point","coordinates":[30,-5]}},
		{"id":"B","properties":{"name":"B","rank":"1"},"geometry":{"type":"Point","coordinates":[30,-5]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if names[0].Pos != (Position{30, -5}) || names[0].Centre != (Position{270, 10}) {
		t.Errorf("A = %+v", names[0])
	}
	if names[1].Centre != names[1].Pos {
		t.Errorf("B = %+v, want its centre where its name is", names[1])
	}
}

func TestParseConstellationsWrapsRightAscension(t *testing.T) {
	figs, err := ParseFigures(strings.NewReader(`{"features":[{"id":"X","geometry":{"type":"MultiLineString","coordinates":[[[-90,10],[30,-5]]]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	l := figs[0].Lines[0]
	if l[0] != (Position{270, 10}) || l[1] != (Position{30, -5}) {
		t.Errorf("got %+v", l)
	}
}

func TestParseConstellationsRejectsWrongGeometry(t *testing.T) {
	if _, err := ParseFigures(strings.NewReader(`{"features":[{"id":"X","geometry":{"type":"Point","coordinates":[1,2]}}]}`)); err == nil {
		t.Error("figures accepted a Point")
	}
	if _, err := ParseConstellationNames(strings.NewReader(`{"features":[{"id":"X","properties":{"name":"X"},"geometry":{"type":"MultiLineString","coordinates":[]}}]}`)); err == nil {
		t.Error("names accepted a MultiLineString")
	}
	if _, err := ParseFigures(strings.NewReader(`not json`)); err == nil {
		t.Error("figures accepted garbage")
	}
}

func TestEveryDesignationHasAConstellationName(t *testing.T) {
	open := func(name string) *os.File {
		f, err := os.Open("../../data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	names, err := ParseConstellationNames(open("constellations.json"))
	if err != nil {
		t.Fatal(err)
	}
	gen := map[string]string{}
	for _, n := range names {
		gen[n.Abbr] = n.Genitive
	}
	if gen["Ori"] != "Orionis" || gen["CMa"] != "Canis Majoris" {
		t.Errorf("genitives: Ori %q, CMa %q", gen["Ori"], gen["CMa"])
	}
	stars, err := Parse(open("bsc5.dat"))
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string]bool{}
	for _, s := range stars {
		if s.Con != "" && gen[s.Con] == "" {
			missing[s.Con] = true
		}
	}
	if len(missing) > 0 {
		t.Errorf("constellations with no name: %v", missing)
	}
}
