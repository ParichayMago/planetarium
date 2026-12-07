// Package plan remembers the observing plan across runs: the targets on
// tonight's list, the window the observer will be out and the place the plan
// is for.
package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Target kinds, as written in the file.
const (
	KindStar    = "star"    // HR is its Bright Star Catalogue number
	KindMessier = "messier" // Messier is its number
	KindPlanet  = "planet"  // Planet is its name
	KindMoon    = "moon"
)

// Target is something on the list, named by what identifies it in the
// catalogues rather than by its position in them.
type Target struct {
	Kind    string `json:"kind"`
	HR      int    `json:"hr,omitempty"`
	Messier int    `json:"messier,omitempty"`
	Planet  string `json:"planet,omitempty"`
}

// Window is the stretch of the night the observer will be out, as two times of
// day written HH:MM.
type Window struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Plan is what is kept. Targets are in the order they were added.
type Plan struct {
	Place   string   `json:"place,omitempty"`
	Window  *Window  `json:"window,omitempty"`
	Targets []Target `json:"targets"`
}

// DefaultPath is where the plan lives: planetarium/plan.json inside the user's
// configuration folder (~/.config on Linux), beside the saved places and
// settings.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding your settings folder: %w", err)
	}
	return filepath.Join(dir, "planetarium", "plan.json"), nil
}

func validClock(s string) bool {
	_, err := time.Parse("15:04", s)
	return err == nil
}

// clean drops what can't be used: targets of an unknown kind or with nothing
// to identify them, repeats, and a window that isn't two times of day. It says
// how many targets it dropped.
func (p *Plan) clean() (dropped int) {
	var kept []Target
	seen := map[Target]bool{}
	for _, t := range p.Targets {
		ok := false
		switch t.Kind {
		case KindStar:
			t = Target{Kind: t.Kind, HR: t.HR}
			ok = t.HR > 0
		case KindMessier:
			t = Target{Kind: t.Kind, Messier: t.Messier}
			ok = t.Messier > 0
		case KindPlanet:
			t = Target{Kind: t.Kind, Planet: t.Planet}
			ok = t.Planet != ""
		case KindMoon:
			t = Target{Kind: t.Kind}
			ok = true
		}
		if !ok || seen[t] {
			dropped++
			continue
		}
		seen[t] = true
		kept = append(kept, t)
	}
	p.Targets = kept
	if p.Window != nil && !(validClock(p.Window.From) && validClock(p.Window.To)) {
		p.Window = nil
	}
	return dropped
}

// Load reads the plan at path. A missing file is normal and gives an empty
// plan. A file that can't be read as a plan is renamed to plan.json.bad, so the
// next save doesn't destroy it, and the plan is empty; warning says so. Parts
// of a plan that can't be used are left out and noted. The plan is always
// usable.
func Load(path string) (p Plan, warning string) {
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return Plan{}, ""
	case err != nil:
		return Plan{}, fmt.Sprintf("Couldn't read your saved observing plan (%v); starting with an empty list.", err)
	}
	if err := json.Unmarshal(data, &p); err != nil {
		bad := path + ".bad"
		if rerr := os.Rename(path, bad); rerr != nil {
			return Plan{}, fmt.Sprintf("Your saved observing plan is damaged (%v) and couldn't be set aside (%v).", err, rerr)
		}
		return Plan{}, fmt.Sprintf("Your saved observing plan was damaged, so it was kept as %s and the list starts empty.", bad)
	}
	if n := p.clean(); n > 0 {
		warning = fmt.Sprintf("%d target(s) in your saved observing plan couldn't be used and were left out.", n)
	}
	return p, warning
}

// Save writes the plan to path, creating the folder if needed. The file is
// replaced in one step, so a crash can't leave half of it.
func Save(path string, p Plan) error {
	if p.Targets == nil {
		p.Targets = []Target{}
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "plan-*.tmp")
	if err != nil {
		return fmt.Errorf("saving the observing plan: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("saving the observing plan: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("saving the observing plan: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return fmt.Errorf("saving the observing plan: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("saving the observing plan: %w", err)
	}
	return nil
}
