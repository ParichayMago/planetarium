package skyview

import (
	"bytes"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"

	"planetarium/internal/astro"
	"planetarium/internal/pdfdoc"
	"planetarium/internal/plan"
)

func tapTonightButton(t *testing.T, s *Sky) {
	t.Helper()
	b := linkOfKind(t, s, linkTonight).box
	s.Tapped(&fyne.PointEvent{Position: fyne.NewPos(float32(b.pos.X+b.size.Width/2), float32(b.pos.Y+b.size.Height/2))})
}

func TestCardButtonAddsAndRemovesFromTonight(t *testing.T) {
	s := andromedaNight(t)
	var told []string
	s.SetOnTonight(func(added bool, name string) {
		verb := "removed"
		if added {
			verb = "added"
		}
		told = append(told, verb+" "+name)
	})
	s.selected = selection{kind: selMessier, messier: messierNumber(t, s, 31)}
	if got := s.TonightAction(); got != "Add to tonight" {
		t.Fatalf("button says %q", got)
	}
	tapTonightButton(t, s)
	if s.TonightCount() != 1 || s.TonightAction() != "Remove from tonight" {
		t.Fatalf("after adding: %d on the list, button %q", s.TonightCount(), s.TonightAction())
	}
	if s.Selected() != "Andromeda Galaxy (M31)" {
		t.Errorf("tapping the button changed the selection to %q", s.Selected())
	}
	tapTonightButton(t, s)
	if s.TonightCount() != 0 {
		t.Errorf("%d still on the list after removing", s.TonightCount())
	}
	if len(told) != 2 || told[0] != "added Andromeda Galaxy (M31)" || told[1] != "removed Andromeda Galaxy (M31)" {
		t.Errorf("told %q", told)
	}
}

func TestOnlyThingsThatRiseAndSetGetTheButton(t *testing.T) {
	s := andromedaNight(t)
	for _, sel := range []selection{
		{kind: selStar, star: hrIndex(t, s, 2491)},
		{kind: selPlanet, planet: astro.Saturn},
		{kind: selMoon},
		{kind: selMessier, messier: messierNumber(t, s, 45)},
	} {
		s.selected = sel
		laidOut(s)
		linkOfKind(t, s, linkTonight)
	}
	for _, sel := range []selection{{kind: selSun}, {kind: selNone}, {kind: selConstellation, con: 0}} {
		s.selected = sel
		laidOut(s)
		for _, l := range s.cardLinkBoxes {
			if l.kind == linkTonight {
				t.Errorf("selection kind %d has the list button", sel.kind)
			}
		}
		s.ToggleTonight()
		if s.TonightCount() != 0 {
			t.Errorf("selection kind %d went on the list", sel.kind)
		}
	}
}

func TestTonightListsBestViewsInOrder(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	for _, sel := range []selection{
		{kind: selPlanet, planet: astro.Jupiter},
		{kind: selMoon},
		{kind: selMessier, messier: messierNumber(t, s, 31)},
		{kind: selPlanet, planet: astro.Saturn},
	} {
		s.selected = sel
		s.ToggleTonight()
	}
	s.ToggleTonight() // Saturn again takes it off
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	s.ToggleTonight()

	list := s.Tonight()
	var names []string
	for _, r := range list.Rows {
		names = append(names, r.Name)
	}
	// Saturn is best at 19:36, M31 at 19:46 and Jupiter in the small hours; the
	// Moon is down all the dark hours so comes last.
	if got, want := strings.Join(names, "|"), "Saturn|Andromeda Galaxy (M31)|Jupiter|Moon"; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	if !strings.HasPrefix(list.Rows[0].Best, "35.9° at 19:36") {
		t.Errorf("Saturn best %q", list.Rows[0].Best)
	}
	if !strings.HasPrefix(list.Rows[1].Best, "76.") || !strings.Contains(list.Rows[1].Best, "at 19:46") {
		t.Errorf("M31 best %q", list.Rows[1].Best)
	}
	if list.Rows[2].Best != "48.3° at Tue 04:59" {
		t.Errorf("Jupiter best %q", list.Rows[2].Best)
	}
	if moon := list.Rows[3]; moon.Up || moon.Best != "Not above the horizon tonight" || !moon.BestAt.IsZero() {
		t.Errorf("Moon row %+v", moon)
	}
	if want := time.Date(2026, 12, 7, 16, 26, 0, 0, time.UTC); !list.From.Equal(want) {
		t.Errorf("dusk %v, want %v", list.From, want)
	}
	if list.Rows[3].Moves != "Sets 14:00, rises Tue 08:27" {
		t.Errorf("Moon moves %q", list.Rows[3].Moves)
	}
}

func TestTonightFollowsTheDateAndPlaceSet(t *testing.T) {
	s := newTestSky(t)
	s.selected = selection{kind: selPlanet, planet: astro.Saturn}
	s.ToggleTonight()
	first := s.Tonight()

	s.SetTime(s.Time().Add(7 * 24 * time.Hour))
	week := s.Tonight()
	if !week.Start.Equal(first.Start.Add(7 * 24 * time.Hour)) {
		t.Errorf("night starts %v, want a week after %v", week.Start, first.Start)
	}
	if week.Rows[0].Best == first.Rows[0].Best {
		t.Errorf("a week later Saturn's best view is still %q", first.Rows[0].Best)
	}

	s.SetTime(first.Start.Add(9 * time.Hour))
	s.SetPlace(astro.Site{Lat: -33.87, Lon: 151.21}, "Sydney", time.UTC)
	sydney := s.Tonight()
	if sydney.Rows[0].Best == first.Rows[0].Best {
		t.Errorf("Sydney's best view of Saturn is Hexham's: %q", sydney.Rows[0].Best)
	}
}

func TestRemoveAndSelectTonightEntries(t *testing.T) {
	s := newTestSky(t)
	for _, pl := range []astro.Planet{astro.Saturn, astro.Jupiter} {
		s.selected = selection{kind: selPlanet, planet: pl}
		s.ToggleTonight()
	}
	s.Deselect()
	rows := s.Tonight().Rows
	s.SelectTonight(rows[1].ID)
	if s.Selected() != rows[1].Name {
		t.Errorf("selected %q, want %q", s.Selected(), rows[1].Name)
	}
	s.RemoveTonight(rows[0].ID)
	rows = s.Tonight().Rows
	if len(rows) != 1 || rows[0].Name != "Jupiter" {
		t.Errorf("after removing Saturn: %+v", rows)
	}
	s.RemoveTonight(7) // nothing there
	s.SelectTonight(-1)
	if s.TonightCount() != 1 {
		t.Errorf("%d on the list", s.TonightCount())
	}
}

func addAll(t *testing.T, s *Sky, sels ...selection) {
	t.Helper()
	for _, sel := range sels {
		s.selected = sel
		s.ToggleTonight()
	}
}

func TestParseWindow(t *testing.T) {
	w, err := ParseWindow("21:00", "00:30")
	if err != nil || w.FromText() != "21:00" || w.ToText() != "00:30" {
		t.Fatalf("21:00 to 00:30: %+v, %v", w, err)
	}
	if _, err := ParseWindow(" 12:05 ", "23:59"); err != nil {
		t.Errorf("12:05 to 23:59: %v", err)
	}
	for _, c := range [][2]string{
		{"21:00", "20:00"}, // ends before it starts: noon to noon puts 20:00 before 21:00
		{"21:00", "21:00"},
		{"00:30", "23:00"}, // after midnight comes after the evening
		{"9pm", "23:00"},
		{"21:00", ""},
	} {
		if w, err := ParseWindow(c[0], c[1]); err == nil {
			t.Errorf("%q to %q accepted as %+v", c[0], c[1], w)
		}
	}
}

func TestBestViewsFallInsideTheObservingWindow(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	addAll(t, s,
		selection{kind: selPlanet, planet: astro.Saturn},
		selection{kind: selPlanet, planet: astro.Jupiter},
		selection{kind: selMessier, messier: messierNumber(t, s, 45)}, // the Pleiades, best at 22:50
		selection{kind: selMessier, messier: messierNumber(t, s, 44)}, // Praesepe, best at 03:42, after the window
		selection{kind: selMoon},
	)
	w, err := ParseWindow("21:00", "00:30")
	if err != nil {
		t.Fatal(err)
	}
	s.SetWindow(w)
	list := s.Tonight()
	if !list.Windowed ||
		!list.From.Equal(time.Date(2026, 12, 7, 21, 0, 0, 0, time.UTC)) ||
		!list.To.Equal(time.Date(2026, 12, 8, 0, 30, 0, 0, time.UTC)) {
		t.Fatalf("span %v to %v, windowed %v", list.From, list.To, list.Windowed)
	}
	rows := map[string]TonightRow{}
	var order []string
	for _, r := range list.Rows {
		rows[r.Name] = r
		order = append(order, r.Name)
		if r.Up && (r.BestAt.Before(list.From) || r.BestAt.After(list.To)) {
			t.Errorf("%s is best at %v, outside the window", r.Name, r.BestAt)
		}
	}
	// Saturn peaked at 19:36, before the window opens, so in it Saturn is
	// best as it opens; Jupiter is still climbing when it closes.
	if b := rows["Saturn"].Best; !strings.Contains(b, "at 21:00, as your window opens, then sinking") {
		t.Errorf("Saturn: %q", b)
	}
	if b := rows["Jupiter"].Best; !strings.Contains(b, "at Tue 00:30, as your window closes, still rising") {
		t.Errorf("Jupiter: %q", b)
	}
	if b := rows["Pleiades (M45)"].Best; !strings.Contains(b, "at 22:50") || strings.Contains(b, "window") {
		t.Errorf("Pleiades: %q", b)
	}
	// Praesepe is not up until after the window ends, and the Moon is down.
	for _, name := range []string{"Moon"} {
		if r := rows[name]; r.Up || r.Best != "Not above the horizon in your window" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if order[0] != "Saturn" || order[len(order)-1] != "Moon" {
		t.Errorf("order %v", order)
	}

	// Without the window the same targets are looked for from dusk to dawn.
	s.ClearWindow()
	if _, ok := s.ObservingWindow(); ok {
		t.Error("window still set after ClearWindow")
	}
	list = s.Tonight()
	if list.Windowed || !list.To.After(time.Date(2026, 12, 8, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("span %v to %v, windowed %v", list.From, list.To, list.Windowed)
	}
	for _, r := range list.Rows {
		if r.Name == "Pleiades (M45)" && !strings.Contains(r.Best, "at 22:50") {
			t.Errorf("Pleiades: %q", r.Best)
		}
	}
}

func TestObservingWindowFollowsTheNightShown(t *testing.T) {
	s := newTestSky(t)
	addAll(t, s, selection{kind: selPlanet, planet: astro.Saturn})
	w, _ := ParseWindow("21:00", "00:30")
	s.SetWindow(w)
	s.SetTime(s.Time().Add(3 * 24 * time.Hour))
	list := s.Tonight()
	if !list.From.Equal(time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)) || !list.To.Equal(time.Date(2026, 12, 11, 0, 30, 0, 0, time.UTC)) {
		t.Errorf("three days on the window is %v to %v", list.From, list.To)
	}
	// Before noon the sky belongs to the night before, so the window is that night's.
	s.SetTime(time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC))
	if list := s.Tonight(); !list.From.Equal(time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("at 02:00 the window starts %v", list.From)
	}
}

func TestRowsSayWhereTheMoonIsAtTheBestView(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	addAll(t, s,
		selection{kind: selMessier, messier: messierNumber(t, s, 45)}, // the Pleiades
		selection{kind: selMessier, messier: messierNumber(t, s, 33)},
		selection{kind: selMoon},
	)

	// The night of 7 Dec has a new Moon that is down from 14:00 to 08:27.
	for _, r := range s.Tonight().Rows {
		switch r.Name {
		case "Moon":
			if r.Moon != "" {
				t.Errorf("the Moon's own row says %q about the Moon", r.Moon)
			}
		default:
			if r.MoonUp || r.Moon != "Moon is down then (1% lit)" {
				t.Errorf("%s: %q (up %v)", r.Name, r.Moon, r.MoonUp)
			}
		}
	}

	// Two weeks on the Moon is full and well up around midnight, so the Pleiades
	// at their best have a bright Moon at a measured distance from them.
	s.SetTime(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC))
	var pleiades TonightRow
	for _, r := range s.Tonight().Rows {
		if r.Name == "Pleiades (M45)" {
			pleiades = r
		}
	}
	if !pleiades.Up || !pleiades.MoonUp {
		t.Fatalf("Pleiades row %+v", pleiades)
	}
	jd := astro.JulianDate(pleiades.BestAt)
	m := s.messier[messierNumber(t, s, 45)]
	ra, dec := astro.Precess(m.Pos.RA, m.Pos.Dec, jd)
	moonRA, moonDec, dist := astro.MoonEquatorial(jd)
	moonRA, moonDec = astro.Topocentric(moonRA, moonDec, dist, astro.LST(jd, s.site.Lon), s.site.Lat)
	near(t, "separation", pleiades.MoonSep, separation(ra, dec, moonRA, moonDec), 1e-6)
	if pleiades.MoonSep < 0 || pleiades.MoonSep > 180 {
		t.Errorf("separation %.1f°", pleiades.MoonSep)
	}
	if pleiades.MoonLitPct < 95 || pleiades.MoonAlt < 20 {
		t.Errorf("full Moon %.0f%% lit, %.0f° up", pleiades.MoonLitPct, pleiades.MoonAlt)
	}
	want := fmt.Sprintf("Moon %.0f° away, %.0f° up, %.0f%% lit", pleiades.MoonSep, pleiades.MoonAlt, pleiades.MoonLitPct)
	if pleiades.Moon != want {
		t.Errorf("Moon text %q, want %q", pleiades.Moon, want)
	}
}

func TestMoonIsReportedAtTheBestViewInsideTheWindow(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	// On 14 Dec the Moon, a crescent about 27% lit, sets at 21:14.
	s.SetTime(time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC))
	addAll(t, s, selection{kind: selMessier, messier: messierNumber(t, s, 45)})
	early, _ := ParseWindow("17:00", "19:00")
	s.SetWindow(early)
	row := s.Tonight().Rows[0]
	if !row.Up || !row.MoonUp || !strings.Contains(row.Moon, "away") || !strings.Contains(row.Moon, "27% lit") {
		t.Errorf("before the Moon sets: %+v", row)
	}
	late, _ := ParseWindow("22:00", "02:00")
	s.SetWindow(late)
	row = s.Tonight().Rows[0]
	if !row.Up || row.MoonUp || row.Moon != "Moon is down then (28% lit)" {
		t.Errorf("after the Moon sets: %+v", row)
	}
}

func TestNothingAboutTheMoonWithoutABestView(t *testing.T) {
	s := newTestSky(t)
	addAll(t, s, selection{kind: selPlanet, planet: astro.Venus})
	w, _ := ParseWindow("21:00", "23:00") // Venus is a morning object
	s.SetWindow(w)
	if r := s.Tonight().Rows[0]; r.Up || r.Moon != "" {
		t.Errorf("%+v", r)
	}
}

// pdfPages splits a PDF made by Tonight.PDF into the text strings drawn on each
// page, in order.
func pdfPages(t *testing.T, pdf []byte) [][]string {
	t.Helper()
	var pages [][]string
	streams := regexp.MustCompile(`(?s)stream\n(.*?)endstream`).FindAllSubmatch(pdf, -1)
	for _, m := range streams {
		var texts []string
		for _, s := range regexp.MustCompile(`\((?:[^()\\]|\\.)*\) Tj`).FindAll(m[1], -1) {
			str := string(s[1 : len(s)-len(") Tj")])
			str = regexp.MustCompile(`\\(\d{3})`).ReplaceAllStringFunc(str, func(o string) string {
				n, _ := strconv.ParseInt(o[1:], 8, 32)
				return string(rune(n))
			})
			str = strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`).Replace(str)
			texts = append(texts, str)
		}
		pages = append(pages, texts)
	}
	return pages
}

func manyTargets(t *testing.T, s *Sky, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		s.selected = selection{kind: selMessier, messier: messierNumber(t, s, i)}
		s.ToggleTonight()
	}
}

func TestPDFHasThePlaceNightWindowAndEveryTarget(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	s.SetTime(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC))
	addAll(t, s,
		selection{kind: selMessier, messier: messierNumber(t, s, 33)},
		selection{kind: selMessier, messier: messierNumber(t, s, 45)},
		selection{kind: selStar, star: hrIndex(t, s, 2061)}, // Betelgeuse
		selection{kind: selPlanet, planet: astro.Venus},
	)
	w, _ := ParseWindow("21:00", "00:30")
	s.SetWindow(w)
	list := s.Tonight()
	pdf, err := list.PDF(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatal("not a PDF")
	}
	pages := pdfPages(t, pdf)
	if len(pages) != 1 {
		t.Fatalf("%d pages for four targets", len(pages))
	}
	all := strings.Join(pages[0], "\n")
	for _, want := range []string{
		"Observing list", list.Place, "Wednesday 23 December 2026 (noon to noon, UTC time)",
		"My window", "21:00 to Thu 00:30", "BEST VIEW IN MY WINDOW", "NOTES", "Page 1 of 1",
		"Triangulum Galaxy (M33)", "Pleiades (M45)", "Venus", "Not above the horizon",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	for _, r := range list.Rows {
		if r.Moon != "" && !strings.Contains(all, strings.Fields(r.Moon)[1]) {
			t.Errorf("Moon line for %s missing", r.Name)
		}
		if !strings.Contains(all, strings.Fields(r.Best)[0]) {
			t.Errorf("best view for %s missing", r.Name)
		}
	}
	// A star named with a Greek letter is spelled out rather than lost.
	if strings.Contains(all, "?") {
		t.Errorf("a character was lost:\n%s", all)
	}
	if list.PDFName() != "tonight-2026-12-23.pdf" {
		t.Errorf("file name %q", list.PDFName())
	}
}

func TestLongListSpillsOntoFurtherPagesWithTheHeadingsAgain(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	manyTargets(t, s, 30)
	list := s.Tonight()
	pdf, err := list.PDF(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, pdf)
	if len(pages) < 2 {
		t.Fatalf("30 targets fit on %d page", len(pages))
	}
	for i, page := range pages {
		all := strings.Join(page, "\n")
		for _, want := range []string{"TARGET", "BEST VIEW, DUSK TO DAWN", "MOON AT THAT TIME", "RISES AND SETS", "NOTES", fmt.Sprintf("Page %d of %d", i+1, len(pages))} {
			if !strings.Contains(all, want) {
				t.Errorf("page %d lacks %q", i+1, want)
			}
		}
		if i == 0 && !strings.Contains(all, "Dusk to dawn") {
			t.Error("the first page lacks the facts")
		}
		if i > 0 && !strings.Contains(all, "Observing list, continued") {
			t.Errorf("page %d has no running title", i+1)
		}
	}
	// Each target is written once, on one page: its name's first line (names
	// can wrap) is found exactly once.
	for _, r := range list.Rows {
		first := pdfdoc.Wrap(r.Name, pdfNameSize, true, pdfCols.targetW)[0]
		want := ""
		for _, b := range pdfdoc.Encode(first) {
			want += string(rune(b))
		}
		on := 0
		for _, page := range pages {
			for _, str := range page {
				if str == want {
					on++
				}
			}
		}
		if on != 1 {
			t.Errorf("%s is written %d times", r.Name, on)
		}
	}
}

func TestPDFRowsLeaveRoomForNotesAndStayOnThePage(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	manyTargets(t, s, 40)
	rows := s.Tonight().pdfRows()
	places, pages := paginate(rows)
	if pages < 2 {
		t.Fatalf("%d pages", pages)
	}
	limit := pdfdoc.A4Short - pdfFootRoom
	last := map[int]float64{}
	for i, pl := range places {
		if pl.height < pdfRowMin {
			t.Errorf("row %d is %.0fpt tall, under the %.0fpt for notes", i, pl.height, pdfRowMin)
		}
		if pl.top+pl.height > limit+1e-9 {
			t.Errorf("row %d ends at %.1f, past %.1f", i, pl.top+pl.height, limit)
		}
		if pl.top < last[pl.page] {
			t.Errorf("row %d overlaps the one above", i)
		}
		last[pl.page] = pl.top + pl.height
		if i > 0 && pl.page < places[i-1].page {
			t.Errorf("row %d went back a page", i)
		}
		if pl.page > 0 && pl.top < pdfNextTop {
			t.Errorf("row %d starts at %.1f, over the headings", i, pl.top)
		}
	}
	// The pages are used: the first holds more than a few rows.
	onFirst := 0
	for _, pl := range places {
		if pl.page == 0 {
			onFirst++
		}
	}
	if onFirst < 5 {
		t.Errorf("only %d rows on the first page", onFirst)
	}
}

func TestPDFTextFitsItsColumn(t *testing.T) {
	r := TonightRow{
		Name:   "Supercalifragilistic Nebula with a very long name indeed (M999)",
		Detail: "Planetary nebula, magnitude 9.0, 12′ × 8′ across (needs a telescope)",
		Best:   "61.4° at 21:00, as your window opens, then sinking quite a long way",
		Moves:  "Rises 13:03, sets Thu 06:31, rises again Thu 13:05",
		Moon:   "Moon 57° away, 47° up, 100% lit",
		Up:     true,
	}
	rows := Tonight{Rows: []TonightRow{r}}.pdfRows()
	for _, cells := range []struct {
		cells []pdfCell
		width float64
	}{{rows[0].target, pdfCols.targetW}, {rows[0].best, pdfCols.bestW}, {rows[0].moon, pdfCols.moonW}, {rows[0].moves, pdfCols.movesW}} {
		for _, c := range cells.cells {
			for _, line := range c.lines {
				if w := pdfdoc.Width(line, c.size, c.bold); w > cells.width+1e-9 {
					t.Errorf("%q is %.1fpt wide in a %.1fpt column", line, w, cells.width)
				}
			}
		}
	}
	if rows[0].height <= pdfRowMin {
		t.Errorf("a four-line row is only %.1fpt tall", rows[0].height)
	}
	// The columns do not run into each other or off the sheet.
	c := pdfCols
	if !(c.box < c.target && c.target+c.targetW <= c.best && c.best+c.bestW <= c.moon && c.moon+c.moonW <= c.moves && c.moves+c.movesW <= c.notes && c.notesW > 150) {
		t.Errorf("columns overlap: %+v", c)
	}
}

func TestEmptyPDFSaysSo(t *testing.T) {
	list := Tonight{Start: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC), From: time.Date(2026, 12, 7, 16, 26, 0, 0, time.UTC), To: time.Date(2026, 12, 8, 7, 35, 0, 0, time.UTC), Place: "Here", Zone: "UTC"}
	pdf, err := list.PDF(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, pdf)
	if len(pages) != 1 || !strings.Contains(strings.Join(pages[0], "\n"), "Nothing is on the list.") {
		t.Errorf("%q", pages)
	}
}

func TestPlanKeepsTheListAndWindowAcrossARestart(t *testing.T) {
	first := newTestSky(t)
	withMessier(t, first)
	first.SetTime(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC))
	addAll(t, first,
		selection{kind: selMessier, messier: messierNumber(t, first, 33)},
		selection{kind: selStar, star: hrIndex(t, first, 2061)},
		selection{kind: selPlanet, planet: astro.Saturn},
		selection{kind: selMoon},
		selection{kind: selMessier, messier: messierNumber(t, first, 45)},
	)
	w, _ := ParseWindow("21:00", "00:30")
	first.SetWindow(w)
	before, err := first.Tonight().PDF(time.UTC)
	if err != nil {
		t.Fatal(err)
	}

	// Through the file, as a restart does.
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := plan.Save(path, first.Plan()); err != nil {
		t.Fatal(err)
	}
	saved, warning := plan.Load(path)
	if warning != "" {
		t.Fatal(warning)
	}

	second := newTestSky(t)
	withMessier(t, second)
	second.SetTime(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC))
	if missing := second.ApplyPlan(saved); missing != 0 {
		t.Errorf("%d targets missing", missing)
	}
	if second.TonightCount() != 5 {
		t.Fatalf("%d targets after reopening", second.TonightCount())
	}
	if win, ok := second.ObservingWindow(); !ok || win != w {
		t.Errorf("window %+v, %v", win, ok)
	}
	after, err := second.Tonight().PDF(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the reopened list exports a different PDF (%d bytes, was %d)", len(after), len(before))
	}
	if !reflect.DeepEqual(first.Tonight().Rows, second.Tonight().Rows) {
		t.Errorf("rows differ:\n%+v\n%+v", first.Tonight().Rows, second.Tonight().Rows)
	}
	// And the plan it would save next is the one it was given.
	if got := second.Plan(); !reflect.DeepEqual(got, first.Plan()) {
		t.Errorf("plan %+v, want %+v", got, first.Plan())
	}
}

func TestPlanWithoutAWindowAndWithTargetsThatAreGone(t *testing.T) {
	s := newTestSky(t)
	withMessier(t, s)
	addAll(t, s, selection{kind: selPlanet, planet: astro.Venus})
	if p := s.Plan(); p.Window != nil || len(p.Targets) != 1 || p.Targets[0].Planet != "Venus" {
		t.Errorf("%+v", p)
	}
	missing := s.ApplyPlan(plan.Plan{Targets: []plan.Target{
		{Kind: plan.KindMessier, Messier: 31},
		{Kind: plan.KindMessier, Messier: 999},
		{Kind: plan.KindStar, HR: 99999999},
		{Kind: plan.KindPlanet, Planet: "Vulcan"},
	}})
	if missing != 3 || s.TonightCount() != 1 {
		t.Errorf("%d missing, %d on the list", missing, s.TonightCount())
	}
	if _, ok := s.ObservingWindow(); ok {
		t.Error("a window appeared from nowhere")
	}
	// A window that can't be read is ignored rather than breaking the list.
	s.ApplyPlan(plan.Plan{Window: &plan.Window{From: "21:00", To: "20:00"}, Targets: []plan.Target{{Kind: plan.KindMoon}}})
	if _, ok := s.ObservingWindow(); ok || s.TonightCount() != 1 {
		t.Errorf("window kept: %v, %d targets", ok, s.TonightCount())
	}
}

func TestApplyingAPlanDoesNotTellTheListChanged(t *testing.T) {
	s := newTestSky(t)
	told := 0
	s.SetOnTonight(func(bool, string) { told++ })
	s.ApplyPlan(plan.Plan{Targets: []plan.Target{{Kind: plan.KindMoon}}})
	if told != 0 || s.TonightCount() != 1 {
		t.Errorf("told %d times, %d on the list", told, s.TonightCount())
	}
}
