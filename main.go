// Command planetarium shows the sky from a chosen place at a chosen time.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
	"planetarium/internal/clock"
	"planetarium/internal/find"
	"planetarium/internal/night"
	"planetarium/internal/place"
	"planetarium/internal/skyview"
	"planetarium/internal/timeinput"
)

//go:embed data/bsc5.dat
var bsc5 string

//go:embed data/starnames.json
var starNames string

//go:embed data/constellations.lines.json
var constellationLines string

//go:embed data/constellations.json
var constellationNames string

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

// speedPresets are the speeds offered in the drop-down, in seconds of sky
// time per second of real time.
var speedPresets = []struct {
	label string
	speed float64
}{
	{"Real time", 1},
	{"10×", 10},
	{"1 minute a second", 60},
	{"10 minutes a second", 600},
	{"1 hour a second", 3600},
	{"1 day a second", 86400},
}

const defaultSpeed = 600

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

	proper, err := catalog.ParseStarNames(strings.NewReader(starNames))
	if err != nil {
		log.Fatalf("reading star names: %v", err)
	}
	catalog.AttachNames(stars, proper)

	figures, err := catalog.ParseFigures(strings.NewReader(constellationLines))
	if err != nil {
		log.Fatalf("reading constellation lines: %v", err)
	}
	names, err := catalog.ParseConstellationNames(strings.NewReader(constellationNames))
	if err != nil {
		log.Fatalf("reading constellation names: %v", err)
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
	site := astro.Site{Lat: here.Lat, Lon: here.Lon}
	sky := skyview.New(stars, site, placeLabel(here), loc, now)
	sky.SetConstellations(figures, names)
	index := find.NewIndex(stars, names)

	// These are only touched on the UI thread. live means the sky follows the
	// clock. Typing in a time field stops that so the ticker can't overwrite
	// what is being typed; filling is set while the program writes the fields.
	// clk holds the moment shown and moves it when the user runs time.
	live := true
	clk := clock.New(now)
	filling := false
	places = append([]place.Place(nil), places...)

	status := widget.NewLabel("")

	// show draws t and keeps the clock at the same moment.
	var refreshNight func()
	show := func(t time.Time) {
		clk.Set(t)
		sky.SetTime(t)
		refreshNight()
	}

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

	var refreshRun func()
	stopRun := func() {
		clk.Stop()
		refreshRun()
	}
	runStatus := func() string {
		dir := "forwards"
		if clk.Rate() < 0 {
			dir = "backwards"
		}
		return "Running " + dir + " at " + clock.FormatSpeed(math.Abs(clk.Rate())) + " real time. Press Stop to hold the sky still."
	}

	applyTime := func() {
		t, err := timeinput.Parse(dateEntry.Text, timeEntry.Text, loc)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		live = false
		stopRun()
		show(t)
		status.SetText("Showing " + t.Format(captionTime) + ". Press Now to follow the clock.")
	}
	showNow := func() {
		live = true
		stopRun()
		t := time.Now()
		fillTime(t)
		show(t)
		status.SetText("Showing the sky now. " + zoneNote())
	}
	edited := func(string) {
		if !filling && (live || clk.Running()) {
			live = false
			stopRun()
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
		site = astro.Site{Lat: p.Lat, Lon: p.Lon}
		sky.SetPlace(site, placeLabel(p), loc)
		fillTime(sky.Time())
		refreshNight()
		if live {
			status.SetText("Showing the sky now from " + p.Name + ". " + zoneNote())
		} else if clk.Running() {
			status.SetText("Showing " + p.Name + ". " + runStatus())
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

	// Running time. The speed is how many times faster than real time the sky
	// moves; Play and Reverse choose the direction.
	speedEntry := widget.NewEntry()
	speedEntry.SetText(strconv.Itoa(defaultSpeed))
	speedEntry.SetPlaceHolder("times real time")
	presetLabels := make([]string, len(speedPresets))
	for i, p := range speedPresets {
		presetLabels[i] = p.label
	}
	playButton := widget.NewButtonWithIcon("", theme.MediaPlayIcon(), nil)
	reverseButton := widget.NewButtonWithIcon("", theme.MediaFastRewindIcon(), nil)
	stopButton := widget.NewButtonWithIcon("", theme.MediaStopIcon(), nil)
	refreshRun = func() {
		playButton.Importance, reverseButton.Importance = widget.MediumImportance, widget.MediumImportance
		if clk.Running() {
			if clk.Rate() > 0 {
				playButton.Importance = widget.HighImportance
			} else {
				reverseButton.Importance = widget.HighImportance
			}
		}
		playButton.Refresh()
		reverseButton.Refresh()
	}
	run := func(reverse bool) {
		speed, err := clock.ParseSpeed(speedEntry.Text)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		live = false
		clk.Set(sky.Time())
		clk.Run(speed, reverse, time.Now())
		refreshRun()
		status.SetText(runStatus())
	}
	playButton.OnTapped = func() { run(false) }
	reverseButton.OnTapped = func() { run(true) }
	stopButton.OnTapped = func() {
		if !clk.Running() {
			return
		}
		stopRun()
		status.SetText("Stopped at " + sky.Time().In(loc).Format(captionTime) + ".")
	}
	// Changing the speed while time is running takes effect at once, in the
	// same direction.
	retime := func() {
		if clk.Running() {
			run(clk.Rate() < 0)
		}
	}
	speedEntry.OnSubmitted = func(string) { retime() }
	presetPicker := widget.NewSelect(presetLabels, func(label string) {
		for _, p := range speedPresets {
			if p.label == label {
				speedEntry.SetText(strconv.FormatFloat(p.speed, 'f', -1, 64))
				retime()
				return
			}
		}
	})
	presetPicker.PlaceHolder = "Speeds"

	// nudge moves the sky on by a minute, an hour or a day, and carries on
	// running if it was.
	nudge := func(step clock.Step, n int) {
		live = false
		clk.Set(sky.Time())
		clk.Nudge(step, n, loc)
		t := clk.Time()
		fillTime(t)
		show(t)
		if clk.Running() {
			status.SetText(runStatus())
		} else {
			status.SetText("Showing " + t.Format(captionTime) + ". Press Now to follow the clock.")
		}
	}
	nudgeButton := func(label string, step clock.Step, n int) fyne.CanvasObject {
		return widget.NewButton(label, func() { nudge(step, n) })
	}

	gridCheck := widget.NewCheck("Altitude and azimuth grid", sky.SetGrid)
	gridCheck.SetChecked(true)
	figureCheck := widget.NewCheck("Constellations", sky.SetFigures)
	figureCheck.SetChecked(sky.Figures())
	starNameCheck := widget.NewCheck("Star names", sky.SetStarNames)
	starNameCheck.SetChecked(sky.StarNames())
	eclipticCheck := widget.NewCheck("Ecliptic", sky.SetEcliptic)
	eclipticCheck.SetChecked(sky.Ecliptic())

	// Time controls fill one row. The place fields stay hidden until asked
	// for, and the status line shares a row with the grid, ecliptic, constellation and star name switches, so the sky
	// gets nearly all of the window.
	placeRow := container.NewGridWithColumns(4,
		labelled("Name", nameEntry),
		labelled("Latitude", latEntry),
		labelled("Longitude", lonEntry),
		labelled("Time zone", zoneEntry),
	)
	placePanel := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("Place"), widget.NewButton("Go to place", setPlace), picker),
		placeRow,
	)
	placePanel.Hide()
	var placeButton *widget.Button
	placeButton = widget.NewButton("Place…", func() {
		if placePanel.Visible() {
			placePanel.Hide()
			placeButton.SetText("Place…")
		} else {
			placePanel.Show()
			placeButton.SetText("Hide place")
		}
	})
	sized := func(w float32, e *widget.Entry) fyne.CanvasObject {
		return container.NewGridWrap(fyne.NewSize(w, e.MinSize().Height), e)
	}
	timeRow := container.NewHBox(
		sized(120, dateEntry), sized(80, timeEntry),
		widget.NewButton("Show", applyTime),
		widget.NewButton("Now", showNow),
		reverseButton, stopButton, playButton,
		widget.NewLabel("Speed ×"), sized(90, speedEntry), presetPicker,
		nudgeButton("−1d", clock.Day, -1),
		nudgeButton("−1h", clock.Hour, -1),
		nudgeButton("−1m", clock.Minute, -1),
		nudgeButton("+1m", clock.Minute, 1),
		nudgeButton("+1h", clock.Hour, 1),
		nudgeButton("+1d", clock.Day, 1))
	status.Truncation = fyne.TextTruncateEllipsis

	// The night's times, for the night the sky is showing: buttons that take
	// the sky to that moment. They are rebuilt only when the night, the place
	// or the zone changes.
	nightBox := container.NewVBox()
	nightBox.Hide()
	var nightKey string
	var nightButton *widget.Button
	jumpTo := func(name string, t time.Time) {
		live = false
		stopRun()
		fillTime(t)
		show(t)
		status.SetText(name + ": showing " + t.In(loc).Format(captionTime) + ". Press Now to follow the clock.")
	}
	refreshNight = func() {
		if !nightBox.Visible() {
			return
		}
		start, _ := night.Window(sky.Time(), loc)
		key := fmt.Sprintf("%d %v %s", start.Unix(), site, loc)
		if key == nightKey {
			return
		}
		nightKey = key
		n := night.Compute(sky.Time(), site, loc)
		const dayFmt = "Mon 2 Jan"
		buttons := func(events []night.Event, withDay bool) fyne.CanvasObject {
			row := container.NewHBox()
			for _, e := range events {
				label := e.Name + " " + e.Time.In(loc).Format("15:04")
				if ey, em, ed := e.Time.In(loc).Date(); withDay && (ey != start.Year() || em != start.Month() || ed != start.Day()) {
					label = e.Name + " " + e.Time.In(loc).Format("Mon 15:04")
				}
				e := e
				row.Add(widget.NewButton(label, func() { jumpTo(e.Name, e.Time) }))
			}
			return row
		}
		row := func(name string, events []night.Event, withDay bool) fyne.CanvasObject {
			if len(events) == 0 {
				return container.NewHBox(widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), widget.NewLabel("none"))
			}
			return container.NewBorder(nil, nil, widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), nil, buttons(events, withDay))
		}
		objs := []fyne.CanvasObject{
			widget.NewLabel("Night of " + n.Start.In(loc).Format(dayFmt) + " to " + n.End.In(loc).Format(dayFmt) +
				" (" + loc.String() + " time). Sunset, sunrise, moonrise and moonset are when the upper edge meets the horizon."),
			row("Evening", n.Evening, false),
			row("Morning", n.Morning, false),
			row("Moon", n.Moon, true),
		}
		for _, note := range n.Notes {
			objs = append(objs, widget.NewLabel(note))
		}
		nightBox.Objects = objs
		nightBox.Refresh()
	}
	// Clicking the best view on a card takes the clock there and stops it,
	// with the same thing still selected.
	sky.SetOnJump(jumpTo)
	nightButton = widget.NewButton("Night…", func() {
		if nightBox.Visible() {
			nightBox.Hide()
			nightButton.SetText("Night…")
			return
		}
		nightBox.Show()
		nightButton.SetText("Hide night")
		nightKey = ""
		refreshNight()
	})

	// Finding things by name: a star's proper name, Bayer letter or Flamsteed
	// number, an HR number, a constellation, a planet, the Sun or the Moon.
	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder("Find a star or constellation: Mizar, 61 Cygni, alpha Lyrae, HR 5054, Lyra, Saturn, Moon")
	doFind := func() {
		query := strings.TrimSpace(searchEntry.Text)
		if query == "" {
			return
		}
		matches := index.Search(query)
		if len(matches) == 0 {
			status.SetText(fmt.Sprintf("Nothing is called %q. Try a star's name, Bayer letter or Flamsteed number with its constellation, an HR number, a constellation, a planet, Sun or Moon.", query))
			return
		}
		found, ok := sky.Reveal(matches[0])
		if !ok {
			status.SetText(fmt.Sprintf("Couldn't show %s.", matches[0].Label))
			return
		}
		msg := found.Describe(sky.Time().In(loc).Format(captionTime))
		if len(matches) > 1 {
			var others []string
			for _, m := range matches[1:min(len(matches), 4)] {
				others = append(others, m.Label)
			}
			msg += " Also matches: " + strings.Join(others, ", ")
			if len(matches) > 4 {
				msg += fmt.Sprintf(" and %d more", len(matches)-4)
			}
			msg += "."
		}
		status.SetText(msg)
	}
	searchEntry.OnSubmitted = func(string) { doFind() }
	searchRow := container.NewBorder(nil, nil, container.NewHBox(placeButton, nightButton), widget.NewButton("Find", doFind), searchEntry)

	statusRow := container.NewBorder(nil, nil, nil, container.NewHBox(starNameCheck, figureCheck, eclipticCheck, gridCheck), status)
	controls := container.NewVBox(placePanel, nightBox, timeRow, searchRow, statusRow)
	w.SetContent(container.NewBorder(nil, controls, nil, nil, sky))
	w.Resize(fyne.NewSize(1100, 900))

	go func() {
		for range time.Tick(30 * time.Second) {
			t := time.Now()
			fyne.Do(func() {
				if live {
					fillTime(t)
					show(t)
				}
			})
		}
	}()

	// Running time redraws about ten times a second, moving by the real time
	// that has passed so the speed holds however long a redraw takes.
	go func() {
		for range time.Tick(100 * time.Millisecond) {
			t := time.Now()
			fyne.DoAndWait(func() {
				if clk.Running() {
					m := clk.Advance(t)
					fillTime(m)
					show(m)
				}
			})
		}
	}()

	w.ShowAndRun()
}
