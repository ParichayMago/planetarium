package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// StarName is a proper name and the Henry Draper number of the star it names.
type StarName struct {
	Name string
	HD   int
}

// ParseStarNames reads starnames.json, which is keyed by Hipparcos number and
// has an entry for every star d3-celestial knows, most of them nameless. Only
// the named stars that carry an HD number are returned, as that is how they
// are matched to the Bright Star Catalogue.
func ParseStarNames(r io.Reader) ([]StarName, error) {
	var entries map[string]struct {
		Name string `json:"name"`
		HD   string `json:"hd"`
	}
	if err := json.NewDecoder(r).Decode(&entries); err != nil {
		return nil, fmt.Errorf("star names: %w", err)
	}
	var names []StarName
	for _, e := range entries {
		if e.Name == "" {
			continue
		}
		// Written "HD 39801", with a thin space.
		rest, ok := strings.CutPrefix(e.HD, "HD")
		if !ok {
			continue
		}
		hd, err := strconv.Atoi(strings.TrimFunc(rest, func(c rune) bool { return c < '0' || c > '9' }))
		if err != nil {
			continue
		}
		names = append(names, StarName{Name: e.Name, HD: hd})
	}
	return names, nil
}

// AttachNames sets Proper on each star whose HD number is in names. Where two
// catalogue entries share an HD number, the brighter takes the name.
func AttachNames(stars []Star, names []StarName) {
	brightest := map[int]int{} // HD number to index in stars
	for i, s := range stars {
		if s.HD == 0 {
			continue
		}
		if j, ok := brightest[s.HD]; !ok || s.Mag < stars[j].Mag {
			brightest[s.HD] = i
		}
	}
	for _, n := range names {
		if i, ok := brightest[n.HD]; ok {
			stars[i].Proper = n.Name
		}
	}
}
