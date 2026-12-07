package place

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var defaults = []Place{
	{Name: "Hexham", Lat: 54.97, Lon: -2.10, Zone: "Europe/London"},
	{Name: "Kielder", Lat: 55.23, Lon: -2.59, Zone: "Europe/London"},
}

func TestSaveThenLoadKeepsEveryPlaceWithItsZone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "planetarium", "places.json")
	list := append([]Place(nil), defaults...)
	list = append(list,
		Place{Name: "La Palma", Lat: 28.76, Lon: -17.88, Zone: "Atlantic/Canary"},
		Place{Name: "Siding Spring", Lat: -31.27, Lon: 149.07, Zone: "Australia/Sydney"})
	if err := SaveList(path, list); err != nil {
		t.Fatal(err)
	}
	got, warn := LoadList(path, defaults)
	if warn != "" {
		t.Errorf("warning: %s", warn)
	}
	if !reflect.DeepEqual(got, list) {
		t.Errorf("got %+v\nwant %+v", got, list)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("leftover files in the settings folder: %v", entries)
	}
}

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	got, warn := LoadList(filepath.Join(t.TempDir(), "places.json"), defaults)
	if warn != "" || !reflect.DeepEqual(got, defaults) {
		t.Errorf("got %+v, %q", got, warn)
	}
}

func TestLoadAddsMissingDefaultsFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "places.json")
	only := []Place{{Name: "La Palma", Lat: 28.76, Lon: -17.88, Zone: "Atlantic/Canary"}, {Name: "kielder", Lat: 55, Lon: -2.5, Zone: "Europe/London"}}
	if err := SaveList(path, only); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadList(path, defaults)
	names := []string{}
	for _, p := range got {
		names = append(names, p.Name)
	}
	if want := []string{"Hexham", "La Palma", "kielder"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if got[2].Lat != 55 {
		t.Error("the saved Kielder was replaced by the default")
	}
}

func TestLoadDamagedFileIsSetAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "places.json")
	if err := os.WriteFile(path, []byte(`{"places": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, warn := LoadList(path, defaults)
	if !reflect.DeepEqual(got, defaults) {
		t.Errorf("got %+v", got)
	}
	if !strings.Contains(warn, "places.json.bad") {
		t.Errorf("warning = %q", warn)
	}
	if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != `{"places": [` {
		t.Errorf("damaged file not kept: %q, %v", b, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("damaged file left in place to be overwritten")
	}
}

func TestLoadDropsUnusableEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "places.json")
	body := `{"places": [
		{"name": "Good", "lat": 10, "lon": 20, "zone": "Europe/Paris"},
		{"name": "", "lat": 10, "lon": 20, "zone": "Europe/Paris"},
		{"name": "TooFar", "lat": 100, "lon": 20, "zone": "Europe/Paris"},
		{"name": "NoZone", "lat": 10, "lon": 20, "zone": "Mars/Olympus"},
		{"name": "good", "lat": 11, "lon": 21, "zone": "Europe/Paris"}
	]}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, warn := LoadList(path, nil)
	if len(got) != 1 || got[0].Name != "Good" {
		t.Errorf("got %+v", got)
	}
	if !strings.Contains(warn, "4") {
		t.Errorf("warning = %q, want it to count 4 ignored entries", warn)
	}
}

func TestSaveIntoUnwritableLocationFails(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveList(filepath.Join(blocker, "places.json"), defaults); err == nil {
		t.Error("expected an error when the folder can't be created")
	}
}

func TestDefaultPathIsInTheConfigFolder(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	got, err := DefaultPath()
	if err != nil {
		t.Skip(err)
	}
	if want := filepath.Join(cfg, "planetarium", "places.json"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
