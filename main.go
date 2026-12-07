// Command planetarium shows the sky from a fixed place at a chosen time.
package main

import (
	_ "embed"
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
	"planetarium/internal/skyview"
	"planetarium/internal/timeinput"
)

//go:embed data/bsc5.dat
var bsc5 string

// Hexham, Northumberland. Longitude is negative west.
var hexham = astro.Site{Lat: 54.97, Lon: -2.10}

const (
	dateLayout = "2006-01-02"
	timeLayout = "15:04"
)

func main() {
	stars, err := catalog.Parse(strings.NewReader(bsc5))
	if err != nil {
		log.Fatalf("reading star catalogue: %v", err)
	}
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		log.Fatalf("loading time zone: %v", err)
	}

	a := app.New()
	w := a.NewWindow("Planetarium")

	now := time.Now()
	sky := skyview.New(stars, hexham, "Hexham  "+skyview.FormatSite(hexham), loc, now)

	// live and filling are only touched on the UI thread. Typing in either
	// field stops the sky following the clock so the ticker can't overwrite
	// what is being typed.
	live := true
	filling := false

	dateEntry := widget.NewEntry()
	dateEntry.SetPlaceHolder("YYYY-MM-DD")
	timeEntry := widget.NewEntry()
	timeEntry.SetPlaceHolder("HH:MM")
	fillEntries := func(t time.Time) {
		filling = true
		dateEntry.SetText(t.In(loc).Format(dateLayout))
		timeEntry.SetText(t.In(loc).Format(timeLayout))
		filling = false
	}
	fillEntries(now)
	status := widget.NewLabel("Showing the sky now. Times are UK local time.")

	apply := func() {
		t, err := timeinput.Parse(dateEntry.Text, timeEntry.Text, loc)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		live = false
		sky.SetTime(t)
		status.SetText("Showing " + t.Format("Mon 2 Jan 2006, 15:04 MST") + ". Press Now to follow the clock.")
	}
	showNow := func() {
		live = true
		t := time.Now()
		fillEntries(t)
		sky.SetTime(t)
		status.SetText("Showing the sky now. Times are UK local time.")
	}
	edited := func(string) {
		if !filling && live {
			live = false
			status.SetText("Press Show (or Enter) to draw this time.")
		}
	}
	dateEntry.OnChanged = edited
	timeEntry.OnChanged = edited
	dateEntry.OnSubmitted = func(string) { apply() }
	timeEntry.OnSubmitted = func(string) { apply() }

	gridCheck := widget.NewCheck("Altitude and azimuth grid", sky.SetGrid)
	gridCheck.SetChecked(true)

	controls := container.NewVBox(
		container.NewBorder(nil, nil,
			widget.NewLabel("Date"), nil, dateEntry),
		container.NewBorder(nil, nil,
			widget.NewLabel("Time"), nil, timeEntry),
		container.NewGridWithColumns(2,
			widget.NewButton("Show", apply),
			widget.NewButton("Now", showNow)),
		gridCheck,
		status,
	)
	w.SetContent(container.NewBorder(nil, controls, nil, nil, sky))
	w.Resize(fyne.NewSize(1100, 860))

	go func() {
		for range time.Tick(30 * time.Second) {
			t := time.Now()
			fyne.Do(func() {
				if live {
					fillEntries(t)
					sky.SetTime(t)
				}
			})
		}
	}()

	w.ShowAndRun()
}
