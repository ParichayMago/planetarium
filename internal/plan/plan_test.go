package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSaveThenLoadGivesTheSamePlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "plan.json")
	want := Plan{
		Place:  "Kielder",
		Window: &Window{From: "21:00", To: "00:30"},
		Targets: []Target{
			{Kind: KindMessier, Messier: 33}, {Kind: KindStar, HR: 2061},
			{Kind: KindPlanet, Planet: "Saturn"}, {Kind: KindMoon},
		},
	}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, warning := Load(path)
	if warning != "" || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v (%q), want %+v", got, warning, want)
	}
	// No temporary files are left beside it.
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("%d files in the folder", len(entries))
	}
}

func TestNoFileIsAnEmptyPlanAndAnEmptyPlanSavesAsAList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if p, w := Load(path); w != "" || len(p.Targets) != 0 || p.Window != nil || p.Place != "" {
		t.Errorf("%+v %q", p, w)
	}
	if err := Save(path, Plan{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"targets": []`) {
		t.Errorf("file:\n%s", data)
	}
}

func TestDamagedFileIsKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	p, w := Load(path)
	if len(p.Targets) != 0 || !strings.Contains(w, "plan.json.bad") {
		t.Errorf("%+v %q", p, w)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Error("damaged file not kept:", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("damaged file still in place")
	}
}

func TestUnusablePartsAreLeftOutAndSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	os.WriteFile(path, []byte(`{
	  "place": "Hexham",
	  "window": {"from": "9pm", "to": "00:30"},
	  "targets": [
	    {"kind": "messier", "messier": 31},
	    {"kind": "messier", "messier": 31},
	    {"kind": "comet", "hr": 5},
	    {"kind": "star"},
	    {"kind": "planet", "planet": "Jupiter", "hr": 99},
	    {"kind": "moon"}
	  ]}`), 0o644)
	p, w := Load(path)
	want := []Target{{Kind: KindMessier, Messier: 31}, {Kind: KindPlanet, Planet: "Jupiter"}, {Kind: KindMoon}}
	if !reflect.DeepEqual(p.Targets, want) {
		t.Errorf("targets %+v", p.Targets)
	}
	if p.Window != nil {
		t.Errorf("window %+v kept though 9pm isn't a time", p.Window)
	}
	if !strings.Contains(w, "3 target(s)") {
		t.Errorf("warning %q", w)
	}
	if p.Place != "Hexham" {
		t.Errorf("place %q", p.Place)
	}
}
