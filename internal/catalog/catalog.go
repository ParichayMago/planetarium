// Package catalog reads the Yale Bright Star Catalogue (BSC5).
package catalog

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Star is one catalogue entry with J2000 coordinates.
type Star struct {
	HR   int    // Harvard Revised number
	HD   int    // Henry Draper number; 0 if it has none
	Name string // Bayer/Flamsteed designation field; may be empty
	// Proper is the star's proper name, such as "Betelgeuse"; empty for most
	// stars. AttachNames fills it in.
	Proper string
	RA     float64 // right ascension, degrees, J2000
	Dec    float64 // declination, degrees, J2000
	Mag    float64 // visual magnitude
}

// Parse reads fixed-width BSC5 records. Entries without a position or
// magnitude (a handful of retired novae and non-stellar objects) are skipped.
func Parse(r io.Reader) ([]Star, error) {
	var stars []Star
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 512), 1<<20)
	for n := 1; sc.Scan(); n++ {
		text := sc.Text()
		if strings.TrimSpace(text) == "" {
			continue
		}
		if len(text) < 107 {
			return nil, fmt.Errorf("line %d: record too short (%d bytes)", n, len(text))
		}
		// Byte positions are 1-based and inclusive, as in bsc5.readme.
		field := func(from, to int) string { return strings.TrimSpace(text[from-1 : to]) }

		if field(76, 83) == "" || field(84, 90) == "" || field(103, 107) == "" {
			continue
		}

		var perr error
		num := func(label string, from, to int) float64 {
			v, err := strconv.ParseFloat(field(from, to), 64)
			if err != nil && perr == nil {
				perr = fmt.Errorf("line %d: %s: %w", n, label, err)
			}
			return v
		}
		hr := int(num("HR", 1, 4))
		ra := (num("RAh", 76, 77) + num("RAm", 78, 79)/60 + num("RAs", 80, 83)/3600) * 15
		dec := num("DEd", 85, 86) + num("DEm", 87, 88)/60 + num("DEs", 89, 90)/3600
		if field(84, 84) == "-" {
			dec = -dec
		}
		mag := num("Vmag", 103, 107)
		if perr != nil {
			return nil, perr
		}
		hd, _ := strconv.Atoi(field(26, 31))
		stars = append(stars, Star{HR: hr, HD: hd, Name: field(5, 14), RA: ra, Dec: dec, Mag: mag})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return stars, nil
}
