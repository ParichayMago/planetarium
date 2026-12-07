package catalog

import (
	"os"
	"strings"
	"testing"
)

func TestProperNamesOnTheRealCatalogue(t *testing.T) {
	open := func(name string) *os.File {
		f, err := os.Open("../../data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	stars, err := Parse(open("bsc5.dat"))
	if err != nil {
		t.Fatal(err)
	}
	names, err := ParseStarNames(open("starnames.json"))
	if err != nil {
		t.Fatal(err)
	}
	AttachNames(stars, names)
	byHR := map[int]Star{}
	named := 0
	for _, s := range stars {
		byHR[s.HR] = s
		if s.Proper != "" {
			named++
		}
	}
	for hr, want := range map[int]string{
		2061: "Betelgeuse", 1713: "Rigel", 1457: "Aldebaran", 2491: "Sirius",
		424: "Polaris", 5340: "Arcturus", 7001: "Vega", 5054: "Mizar", 936: "Algol",
	} {
		if got := byHR[hr].Proper; got != want {
			t.Errorf("HR %d is %q, want %q", hr, got, want)
		}
	}
	// Every star brighter than magnitude 1.5 has a name.
	for _, s := range stars {
		if s.Mag < 1.5 && s.Proper == "" {
			t.Errorf("HR %d (%s, mag %.2f) has no proper name", s.HR, s.Name, s.Mag)
		}
	}
	if named < 400 || named > 700 {
		t.Errorf("%d named stars", named)
	}
}

func TestParseStarNamesAndAttach(t *testing.T) {
	names, err := ParseStarNames(strings.NewReader(`{
		"1":{"name":"","hd":"HD 5"},
		"2":{"name":"Alpha","hd":"HD\u2009100"},
		"3":{"name":"NoHD"},
		"4":{"name":"Odd","hd":"BD+1 2"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != (StarName{"Alpha", 100}) {
		t.Fatalf("names = %+v", names)
	}
	stars := []Star{{HR: 1, HD: 100, Mag: 3}, {HR: 2, HD: 100, Mag: 2}, {HR: 3, HD: 0}}
	AttachNames(stars, names)
	if stars[0].Proper != "" || stars[1].Proper != "Alpha" || stars[2].Proper != "" {
		t.Errorf("attached %+v", stars)
	}
	if _, err := ParseStarNames(strings.NewReader("[")); err == nil {
		t.Error("accepted garbage")
	}
}
