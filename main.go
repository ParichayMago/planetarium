// Command planetarium shows the sky as it is now from a fixed place.
package main

import (
	_ "embed"
	"log"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
	"planetarium/internal/skyview"
)

//go:embed data/bsc5.dat
var bsc5 string

// Hexham, Northumberland. Longitude is negative west.
var hexham = astro.Site{Lat: 54.97, Lon: -2.10}

func main() {
	stars, err := catalog.Parse(strings.NewReader(bsc5))
	if err != nil {
		log.Fatalf("reading star catalogue: %v", err)
	}

	a := app.New()
	w := a.NewWindow("Planetarium")
	label := "Hexham  " + skyview.FormatSite(hexham)
	sky := skyview.New(stars, hexham, label, time.Now())
	w.SetContent(sky)
	w.Resize(fyne.NewSize(860, 860))

	go func() {
		for range time.Tick(30 * time.Second) {
			now := time.Now()
			fyne.Do(func() { sky.SetTime(now) })
		}
	}()

	w.ShowAndRun()
}
