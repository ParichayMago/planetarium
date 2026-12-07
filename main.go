// Command planetarium shows the sky from a chosen place at a chosen time.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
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
	"planetarium/internal/plan"
	"planetarium/internal/settings"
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

//go:embed data/messier.json
var messierData string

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

// exportPath is where a PDF called name goes: the Documents folder if
// there is one, otherwise the home folder.
func exportPath(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Documents")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		dir = home
	}
	return filepath.Join(dir, name), nil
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

	messier, err := catalog.ParseMessier(strings.NewReader(messierData))
	if err != nil {
		log.Fatalf("reading Messier catalogue: %v", err)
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

	// How the finder controls were left: the turn of the view, the field
	// circles and the magnitude limit. As with places, the program still works
	// if they can't be kept.
	settingsPath, settingsPathErr := settings.DefaultPath()
	saved := settings.Defaults()
	if settingsPathErr == nil {
		var warning string
		saved, warning = settings.Load(settingsPath)
		if warning != "" {
			loadWarning = strings.TrimSpace(loadWarning + " " + warning)
		}
	} else {
		loadWarning = strings.TrimSpace(loadWarning + " " + settingsPathErr.Error() + ". Finder settings won't be remembered.")
	}
	// The observing plan made last time: the targets on tonight's list, the
	// window and the place it was made for. The place comes back only with a
	// list; without one the program opens on Hexham as always.
	planPath, planPathErr := plan.DefaultPath()
	savedPlan := plan.Plan{}
	if planPathErr == nil {
		var warning string
		savedPlan, warning = plan.Load(planPath)
		if warning != "" {
			loadWarning = strings.TrimSpace(loadWarning + " " + warning)
		}
	} else {
		loadWarning = strings.TrimSpace(loadWarning + " " + planPathErr.Error() + ". Your observing list won't be remembered.")
	}
	here := startPlaces[0]
	for _, p := range places {
		if strings.EqualFold(p.Name, here.Name) {
			here = p // opens on Hexham, as last saved
		}
	}
	if len(savedPlan.Targets) > 0 && savedPlan.Place != "" {
		for _, p := range places {
			if strings.EqualFold(p.Name, savedPlan.Place) {
				here = p
			}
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
	sky.SetMessier(messier)
	sky.ApplySettings(saved)
	if missing := sky.ApplyPlan(savedPlan); missing > 0 {
		loadWarning = strings.TrimSpace(fmt.Sprintf("%s %d target(s) in your saved observing list aren't in the catalogues and were left out.", loadWarning, missing))
	}
	index := find.NewIndex(stars, names)
	index.SetMessier(messier)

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
	var refreshNight, refreshTonight func()
	// savePlan keeps the list, the window and the place for the next run.
	currentPlace := here.Name
	savePlan := func() {
		if planPathErr != nil {
			return
		}
		p := sky.Plan()
		p.Place = currentPlace
		if err := plan.Save(planPath, p); err != nil {
			status.SetText(status.Text + " (Couldn't save your observing list: " + err.Error() + ".)")
		}
	}
	show := func(t time.Time) {
		clk.Set(t)
		sky.SetTime(t)
		refreshNight()
		refreshTonight()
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
		currentPlace = p.Name
		sky.SetPlace(site, placeLabel(p), loc)
		fillTime(sky.Time())
		refreshNight()
		refreshTonight()
		if live {
			status.SetText("Showing the sky now from " + p.Name + ". " + zoneNote())
		} else if clk.Running() {
			status.SetText("Showing " + p.Name + ". " + runStatus())
		} else {
			status.SetText("Showing " + p.Name + " at " + sky.Time().In(loc).Format(captionTime) + ".")
		}
		savePlan()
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
	messierCheck := widget.NewCheck("Messier objects", sky.SetMessierMarks)
	messierCheck.SetChecked(sky.MessierMarks())

	// saveSettings keeps the finder controls for the next run.
	saveSettings := func() {
		if settingsPathErr != nil {
			return
		}
		if err := settings.Save(settingsPath, sky.Settings()); err != nil {
			status.SetText(status.Text + " (Couldn't save your finder settings: " + err.Error() + ".)")
		}
	}

	// The limiting magnitude: stars fainter than it are left out, to match
	// what can be seen through a town's sky. The status line says when it has
	// reached the limit of the catalogue itself.
	limitEntry := widget.NewEntry()
	limitEntry.SetText(strconv.FormatFloat(sky.LimitingMagnitude(), 'f', -1, 64))
	limitEntry.SetPlaceHolder("magnitude")
	limitCheck := widget.NewCheck("Magnitude limit", nil)
	limitCheck.SetChecked(sky.MagnitudeLimitOn()) // before its handler is set, so it only shows what was saved
	applyLimit := func() {
		m, err := skyview.ParseLimitingMagnitude(limitEntry.Text)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		sky.SetLimitingMagnitude(m)
		if limitCheck.Checked {
			status.SetText(sky.MagnitudeLimitNote())
		}
		saveSettings()
	}
	limitCheck.OnChanged = func(on bool) {
		sky.SetMagnitudeLimit(on)
		if on {
			applyLimit()
		} else {
			status.SetText("Showing every star in the catalogue the sky allows.")
			saveSettings()
		}
	}
	limitEntry.OnSubmitted = func(string) {
		if !limitCheck.Checked {
			limitCheck.SetChecked(true) // which applies it
			return
		}
		applyLimit()
	}

	// The field circles: circles of chosen widths in degrees on the sky, at
	// the scale of the sky and sharing a centre, to compare what a finder, an
	// eyepiece or a camera shows. Turning them on, or changing the widths,
	// frames them.
	fieldEntry := widget.NewEntry()
	var widths []string
	for _, d := range sky.FieldDiameters() {
		widths = append(widths, strconv.FormatFloat(d, 'f', -1, 64))
	}
	fieldEntry.SetText(strings.Join(widths, ", "))
	fieldEntry.SetPlaceHolder("degrees, e.g. 5, 1")
	fieldCheck := widget.NewCheck("Field circles", nil)
	fieldCheck.SetChecked(sky.Field()) // before its handler is set, so it only shows what was saved
	applyField := func() {
		degs, err := skyview.ParseFieldDiameters(fieldEntry.Text)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		sky.SetFieldDiameters(degs...)
		if fieldCheck.Checked {
			sky.FrameField()
			var shown []string
			for _, d := range degs {
				shown = append(shown, strconv.FormatFloat(d, 'g', 3, 64)+"°")
			}
			status.SetText(fmt.Sprintf("Field circles of %s, centred on %s and drawn to the scale of the sky.", strings.Join(shown, " and "), sky.FieldCentreName()))
		}
		saveSettings()
	}
	fieldCheck.OnChanged = func(on bool) {
		sky.SetField(on)
		if on {
			applyField()
		} else {
			saveSettings()
		}
	}
	fieldEntry.OnSubmitted = func(string) {
		if !fieldCheck.Checked {
			fieldCheck.SetChecked(true) // which applies it
			return
		}
		applyField()
	}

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

	// Tonight's list: the targets picked with the card's Add to tonight
	// button, each with when it rises and sets and when it is best placed in
	// the night shown, at the place set. Like the night list it is rebuilt only
	// when the night, the place, the zone or the list changes.
	tonightBox := container.NewVBox()
	var tonightKey string
	windowFrom, windowTo := widget.NewEntry(), widget.NewEntry()
	windowFrom.SetPlaceHolder("HH:MM")
	windowTo.SetPlaceHolder("HH:MM")
	var tonightButton *widget.Button
	var tonightPanel *fyne.Container
	tonightLabel := func() string {
		if n := sky.TonightCount(); n > 0 {
			return fmt.Sprintf("Tonight (%d)…", n)
		}
		return "Tonight…"
	}
	refreshTonight = func() {
		if !tonightPanel.Visible() {
			return
		}
		start, _ := night.Window(sky.Time(), loc)
		win, windowed := sky.ObservingWindow()
		key := fmt.Sprintf("%d %v %s %v %v", start.Unix(), site, loc, windowed, win)
		if key == tonightKey {
			return
		}
		tonightKey = key
		list := sky.Tonight()
		const dayFmt = "Mon 2 Jan"
		bold := func(text string) *widget.Label {
			return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		}
		objs := []fyne.CanvasObject{}
		if len(list.Rows) == 0 {
			objs = append(objs, widget.NewLabel("Nothing is on tonight's list yet. Click a star, planet, Messier object or the Moon and press Add to tonight on its card."))
		} else {
			header := "Tonight's list for " + skyview.FormatSite(site) + ": night of " + list.Start.In(loc).Format(dayFmt) +
				" (" + loc.String() + " time), in the order of their best views. "
			if list.Windowed {
				header += "Best views are within your window, " + list.From.In(loc).Format("15:04") + " to " + list.To.In(loc).Format("Mon 15:04") + "."
			} else {
				header += "Best views are between dusk and dawn, " + list.From.In(loc).Format("15:04") + " to " + list.To.In(loc).Format("Mon 15:04") + ": set a window if you won't be out that long."
			}
			headerLabel := widget.NewLabel(header)
			headerLabel.Wrapping = fyne.TextWrapWord // so a long line doesn't widen the window
			objs = append(objs, headerLabel)
		}
		for _, r := range list.Rows {
			r := r
			var best fyne.CanvasObject
			if r.Up {
				best = widget.NewButton("Best "+r.Best, func() {
					sky.SelectTonight(r.ID)
					jumpTo(r.Name+" at its best", r.BestAt)
				})
			} else {
				best = widget.NewLabel(r.Best)
			}
			remove := widget.NewButton("Remove", func() { sky.RemoveTonight(r.ID) })
			text := r.Detail + ". " + r.Moves + "."
			if r.Moon != "" {
				text += "\n" + r.Moon + "."
			}
			detail := widget.NewLabel(text)
			detail.Truncation = fyne.TextTruncateEllipsis
			lines := detail
			objs = append(objs, container.NewBorder(nil, nil, bold(r.Name), container.NewHBox(best, remove), lines))
		}
		tonightBox.Objects = objs
		tonightBox.Refresh()
	}
	if w, ok := sky.ObservingWindow(); ok {
		windowFrom.SetText(w.FromText())
		windowTo.SetText(w.ToText())
	}
	sky.SetOnTonight(func(added bool, name string) {
		tonightKey = ""
		refreshTonight()
		if !tonightPanel.Visible() {
			tonightButton.SetText(tonightLabel())
		}
		if added {
			status.SetText(fmt.Sprintf("Added %s to tonight's list (%d). Press Tonight… to see when each is best.", name, sky.TonightCount()))
		} else {
			status.SetText(fmt.Sprintf("Took %s off tonight's list (%d left).", name, sky.TonightCount()))
		}
		savePlan()
	})
	// The window the observer will be out, as times of day: the best views are
	// looked for in it on whatever night is shown. Left empty it is dusk to dawn.
	applyWindow := func() {
		if strings.TrimSpace(windowFrom.Text) == "" && strings.TrimSpace(windowTo.Text) == "" {
			sky.ClearWindow()
			status.SetText("Best views are looked for between dusk and dawn.")
		} else {
			w, err := skyview.ParseWindow(windowFrom.Text, windowTo.Text)
			if err != nil {
				status.SetText(err.Error())
				return
			}
			sky.SetWindow(w)
			status.SetText("Best views are looked for between " + w.FromText() + " and " + w.ToText() + ", whichever night is shown.")
		}
		tonightKey = ""
		refreshTonight()
		savePlan()
	}
	// Export writes the list as a PDF to print, into the Documents folder (or
	// the home folder if there is none), and opens it in the viewer.
	exportPDF := func() {
		list := sky.Tonight()
		if len(list.Rows) == 0 {
			status.SetText("Nothing is on tonight's list yet, so there is nothing to export.")
			return
		}
		pdf, err := list.PDF(loc)
		if err != nil {
			status.SetText("Couldn't lay out the page: " + err.Error())
			return
		}
		path, err := exportPath(list.PDFName())
		if err != nil {
			status.SetText("Couldn't find a folder to save the PDF in: " + err.Error())
			return
		}
		if err := os.WriteFile(path, pdf, 0o644); err != nil {
			status.SetText("Couldn't save the PDF: " + err.Error())
			return
		}
		if err := a.OpenURL(&url.URL{Scheme: "file", Path: path}); err != nil {
			status.SetText("Saved " + path + ". Open it in a PDF viewer to print it.")
			return
		}
		status.SetText("Saved " + path + " and opened it.")
	}
	windowFrom.OnSubmitted = func(string) { applyWindow() }
	windowTo.OnSubmitted = func(string) { applyWindow() }
	windowRow := container.NewHBox(
		widget.NewLabelWithStyle("Observing window", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		sized(80, windowFrom), widget.NewLabel("to"), sized(80, windowTo),
		widget.NewButton("Set window", applyWindow),
		widget.NewButton("Dusk to dawn", func() {
			windowFrom.SetText("")
			windowTo.SetText("")
			applyWindow()
		}),
		widget.NewLabel("24-hour, e.g. 21:00 to 00:30"),
		widget.NewButton("Export PDF…", exportPDF))
	tonightPanel = container.NewVBox(windowRow, tonightBox)
	tonightPanel.Hide()
	tonightButton = widget.NewButton(tonightLabel(), func() {
		if tonightPanel.Visible() {
			tonightPanel.Hide()
			tonightButton.SetText(tonightLabel())
			return
		}
		tonightPanel.Show()
		tonightButton.SetText("Hide tonight")
		tonightKey = ""
		refreshTonight()
	})

	// Finding things by name: a star's proper name, Bayer letter or Flamsteed
	// number, an HR number, a constellation, a Messier object, a planet, the
	// Sun or the Moon.
	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder("Find a star, constellation or Messier object: Mizar, 61 Cygni, alpha Lyrae, HR 5054, Lyra, M31, Andromeda Galaxy, Saturn, Moon")
	doFind := func() {
		query := strings.TrimSpace(searchEntry.Text)
		if query == "" {
			return
		}
		matches := index.Search(query)
		if len(matches) == 0 {
			status.SetText(fmt.Sprintf("Nothing is called %q. Try a star's name, Bayer letter or Flamsteed number with its constellation, an HR number, a constellation, a Messier object (M31, NGC 224 or its name), a planet, Sun or Moon.", query))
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
	searchRow := container.NewBorder(nil, nil, container.NewHBox(placeButton, nightButton, tonightButton), widget.NewButton("Find", doFind), searchEntry)

	statusRow := container.NewBorder(nil, nil, nil, container.NewHBox(messierCheck, starNameCheck, figureCheck, eclipticCheck, gridCheck), status)
	// A finder without a diagonal shows the sky turned through 180°. Positions
	// and position angles on the sky do not change, only how they are drawn.
	invertCheck := widget.NewCheck("Finder view turned 180°", nil)
	invertCheck.SetChecked(sky.Inverted()) // before its handler is set, so it only shows what was saved
	invertCheck.OnChanged = func(on bool) {
		sky.SetInverted(on)
		if on {
			status.SetText("The view is turned through 180° like an inverting finder: the horizon is at the top and the zenith down. Position angles on the sky are the same; the cards give the direction as drawn.")
		} else {
			status.SetText("The view is the right way up again.")
		}
		saveSettings()
	}

	// The controls that take a number, and the finder's turn, sit in a row of their own.
	numberRow := container.NewHBox(
		limitCheck, sized(70, limitEntry),
		fieldCheck, sized(110, fieldEntry), widget.NewLabel("°"),
		invertCheck)
	controls := container.NewVBox(placePanel, nightBox, tonightPanel, timeRow, searchRow, numberRow, statusRow)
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
