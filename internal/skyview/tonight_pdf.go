package skyview

import (
	"fmt"
	"strings"
	"time"

	"planetarium/internal/pdfdoc"
)

// PDFName is a file name for the printout of the night t covers, e.g.
// "tonight-2026-12-07.pdf".
func (t Tonight) PDFName() string {
	return "tonight-" + t.Start.Format("2006-01-02") + ".pdf"
}

// The sheet is A4 on its side, so each target has a wide line with room beside
// it to pencil notes in.
const (
	pdfMargin    = 36.0
	pdfPad       = 5.0  // space above and below the text of a row
	pdfRowMin    = 54.0 // the least a row takes, so there is room for notes
	pdfNoteLine  = 13.0 // spacing of the ruled lines in the notes column
	pdfFootBase  = 24.0 // the page number's baseline above the foot of the sheet
	pdfFootRoom  = 40.0 // the rows stop this far above the foot of the sheet
	pdfCellSize  = 9.0
	pdfNameSize  = 10.0
	pdfSmallSize = 8.0
)

// The columns, as offsets from the left margin and widths.
var pdfCols = struct{ box, target, best, moon, moves, notes, targetW, bestW, moonW, movesW, notesW float64 }{
	box: 0, target: 20, best: 198, moon: 346, moves: 469, notes: 574,
	targetW: 170, bestW: 140, moonW: 115, movesW: 95,
	notesW: pdfdocContentWidth - 574,
}

const pdfdocContentWidth = pdfdoc.A4Long - 2*pdfMargin

type pdfCell struct {
	lines []string
	size  float64
	bold  bool
	gray  float64
}

type pdfRow struct {
	target, best, moon, moves []pdfCell
	height                    float64
}

func cellHeight(cells []pdfCell) float64 {
	h := 0.0
	for _, c := range cells {
		h += float64(len(c.lines)) * c.size * 1.28
	}
	return h
}

func (t Tonight) pdfRows() []pdfRow {
	var rows []pdfRow
	for _, r := range t.Rows {
		bestGray := 0.4 // dimmed when it never gets up
		if r.Up {
			bestGray = 0
		}
		row := pdfRow{
			target: []pdfCell{
				{pdfdoc.Wrap(r.Name, pdfNameSize, true, pdfCols.targetW), pdfNameSize, true, 0},
				{pdfdoc.Wrap(r.Detail, pdfSmallSize, false, pdfCols.targetW), pdfSmallSize, false, 0.35},
			},
			best:  []pdfCell{{pdfdoc.Wrap(r.Best, pdfCellSize, false, pdfCols.bestW), pdfCellSize, false, bestGray}},
			moves: []pdfCell{{pdfdoc.Wrap(r.Moves, pdfCellSize, false, pdfCols.movesW), pdfCellSize, false, 0}},
		}
		moon := r.Moon
		if moon == "" {
			moon = "–"
		}
		row.moon = []pdfCell{{pdfdoc.Wrap(moon, pdfCellSize, false, pdfCols.moonW), pdfCellSize, false, 0}}
		h := max(cellHeight(row.target), cellHeight(row.best), cellHeight(row.moon), cellHeight(row.moves))
		row.height = max(h+2*pdfPad, pdfRowMin)
		rows = append(rows, row)
	}
	return rows
}

// pdfPlacement is where a row went: its page (from 0) and its top.
type pdfPlacement struct {
	page        int
	top, height float64
}

// Heights of the parts of a sheet above the first row.
const (
	pdfFirstTop = 36.0 + 18 + 14 + 3*16 + 14 + 18 // title, the three facts, the column headings
	pdfNextTop  = 36.0 + 14 + 14 + 18             // a running title and the column headings
)

// paginate puts rows on pages, starting a new page when a row would run over
// the foot of the sheet.
func paginate(rows []pdfRow) (places []pdfPlacement, pages int) {
	limit := pdfdoc.A4Short - pdfFootRoom
	page, y, pageTop := 0, pdfFirstTop, pdfFirstTop
	for _, r := range rows {
		if y+r.height > limit && y > pageTop {
			page, y, pageTop = page+1, pdfNextTop, pdfNextTop
		}
		places = append(places, pdfPlacement{page, y, r.height})
		y += r.height
	}
	return places, page + 1
}

// PDF lays the list out as a printable PDF: A4 on its side with the place, the
// night and the window at the top, then a line for each target with its best
// view, the Moon then and its rising and setting, and a column left empty with
// faint rules to pencil notes in. A long list carries on to further sheets,
// each with the column headings again.
func (t Tonight) PDF(loc *time.Location) ([]byte, error) {
	from, to := t.From.In(loc), t.To.In(loc)
	span := from.Format("15:04") + " to " + to.Format("15:04")
	if y, m, d := from.Date(); to.Year() != y || to.Month() != m || to.Day() != d {
		span = from.Format("15:04") + " to " + to.Format("Mon 15:04")
	}
	windowLabel, bestHeading := "Dusk to dawn", "Best view, dusk to dawn"
	if t.Windowed {
		windowLabel, bestHeading = "My window", "Best view in my window"
	}
	night := t.Start.In(loc).Format("Monday 2 January 2006")

	rows := t.pdfRows()
	places, pages := paginate(rows)
	doc := pdfdoc.New(pdfdoc.A4Long, pdfdoc.A4Short)
	doc.Title = "Observing list, " + night
	left, right := pdfMargin, pdfdoc.A4Long-pdfMargin

	headings := func(p *pdfdoc.Page, y float64) {
		for _, h := range []struct {
			x    float64
			text string
		}{{pdfCols.target, "Target"}, {pdfCols.best, bestHeading}, {pdfCols.moon, "Moon at that time"}, {pdfCols.moves, "Rises and sets"}, {pdfCols.notes, "Notes"}} {
			p.Text(left+h.x, y+10, pdfSmallSize, true, 0.3, strings.ToUpper(h.text))
		}
		p.Line(left, y+16, right, y+16, 0.9, 0)
	}

	for n := 0; n < pages; n++ {
		p := doc.AddPage()
		tableTop := pdfNextTop
		if n == 0 {
			tableTop = pdfFirstTop
			p.Text(left, pdfMargin+18, 18, true, 0, "Observing list")
			for i, f := range [][2]string{{"Place", t.Place}, {"Night", night + " (noon to noon, " + t.Zone + " time)"}, {windowLabel, span}} {
				y := pdfMargin + 18 + 14 + float64(i+1)*16 - 4
				p.Text(left, y, 10.5, true, 0, f[0])
				p.Text(left+75, y, 10.5, false, 0, f[1])
			}
		} else {
			p.Text(left, pdfMargin+10, 10, true, 0, "Observing list, continued")
			p.Text(left+150, pdfMargin+10, 10, false, 0.3, night+", "+t.Place+", "+windowLabel+" "+span)
		}
		if len(rows) > 0 {
			headings(p, float64(tableTop)-18)
		} else {
			p.Text(left, float64(tableTop), 11, false, 0, "Nothing is on the list.")
		}
		p.Text(left, pdfdoc.A4Short-pdfFootBase, 7, false, 0.35,
			"Targets in the order of their best views. Altitudes are as seen, refraction included. The Moon counts as up when its upper edge is above the horizon; its distance is to the middle of its disc. Times are "+t.Zone+" time.")
		p.TextRight(right, pdfdoc.A4Short-pdfFootBase, 8, false, 0.35, fmt.Sprintf("Page %d of %d", n+1, pages))
	}

	for i, r := range rows {
		pl := places[i]
		p := doc.PageAt(pl.page)
		top, bottom := pl.top, pl.top+pl.height
		p.Rect(left+pdfCols.box+2, top+pdfPad, 10, 10, 0.8, 0)
		for _, col := range []struct {
			x     float64
			cells []pdfCell
		}{{pdfCols.target, r.target}, {pdfCols.best, r.best}, {pdfCols.moon, r.moon}, {pdfCols.moves, r.moves}} {
			y := top + pdfPad
			for _, c := range col.cells {
				for _, line := range c.lines {
					p.Text(left+col.x, y+c.size, c.size, c.bold, c.gray, line)
					y += c.size * 1.28
				}
			}
		}
		for y := bottom - pdfNoteLine; y > top+pdfPad+pdfNoteLine/2; y -= pdfNoteLine {
			p.Line(left+pdfCols.notes, y, right, y, 0.4, 0.78)
		}
		p.Line(left+pdfCols.notes-6, top, left+pdfCols.notes-6, bottom, 0.4, 0.7)
		p.Line(left, bottom, right, bottom, 0.5, 0.55)
	}
	return doc.Bytes(), nil
}
