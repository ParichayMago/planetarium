// Command planetarium shows the sky from a chosen place at a chosen time.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"strings"
	"time"
	_ "time/tzdata"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
	"planetarium/internal/place"
	"planetarium/internal/skyview"
	"planetarium/internal/timeinput"
)

//go:embed data/bsc5.dat
var bsc5 string

// The places the program knows at the start. The first one is where it opens.
// Longitude is negative west.
var startPlaces = []place.Place{
	{Name: "Hexham", Lat: 54.97, Lon: -2.10, Zone: "Europe/London"},
	{Name: "Kielder", Lat: 55.23, Lon: -2.59, Zone: "Europe/London"},
}

const (
	dateLayout  = "2006-01-02"
	timeLayout  = "15:04"
	captionTime = "Mon 2 Jan 2006, 15:04 MST"
)

func labelled(name string, w fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, widget.NewLabel(name), nil, w)
}

func placeLabel(p place.Place) string {
	return fmt.Sprintf("%s  %s", p.Name, skyview.FormatSite(astro.Site{Lat: p.Lat, Lon: p.Lon}))
}

func main() {
	stars, err := catalog.Parse(strings.NewReader(bsc5))
	if err != nil {
		log.Fatalf("reading star catalogue: %v", err)
	}

	// Saved places live in the user's settings folder. If it can't be found
	// the program still works; places just aren't remembered.
	placesPath, pathErr := place.DefaultPath()
	places, loadWarning := startPlaces, ""
	if pathErr == nil {
		places, loadWarning = place.LoadList(placesPath, startPlaces)
	} else {
		loadWarning = pathErr.Error() + ". Places you add won't be remembered."
	}
	here := startPlaces[0]
	for _, p := range places {
		if strings.EqualFold(p.Name, here.Name) {
			here = p // opens on Hexham, as last saved
		}
	}
	loc, err := here.Location()
	if err != nil {
		log.Fatalf("loading time zone: %v", err)
	}

	a := app.New()
	w := a.NewWindow("Planetarium")

	now := time.Now()
	sky := skyview.New(stars, astro.Site{Lat: here.Lat, Lon: here.Lon}, placeLabel(here), loc, now)

	// These are only touched on the UI thread. live means the sky follows the
	// clock. Typing in a time field stops that so the ticker can't overwrite
	// what is being typed; filling is set while the program writes the fields.
	live := true
	filling := false
	places = append([]place.Place(nil), places...)

	status := widget.NewLabel("")

	// Time controls.
	dateEntry := widget.NewEntry()
	dateEntry.SetPlaceHolder("YYYY-MM-DD")
	timeEntry := widget.NewEntry()
	timeEntry.SetPlaceHolder("HH:MM")
	fillTime := func(t time.Time) {
		filling = true
		dateEntry.SetText(t.In(loc).Format(dateLayout))
		timeEntry.SetText(t.In(loc).Format(timeLayout))
		filling = false
	}
	fillTime(now)
	zoneNote := func() string { return "Times are in " + loc.String() + " time." }
	status.SetText("Showing the sky now. " + zoneNote())
	if loadWarning != "" {
		status.SetText(loadWarning)
	}

	applyTime := func() {
		t, err := timeinput.Parse(dateEntry.Text, timeEntry.Text, loc)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		live = false
		sky.SetTime(t)
		status.SetText("Showing " + t.Format(captionTime) + ". Press Now to follow the clock.")
	}
	showNow := func() {
		live = true
		t := time.Now()
		fillTime(t)
		sky.SetTime(t)
		status.SetText("Showing the sky now. " + zoneNote())
	}
	edited := func(string) {
		if !filling && live {
			live = false
			status.SetText("Press Show (or Enter) to draw this time.")
		}
	}
	dateEntry.OnChanged = edited
	timeEntry.OnChanged = edited
	dateEntry.OnSubmitted = func(string) { applyTime() }
	timeEntry.OnSubmitted = func(string) { applyTime() }

	// Place controls.
	nameEntry := widget.NewEntry()
	latEntry := widget.NewEntry()
	latEntry.SetPlaceHolder("e.g. 55.23 N")
	lonEntry := widget.NewEntry()
	lonEntry.SetPlaceHolder("e.g. 2.59 W")
	zoneEntry := widget.NewEntry()
	zoneEntry.SetPlaceHolder("Europe/London")
	fillPlace := func(p place.Place) {
		nameEntry.SetText(p.Name)
		latEntry.SetText(place.FormatLat(p.Lat))
		lonEntry.SetText(place.FormatLon(p.Lon))
		zoneEntry.SetText(p.Zone)
	}
	fillPlace(here)

	placeNames := func() []string {
		names := make([]string, len(places))
		for i, p := range places {
			names[i] = p.Name
		}
		return names
	}
	picking := false // set while the program changes the drop-down
	var picker *widget.Select

	// goTo moves the observer. The moment shown stays the same; only the
	// zone it is written in can change.
	goTo := func(p place.Place) {
		newLoc, err := p.Location()
		if err != nil {
			status.SetText(err.Error())
			return
		}
		loc = newLoc
		sky.SetPlace(astro.Site{Lat: p.Lat, Lon: p.Lon}, placeLabel(p), loc)
		fillTime(sky.Time())
		if live {
			status.SetText("Showing the sky now from " + p.Name + ". " + zoneNote())
		} else {
			status.SetText("Showing " + p.Name + " at " + sky.Time().In(loc).Format(captionTime) + ".")
		}
	}
	setPlace := func() {
		p, err := place.Parse(nameEntry.Text, latEntry.Text, lonEntry.Text, zoneEntry.Text)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		known := false
		for i := range places {
			if strings.EqualFold(places[i].Name, p.Name) {
				places[i], known = p, true
				p.Name = places[i].Name
				break
			}
		}
		if !known {
			places = append(places, p)
		}
		picking = true
		picker.SetOptions(placeNames())
		picker.SetSelected(p.Name)
		picking = false
		zoneEntry.SetText(p.Zone)
		goTo(p)
		if pathErr != nil {
			status.SetText(status.Text + " (Not saved: " + pathErr.Error() + ".)")
		} else if err := place.SaveList(placesPath, places); err != nil {
			status.SetText(status.Text + " (Couldn't save your places: " + err.Error() + ".)")
		}
	}
	picker = widget.NewSelect(placeNames(), func(name string) {
		if picking {
			return
		}
		for _, p := range places {
			if p.Name == name {
				fillPlace(p)
				goTo(p)
				return
			}
		}
	})
	picking = true
	picker.SetSelected(here.Name)
	picking = false
	for _, e := range []*widget.Entry{nameEntry, latEntry, lonEntry, zoneEntry} {
		e.OnSubmitted = func(string) { setPlace() }
	}

	gridCheck := widget.NewCheck("Altitude and azimuth grid", sky.SetGrid)
	gridCheck.SetChecked(true)

	placeRow := container.NewGridWithColumns(4,
		labelled("Name", nameEntry),
		labelled("Latitude", latEntry),
		labelled("Longitude", lonEntry),
		labelled("Time zone", zoneEntry),
	)
	controls := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("Place"), widget.NewButton("Go to place", setPlace), picker),
		placeRow,
		container.NewGridWithColumns(2,
			labelled("Date", dateEntry),
			labelled("Time", timeEntry)),
		container.NewGridWithColumns(3,
			widget.NewButton("Show", applyTime),
			widget.NewButton("Now", showNow),
			gridCheck),
		status,
	)
	w.SetContent(container.NewBorder(nil, controls, nil, nil, sky))
	w.Resize(fyne.NewSize(1100, 900))

	go func() {
		for range time.Tick(30 * time.Second) {
			t := time.Now()
			fyne.Do(func() {
				if live {
					fillTime(t)
					sky.SetTime(t)
				}
			})
		}
	}()

	w.ShowAndRun()
}
