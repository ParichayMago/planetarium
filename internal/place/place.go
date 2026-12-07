// Package place holds named observing sites and parses coordinates typed by hand.
package place

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Place is a named observing site. Longitude is positive east.
type Place struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`  // degrees
	Lon  float64 `json:"lon"`  // degrees
	Zone string  `json:"zone"` // IANA time zone name, e.g. "Europe/London"
}

// Location loads the place's time zone.
func (p Place) Location() (*time.Location, error) { return time.LoadLocation(p.Zone) }

// ParseCoordinate reads a latitude or longitude in decimal degrees. It takes
// a signed number (negative is south or west) or a number followed by a
// hemisphere letter, with or without a space: "55.23", "-2.59", "55.23 N",
// "2.59W". A degree sign is ignored. Latitudes must lie within 90 degrees
// and longitudes within 180.
func ParseCoordinate(text string, isLat bool) (float64, error) {
	axis, letters, limit := "longitude", "EW", 180.0
	if isLat {
		axis, letters, limit = "latitude", "NS", 90.0
	}
	example := "2.59 W"
	if isLat {
		example = "55.23 N"
	}
	bad := fmt.Errorf("%s %q: use decimal degrees such as %s or a signed number", axis, strings.TrimSpace(text), example)

	s := strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(text, "°", "")))
	if s == "" {
		return 0, fmt.Errorf("%s is empty: use decimal degrees such as %s", axis, example)
	}
	sign := 1.0
	letter := ""
	if last := s[len(s)-1:]; strings.Contains("NSEW", last) {
		if !strings.Contains(letters, last) {
			return 0, fmt.Errorf("%s %q: %s is not a %s direction", axis, strings.TrimSpace(text), last, axis)
		}
		letter = last
		s = strings.TrimSpace(s[:len(s)-1])
		if letter == "S" || letter == "W" {
			sign = -1
		}
	}
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if letter != "" && strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%s %q: give either a minus sign or %s, not both", axis, strings.TrimSpace(text), letter)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, bad
	}
	v *= sign
	if math.Abs(v) > limit {
		return 0, fmt.Errorf("%s %q is out of range: must be between -%g and %g", axis, strings.TrimSpace(text), limit, limit)
	}
	return v, nil
}

// Parse builds a Place from the text typed into the place fields. An empty
// zone means Europe/London.
func Parse(name, lat, lon, zone string) (Place, error) {
	p := Place{Name: strings.TrimSpace(name), Zone: strings.TrimSpace(zone)}
	if p.Name == "" {
		return Place{}, fmt.Errorf("give the place a name")
	}
	if p.Zone == "" {
		p.Zone = "Europe/London"
	}
	var err error
	if p.Lat, err = ParseCoordinate(lat, true); err != nil {
		return Place{}, err
	}
	if p.Lon, err = ParseCoordinate(lon, false); err != nil {
		return Place{}, err
	}
	if _, err := p.Location(); err != nil {
		return Place{}, fmt.Errorf("time zone %q not recognised: use a name such as Europe/London or America/New_York", p.Zone)
	}
	return p, nil
}

// FormatLat writes a latitude the way ParseCoordinate reads it, e.g. "54.97 N".
func FormatLat(lat float64) string { return formatAxis(lat, "N", "S") }

// FormatLon writes a longitude the way ParseCoordinate reads it, e.g. "2.10 W".
func FormatLon(lon float64) string { return formatAxis(lon, "E", "W") }

func formatAxis(v float64, pos, neg string) string {
	if v < 0 {
		return fmt.Sprintf("%g %s", -v, neg)
	}
	return fmt.Sprintf("%g %s", v, pos)
}
