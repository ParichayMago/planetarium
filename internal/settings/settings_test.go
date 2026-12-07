package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSaveThenLoadKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "planetarium", "settings.json")
	want := Settings{Inverted: true, FieldOn: true, FieldWidths: []float64{5, 1}, LimitOn: true, LimitMagnitude: 4.5}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, warn := Load(path)
	if warn != "" || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %q; want %+v", got, warn, want)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("leftover files in the settings folder: %v", entries)
	}
}

func TestZeroAndNegativeMagnitudeAreKept(t *testing.T) {
	for _, m := range []float64{0, -1.5, 15} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := Save(path, Settings{FieldWidths: []float64{1}, LimitMagnitude: m}); err != nil {
			t.Fatal(err)
		}
		if got, _ := Load(path); got.LimitMagnitude != m {
			t.Errorf("limit %v came back as %v", m, got.LimitMagnitude)
		}
	}
}

func TestMissingFileGivesDefaults(t *testing.T) {
	got, warn := Load(filepath.Join(t.TempDir(), "settings.json"))
	if warn != "" || !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("got %+v, %q", got, warn)
	}
	d := Defaults()
	if d.Inverted || d.FieldOn || d.LimitOn || !reflect.DeepEqual(d.FieldWidths, []float64{1}) || d.LimitMagnitude != 4.5 {
		t.Errorf("defaults %+v", d)
	}
}

func TestFieldsMissingFromTheFileKeepTheirDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"finderTurned180": true, "somethingNew": [1, 2]}`), 0o644)
	got, warn := Load(path)
	want := Defaults()
	want.Inverted = true
	if warn != "" || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %q; want %+v", got, warn, want)
	}
	// An empty list of widths is the default one.
	os.WriteFile(path, []byte(`{"fieldWidthsDegrees": []}`), 0o644)
	if got, _ := Load(path); !reflect.DeepEqual(got.FieldWidths, []float64{1}) {
		t.Errorf("widths %v", got.FieldWidths)
	}
}

func TestDamagedFileIsKeptAndDefaultsUsed(t *testing.T) {
	for _, bad := range []string{"{", "not json", `{"limitingMagnitude": "faint"}`, `{"fieldWidthsDegrees": 1e999}`} {
		path := filepath.Join(t.TempDir(), "settings.json")
		os.WriteFile(path, []byte(bad), 0o644)
		got, warn := Load(path)
		if !reflect.DeepEqual(got, Defaults()) {
			t.Errorf("%q: got %+v", bad, got)
		}
		if !strings.Contains(warn, "damaged") || !strings.Contains(warn, "settings.json.bad") {
			t.Errorf("%q: warning %q", bad, warn)
		}
		if data, err := os.ReadFile(path + ".bad"); err != nil || string(data) != bad {
			t.Errorf("%q: the damaged file was not kept: %v", bad, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%q: the damaged file is still in the way", bad)
		}
	}
}

func TestSaveFailsCleanlyWhereItCannotWrite(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	if err := Save(filepath.Join(blocker, "planetarium", "settings.json"), Defaults()); err == nil {
		t.Error("saved under a file")
	}
}

func TestDefaultPathIsBesideThePlaces(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	got, err := DefaultPath()
	if err != nil || got != "/tmp/xdg/planetarium/settings.json" {
		t.Errorf("%q, %v", got, err)
	}
}
