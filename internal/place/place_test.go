package place

import (
	"math"
	"strings"
	"testing"
	_ "time/tzdata"
)

func TestParseCoordinate(t *testing.T) {
	good := []struct {
		in    string
		isLat bool
		want  float64
	}{
		{"55.23", true, 55.23},
		{"55.23 N", true, 55.23},
		{"55.23N", true, 55.23},
		{" 55.23° n ", true, 55.23},
		{"33.9 S", true, -33.9},
		{"-33.9", true, -33.9},
		{"+54.97", true, 54.97},
		{"90", true, 90},
		{"-2.59", false, -2.59},
		{"2.59 W", false, -2.59},
		{"2.59w", false, -2.59},
		{"151.2 E", false, 151.2},
		{"151.2", false, 151.2},
		{"180", false, 180},
		{"0", false, 0},
	}
	for _, c := range good {
		got, err := ParseCoordinate(c.in, c.isLat)
		if err != nil || math.Abs(got-c.want) > 1e-12 {
			t.Errorf("ParseCoordinate(%q, lat=%v) = %v, %v; want %v", c.in, c.isLat, got, err, c.want)
		}
	}
	bad := []struct {
		in      string
		isLat   bool
		wantMsg string
	}{
		{"", true, "empty"},
		{"north", true, "decimal degrees"},
		{"55.23 W", true, "not a latitude"},
		{"2.59 N", false, "not a longitude"},
		{"-2.59 W", false, "not both"},
		{"91", true, "out of range"},
		{"-181", false, "out of range"},
		{"NaN", true, "decimal degrees"},
		{"Inf", true, "decimal degrees"},
		{"55,23", true, "decimal degrees"},
		{"55 14 N", true, "decimal degrees"},
	}
	for _, c := range bad {
		_, err := ParseCoordinate(c.in, c.isLat)
		if err == nil || !strings.Contains(err.Error(), c.wantMsg) {
			t.Errorf("ParseCoordinate(%q, lat=%v) error = %v, want one mentioning %q", c.in, c.isLat, err, c.wantMsg)
		}
	}
}

func TestParsePlace(t *testing.T) {
	p, err := Parse(" Kielder ", "55.23 N", "2.59 W", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Kielder" || p.Lat != 55.23 || p.Lon != -2.59 || p.Zone != "Europe/London" {
		t.Errorf("got %+v", p)
	}
	if _, err := p.Location(); err != nil {
		t.Error(err)
	}
	p, err = Parse("Sydney", "33.87 S", "151.21 E", "Australia/Sydney")
	if err != nil || p.Lat >= 0 || p.Lon <= 0 {
		t.Errorf("Sydney = %+v, %v", p, err)
	}
	for _, c := range [][4]string{
		{"", "55", "2", ""},
		{"X", "abc", "2", ""},
		{"X", "55", "200", ""},
		{"X", "55", "2", "Mars/Olympus"},
	} {
		if _, err := Parse(c[0], c[1], c[2], c[3]); err == nil {
			t.Errorf("Parse(%q) accepted bad input", c)
		}
	}
}

func TestFormatRoundTrips(t *testing.T) {
	for _, lat := range []float64{54.97, -33.87, 0, 90} {
		got, err := ParseCoordinate(FormatLat(lat), true)
		if err != nil || got != lat {
			t.Errorf("lat %v -> %q -> %v, %v", lat, FormatLat(lat), got, err)
		}
	}
	for _, lon := range []float64{-2.1, 151.21, 0, -180} {
		got, err := ParseCoordinate(FormatLon(lon), false)
		if err != nil || got != lon {
			t.Errorf("lon %v -> %q -> %v, %v", lon, FormatLon(lon), got, err)
		}
	}
	if FormatLat(54.97) != "54.97 N" || FormatLon(-2.1) != "2.1 W" {
		t.Errorf("got %q, %q", FormatLat(54.97), FormatLon(-2.1))
	}
}
