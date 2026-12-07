package place

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type fileFormat struct {
	Places []Place `json:"places"`
}

// DefaultPath is where the place list lives: planetarium/places.json inside
// the user's configuration folder (~/.config on Linux).
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding your settings folder: %w", err)
	}
	return filepath.Join(dir, "planetarium", "places.json"), nil
}

// valid reports whether a stored place can be used.
func valid(p Place) bool {
	if strings.TrimSpace(p.Name) == "" || math.IsNaN(p.Lat) || math.IsNaN(p.Lon) ||
		math.Abs(p.Lat) > 90 || math.Abs(p.Lon) > 180 {
		return false
	}
	_, err := p.Location()
	return err == nil
}

// LoadList returns the saved places followed by any of defaults that the file
// doesn't already name (compared ignoring case), with the defaults that were
// missing placed first. A missing file is normal and gives just the defaults.
// If the file can't be read as a place list it is renamed to places.json.bad,
// so the next save doesn't destroy it, and the defaults are used. Entries
// with an empty name, impossible coordinates or an unknown time zone are
// dropped. Problems are described in warning; the list is always usable.
func LoadList(path string, defaults []Place) (list []Place, warning string) {
	var saved []Place
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		warning = fmt.Sprintf("Couldn't read your saved places (%v); using the built-in ones.", err)
	default:
		var f fileFormat
		if err := json.Unmarshal(data, &f); err != nil {
			bad := path + ".bad"
			if rerr := os.Rename(path, bad); rerr != nil {
				warning = fmt.Sprintf("Your saved places file is damaged (%v) and couldn't be set aside (%v).", err, rerr)
			} else {
				warning = fmt.Sprintf("Your saved places file was damaged, so it was kept as %s and the built-in places are being used.", bad)
			}
			break
		}
		dropped := 0
		for _, p := range f.Places {
			p.Name = strings.TrimSpace(p.Name)
			if !valid(p) || has(saved, p.Name) {
				dropped++
				continue
			}
			saved = append(saved, p)
		}
		if dropped > 0 {
			warning = fmt.Sprintf("Ignored %d unusable entries in your saved places.", dropped)
		}
	}

	var missing []Place
	for _, d := range defaults {
		if !has(saved, d.Name) {
			missing = append(missing, d)
		}
	}
	return append(missing, saved...), warning
}

func has(list []Place, name string) bool {
	for _, p := range list {
		if strings.EqualFold(p.Name, name) {
			return true
		}
	}
	return false
}

// SaveList writes the places to path, creating the folder if needed. The
// file is replaced in one step, so a crash can't leave half a list.
func SaveList(path string, list []Place) error {
	data, err := json.MarshalIndent(fileFormat{Places: list}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "places-*.tmp")
	if err != nil {
		return fmt.Errorf("saving places: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("saving places: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("saving places: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fmt.Errorf("saving places: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("saving places: %w", err)
	}
	return nil
}
