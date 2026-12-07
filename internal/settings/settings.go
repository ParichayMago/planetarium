// Package settings remembers how the finder controls were left: whether the
// view is turned through 180°, the field circles and the magnitude limit.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Settings are the finder controls as the user left them. A missing field in
// the file keeps its value from Defaults.
type Settings struct {
	// Inverted is whether the picture is turned through 180°, as in a finder
	// without a diagonal.
	Inverted bool `json:"finderTurned180"`
	// FieldOn is whether the field circles are shown, and FieldWidths their
	// widths in degrees.
	FieldOn     bool      `json:"fieldCircles"`
	FieldWidths []float64 `json:"fieldWidthsDegrees"`
	// LimitOn is whether stars fainter than LimitMagnitude are left out.
	LimitOn        bool    `json:"magnitudeLimit"`
	LimitMagnitude float64 `json:"limitingMagnitude"`
}

// Defaults are the settings of a first run.
func Defaults() Settings {
	return Settings{FieldWidths: []float64{1}, LimitMagnitude: 4.5}
}

// DefaultPath is where the settings live: planetarium/settings.json inside the
// user's configuration folder (~/.config on Linux), beside the saved places.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding your settings folder: %w", err)
	}
	return filepath.Join(dir, "planetarium", "settings.json"), nil
}

// Load reads the settings at path. A missing file is normal and gives the
// defaults. A file that can't be read as settings is renamed to
// settings.json.bad, so the next save doesn't destroy it, and the defaults are
// used; warning says so. The settings are always usable.
func Load(path string) (s Settings, warning string) {
	s = Defaults()
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, ""
	case err != nil:
		return Defaults(), fmt.Sprintf("Couldn't read your saved settings (%v); using the usual ones.", err)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		s = Defaults()
		bad := path + ".bad"
		if rerr := os.Rename(path, bad); rerr != nil {
			return s, fmt.Sprintf("Your saved settings file is damaged (%v) and couldn't be set aside (%v).", err, rerr)
		}
		return s, fmt.Sprintf("Your saved settings file was damaged, so it was kept as %s and the usual settings are being used.", bad)
	}
	if len(s.FieldWidths) == 0 {
		s.FieldWidths = Defaults().FieldWidths
	}
	return s, ""
}

// Save writes the settings to path, creating the folder if needed. The file is
// replaced in one step, so a crash can't leave half of it.
func Save(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("saving settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	return nil
}
