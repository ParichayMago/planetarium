package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
)

// Position is a point on the sky, J2000, in degrees.
type Position struct {
	RA, Dec float64
}

// Figure is the stick figure of one constellation: polylines joining stars.
type Figure struct {
	ID    string
	Lines [][]Position
}

// ConstellationName is a constellation's name and where to write it.
type ConstellationName struct {
	ID       string
	Name     string
	English  string   // everyday name, e.g. "Hunter" or "Big Dipper"; may equal Name
	Abbr     string   // the three or four letter abbreviation, e.g. "Ori"
	Genitive string   // as used in a star's designation, e.g. "Orionis"
	Rank     int      // 1 for the most prominent constellations to 3; lower wins when names collide
	Pos      Position // where its name is written
	Centre   Position // the middle of its figure, where it is best shown; Pos if the catalogue gives none
}

type geoFeatures struct {
	Features []struct {
		ID         string `json:"id"`
		Properties struct {
			Name  string `json:"name"`
			Rank  string `json:"rank"`
			Desig string `json:"desig"`
			En    string `json:"en"`
			Gen   string `json:"gen"`
			// Display is the right ascension and declination of the middle
			// of the figure, then a zoom the catalogue suggests.
			Display []float64 `json:"display"`
		} `json:"properties"`
		Geometry struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// position converts a GeoJSON [longitude, latitude] pair, where longitude is
// right ascension from -180 to 180, to a Position.
func position(c []float64) (Position, error) {
	if len(c) < 2 {
		return Position{}, fmt.Errorf("coordinate has %d numbers, want 2", len(c))
	}
	return Position{RA: math.Mod(c[0]+360, 360), Dec: c[1]}, nil
}

// ParseFigures reads constellations.lines.json: one MultiLineString per
// constellation.
func ParseFigures(r io.Reader) ([]Figure, error) {
	var fc geoFeatures
	if err := json.NewDecoder(r).Decode(&fc); err != nil {
		return nil, fmt.Errorf("constellation lines: %w", err)
	}
	var figs []Figure
	for _, f := range fc.Features {
		if f.Geometry.Type != "MultiLineString" {
			return nil, fmt.Errorf("constellation lines: %s: geometry is %s, want MultiLineString", f.ID, f.Geometry.Type)
		}
		var lines [][][]float64
		if err := json.Unmarshal(f.Geometry.Coordinates, &lines); err != nil {
			return nil, fmt.Errorf("constellation lines: %s: %w", f.ID, err)
		}
		fig := Figure{ID: f.ID}
		for _, line := range lines {
			var pl []Position
			for _, c := range line {
				p, err := position(c)
				if err != nil {
					return nil, fmt.Errorf("constellation lines: %s: %w", f.ID, err)
				}
				pl = append(pl, p)
			}
			fig.Lines = append(fig.Lines, pl)
		}
		figs = append(figs, fig)
	}
	return figs, nil
}

// ParseConstellationNames reads constellations.json: one Point per
// constellation, where its name is best written.
func ParseConstellationNames(r io.Reader) ([]ConstellationName, error) {
	var fc geoFeatures
	if err := json.NewDecoder(r).Decode(&fc); err != nil {
		return nil, fmt.Errorf("constellation names: %w", err)
	}
	var names []ConstellationName
	for _, f := range fc.Features {
		if f.Geometry.Type != "Point" {
			return nil, fmt.Errorf("constellation names: %s: geometry is %s, want Point", f.ID, f.Geometry.Type)
		}
		var c []float64
		if err := json.Unmarshal(f.Geometry.Coordinates, &c); err != nil {
			return nil, fmt.Errorf("constellation names: %s: %w", f.ID, err)
		}
		pos, err := position(c)
		if err != nil {
			return nil, fmt.Errorf("constellation names: %s: %w", f.ID, err)
		}
		name := f.Properties.Name
		if name == "" {
			return nil, fmt.Errorf("constellation names: %s: no name", f.ID)
		}
		rank, err := strconv.Atoi(f.Properties.Rank)
		if err != nil {
			rank = 3
		}
		centre := pos
		if len(f.Properties.Display) >= 2 {
			if centre, err = position(f.Properties.Display); err != nil {
				return nil, fmt.Errorf("constellation names: %s: display: %w", f.ID, err)
			}
		}
		names = append(names, ConstellationName{ID: f.ID, Name: name, English: f.Properties.En, Abbr: f.Properties.Desig, Genitive: f.Properties.Gen, Rank: rank, Pos: pos, Centre: centre})
	}
	return names, nil
}
