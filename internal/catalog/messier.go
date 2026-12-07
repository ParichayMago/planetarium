package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Messier is one object of Messier's catalogue.
type Messier struct {
	Number int      // 31 for M31
	Desig  string   // its NGC or IC number, e.g. "NGC 224"; may be empty
	Alt    string   // everyday name, e.g. "Andromeda" or "Crab Nebula"; may be empty
	Type   string   // the catalogue's type code: "gc", "oc", "s", "e", "i", "sfr", "pn", "snr", "rn" or "pos"
	Mag    float64  // visual magnitude
	Dim    string   // size in arcminutes as the catalogue writes it, "190x60" or "15"; may be empty
	Class  string   // morphological or Trumpler class; may be empty
	Pos    Position // J2000
}

// ID is the object's Messier number, e.g. "M31".
func (m Messier) ID() string { return "M" + strconv.Itoa(m.Number) }

// IsGalaxy reports whether the object is a galaxy.
func (m Messier) IsGalaxy() bool { return m.Type == "s" || m.Type == "e" || m.Type == "i" }

// Name is what the object is called besides its number, with "Galaxy" added to
// a galaxy's name where the catalogue leaves it out ("Andromeda Galaxy"). It
// is empty for an object with no name.
func (m Messier) Name() string {
	if m.Alt == "" {
		return ""
	}
	if m.IsGalaxy() && !strings.Contains(strings.ToLower(m.Alt), "galaxy") {
		return m.Alt + " Galaxy"
	}
	return m.Alt
}

// Label is how to refer to the object: "Andromeda Galaxy (M31)", or "M2" when
// it has no name.
func (m Messier) Label() string {
	if n := m.Name(); n != "" {
		return n + " (" + m.ID() + ")"
	}
	return m.ID()
}

// TypeName says what kind of object it is, in words.
func (m Messier) TypeName() string {
	switch m.Type {
	case "gc":
		return "Globular cluster"
	case "oc":
		return "Open cluster"
	case "s":
		return "Spiral galaxy"
	case "e":
		return "Elliptical galaxy"
	case "i":
		return "Irregular galaxy"
	case "sfr":
		return "Nebula, a star-forming region"
	case "pn":
		return "Planetary nebula"
	case "snr":
		return "Supernova remnant"
	case "rn":
		return "Reflection nebula"
	}
	return "Star cloud or asterism"
}

// Size describes how big it looks on the sky, e.g. "190′ × 60′", or "" when
// the catalogue gives none.
func (m Messier) Size() string {
	if m.Dim == "" {
		return ""
	}
	return strings.ReplaceAll(m.Dim, "x", "′ × ") + "′"
}

// Extent is the object's longest and shortest sides in arcminutes, which are
// the same for a round one. ok is false when the catalogue gives no size. It
// does not say which way the object lies.
func (m Messier) Extent() (major, minor float64, ok bool) {
	long, short, two := strings.Cut(m.Dim, "x")
	major, err := strconv.ParseFloat(long, 64)
	if err != nil || major <= 0 {
		return 0, 0, false
	}
	if !two {
		return major, major, true
	}
	if minor, err = strconv.ParseFloat(short, 64); err != nil || minor <= 0 {
		return 0, 0, false
	}
	return max(major, minor), min(major, minor), true
}

// ParseMessier reads messier.json: one Point per object, with its names and
// magnitude in the properties.
func ParseMessier(r io.Reader) ([]Messier, error) {
	var fc struct {
		Features []struct {
			ID         string `json:"id"`
			Properties struct {
				Desig string  `json:"desig"`
				Alt   string  `json:"alt"`
				Type  string  `json:"type"`
				Mag   float64 `json:"mag"`
				Dim   string  `json:"dim"`
				Cl    string  `json:"cl"`
			} `json:"properties"`
			Geometry struct {
				Type        string    `json:"type"`
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.NewDecoder(r).Decode(&fc); err != nil {
		return nil, fmt.Errorf("messier: %w", err)
	}
	var out []Messier
	for _, f := range fc.Features {
		num, err := strconv.Atoi(strings.TrimPrefix(f.ID, "M"))
		if err != nil || !strings.HasPrefix(f.ID, "M") {
			return nil, fmt.Errorf("messier: %q is not a Messier number", f.ID)
		}
		if f.Geometry.Type != "Point" {
			return nil, fmt.Errorf("messier: %s: geometry is %s, want Point", f.ID, f.Geometry.Type)
		}
		pos, err := position(f.Geometry.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("messier: %s: %w", f.ID, err)
		}
		p := f.Properties
		out = append(out, Messier{
			Number: num,
			Desig:  p.Desig,
			// The catalogue writes an acute accent for the apostrophe.
			Alt:   strings.ReplaceAll(p.Alt, "´", "’"),
			Type:  p.Type,
			Mag:   p.Mag,
			Dim:   p.Dim,
			Class: p.Cl,
			Pos:   pos,
		})
	}
	return out, nil
}
