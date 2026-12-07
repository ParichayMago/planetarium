package catalog

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestParseRealCatalogue(t *testing.T) {
	f, err := os.Open("../../data/bsc5.dat")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stars, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	// 9110 records, 14 of which have no position.
	if len(stars) != 9096 {
		t.Errorf("got %d stars, want 9096", len(stars))
	}
	byHR := map[int]Star{}
	for _, s := range stars {
		byHR[s.HR] = s
	}
	cases := []struct {
		hr      int
		name    string
		ra, dec float64
		mag     float64
	}{
		{2491, "Sirius", 101.287, -16.716, -1.46},
		{424, "Polaris", 37.953, 89.264, 2.02},
		{5340, "Arcturus", 213.915, 19.182, -0.04},
	}
	for _, c := range cases {
		s, ok := byHR[c.hr]
		if !ok {
			t.Errorf("%s (HR %d) missing", c.name, c.hr)
			continue
		}
		if math.Abs(s.RA-c.ra) > 0.01 || math.Abs(s.Dec-c.dec) > 0.01 || math.Abs(s.Mag-c.mag) > 0.01 {
			t.Errorf("%s = %+v, want RA %.3f Dec %.3f mag %.2f", c.name, s, c.ra, c.dec, c.mag)
		}
	}
}

func TestSouthernDeclinationUnderOneDegree(t *testing.T) {
	// HR 2 is at -00°30'11": the sign lives in its own column, so a "-00"
	// degree field must still produce a negative declination.
	line := "   2          BD-01 4525      6128569                       235956.2-010330000503.8-003011 98.33-61.14 6.29  +1.10 +1.02        gG9                 +0.045-0.060      +014V"
	stars, err := Parse(strings.NewReader(line))
	if err != nil {
		t.Fatal(err)
	}
	if len(stars) != 1 || stars[0].Dec > -0.5 || stars[0].Dec < -0.51 {
		t.Fatalf("got %+v", stars)
	}
}
