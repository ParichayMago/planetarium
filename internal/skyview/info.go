package skyview

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"planetarium/internal/astro"
)

type selKind int

const (
	selNone selKind = iota
	selStar
	selSun
	selMoon
	selPlanet
	selConstellation
	selMessier
)

// selection is the object last clicked on.
type selection struct {
	kind    selKind
	star    int // index in the Sky's stars, for a star
	con     int // index in the Sky's constellation names, for a constellation
	bright  int // its brightest designated star, or -1
	planet  astro.Planet
	messier int // index in the Sky's Messier objects, for one
}

// selectionGap is how far, in pixels, the ring round the selected object
// stands off its edge. Star names keep that far from their stars as well, so
// the ring never lands on a name.
const selectionGap = 7

var (
	ringCol      = color.NRGBA{R: 0xff, G: 0xd2, B: 0x6a, A: 0xff}
	cardBacking  = color.NRGBA{R: 0x0a, G: 0x10, B: 0x24, A: 0xe6}
	cardBorder   = color.NRGBA{R: 0x5a, G: 0x78, B: 0xb0, A: 0xff}
	cardTitleCol = color.NRGBA{R: 0xff, G: 0xf0, B: 0xc0, A: 0xff}
	linkCol      = color.NRGBA{R: 0x8c, G: 0xc8, B: 0xff, A: 0xff}
	buttonFill   = color.NRGBA{R: 0x1c, G: 0x2c, B: 0x58, A: 0xff}
)

// The card's list button: the space round its words, and above it.
const (
	buttonPadX = 10
	buttonPadY = 3
	buttonGap  = 8
)

// linkSuffix says what a link takes the clock to, after the name of the thing.
var linkSuffix = map[linkKind]string{linkBest: " at its best", linkRise: " rising", linkSet: " setting"}

// Tapped identifies what was clicked: a star, a constellation (by its name or a
// line of its figure), the Sun or the Moon is selected and described, and a click on empty sky clears the selection.
func (s *Sky) Tapped(e *fyne.PointEvent) {
	if s.followLink(float64(e.Position.X), float64(e.Position.Y)) {
		return
	}
	s.selectAt(float64(e.Position.X), float64(e.Position.Y), s.Size())
	s.Refresh()
}

// Deselect clears the selection.
func (s *Sky) Deselect() {
	s.selected = selection{}
	s.Refresh()
}

// selectAt selects what is under the pixel (x, y) of a widget of the given
// size, or nothing. The Sun and the Moon are picked anywhere on their discs
// and stars within a few pixels of their dots, the nearest first.
func (s *Sky) selectAt(x, y float64, size fyne.Size) {
	s.selected = s.pick(x, y, size)
}

func (s *Sky) pick(x, y float64, size fyne.Size) selection {
	if size.Width <= 0 || size.Height <= 0 {
		return selection{}
	}
	p := newProjection(s.view, float64(size.Width), float64(size.Height))
	zoom := math.Pow(100/s.view.FOV, 0.25)
	const slack = 3
	if m, ok := s.moonOnScreen(&p, moonMinRadius*zoom); ok && math.Hypot(x-m.x, y-m.y) <= m.rad+slack {
		return selection{kind: selMoon}
	}
	if sx, sy, rad, ok := s.sunOnScreen(&p, 6*zoom); ok && math.Hypot(x-sx, y-sy) <= rad+slack {
		return selection{kind: selSun}
	}
	if pl := s.pickPlanet(&p, x, y, zoom); pl >= 0 {
		return selection{kind: selPlanet, planet: pl}
	}
	if i := s.pickMessier(&p, x, y, zoom); i >= 0 {
		return selection{kind: selMessier, messier: i}
	}
	// A name written on the sky is what it names, before any star beside it.
	for _, h := range s.nameHits {
		if x >= float64(h.box.pos.X)-2 && x <= float64(h.box.pos.X+h.box.size.Width)+2 &&
			y >= float64(h.box.pos.Y)-2 && y <= float64(h.box.pos.Y+h.box.size.Height)+2 {
			return s.completed(h.sel)
		}
	}
	sunLimit := frame(s.sunAlt).starLimit
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	best, bestD := -1, math.Inf(1)
	for i := range s.visible {
		st := &s.visible[i]
		sx, sy, ok := p.project(st.dir)
		if !ok || s.starVisibility(st.mag, st.dir, sunLimit, ml) <= 0.05 {
			continue
		}
		d := math.Hypot(x-sx, y-sy)
		if d <= math.Max(10, float64(StarRadius(st.mag))*zoom+slack) && d < bestD {
			best, bestD = i, d
		}
	}
	if best >= 0 {
		return selection{kind: selStar, star: s.visible[best].star}
	}
	// Failing a star, a line of a constellation's figure.
	if s.showFigures && figureVisibility(s.sunAlt) > 0 {
		near, nearD := -1, float64(figureHitRadius)
		for i := range s.figureLabels {
			figureSegments(&p, s.figureLabels[i].lines, func(x0, y0, x1, y1 float64) {
				if d := distToSegment(x, y, x0, y0, x1, y1); d <= nearD {
					near, nearD = i, d
				}
			})
		}
		if near >= 0 {
			return s.completed(selection{kind: selConstellation, con: s.figureLabels[near].index})
		}
	}
	return selection{}
}

// figureHitRadius is how close, in pixels, a click must be to a line of a
// figure to pick its constellation.
const figureHitRadius = 6

// completed fills in what a selection needs that isn't known from the click.
func (s *Sky) completed(sel selection) selection {
	if sel.kind == selConstellation {
		sel.bright = s.brightestIn(s.names[sel.con].Abbr)
	}
	return sel
}

// distToSegment is how far (px, py) is from the segment (x0, y0) to (x1, y1).
func distToSegment(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, ((px-x0)*dx+(py-y0)*dy)/l))
	}
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

// Selected returns the name of what is selected: a proper name or designation
// for a star, a planet's name, "Sun" or "Moon". It is empty when nothing is.
func (s *Sky) Selected() string {
	if lines := s.Info(); len(lines) > 0 {
		return lines[0]
	}
	return ""
}

// Info describes the selected object as it is at the moment shown, one line
// at a time. It is empty when nothing is selected.
func (s *Sky) Info() []string {
	switch s.selected.kind {
	case selStar:
		return append(s.starInfo(s.selected.star), s.passageInfo()...)
	case selSun:
		return s.sunInfo()
	case selMoon:
		return append(s.moonInfo(), s.passageInfo()...)
	case selPlanet:
		return append(s.planetInfo(s.selected.planet), s.passageInfo()...)
	case selConstellation:
		return s.constellationInfo()
	case selMessier:
		if i := s.selected.messier; i >= 0 && i < len(s.messier) && i < len(s.messierPos) {
			return append(s.messierInfo(i), s.passageInfo()...)
		}
	}
	return nil
}

func (s *Sky) conGenitive(abbr string) string {
	if g := s.genitive[abbr]; g != "" {
		return g
	}
	return abbr
}

// designation is a star's Bayer letter and Flamsteed number with its
// constellation, e.g. "α Orionis (58 Orionis)". It is empty for the many
// stars that have neither.
func (s *Sky) designation(i int) string {
	st := s.stars[i]
	if st.Con == "" {
		return ""
	}
	con := s.conGenitive(st.Con)
	var parts []string
	if l := st.BayerLetter(); l != "" {
		parts = append(parts, l+" "+con)
	}
	if st.Flam != 0 {
		parts = append(parts, fmt.Sprintf("%d %s", st.Flam, con))
	}
	if len(parts) == 2 {
		return parts[0] + " (" + parts[1] + ")"
	}
	return strings.Join(parts, "")
}

func (s *Sky) starInfo(i int) []string {
	st := s.stars[i]
	jd := astro.JulianDate(s.when)
	alt, az, _ := starAltAz(st, jd, astro.LST(jd, s.site.Lon), s.site.Lat)

	var lines []string
	des := s.designation(i)
	switch {
	case st.Proper != "":
		lines = append(lines, st.Proper)
		if des != "" {
			lines = append(lines, des)
		}
	case des != "":
		lines = append(lines, des)
	default:
		lines = append(lines, fmt.Sprintf("HR %d", st.HR))
	}
	id := fmt.Sprintf("HR %d, magnitude %.2f", st.HR, st.Mag)
	if des == "" {
		id += ", no Bayer letter or Flamsteed number"
	}
	return append(lines, id,
		fmt.Sprintf("RA %s  Dec %s (J2000)", FormatRA(st.RA), FormatDec(st.Dec)),
		altAzText(alt, az))
}

func (s *Sky) sunInfo() []string {
	az := math.Atan2(s.sunDir[0], s.sunDir[1]) * 180 / math.Pi
	return []string{
		"Sun",
		sunCaption(s.sunApp, s.sunAlt),
		fmt.Sprintf("RA %s  Dec %s (of date)", FormatRA(s.sunRA), FormatDec(s.sunDec)),
		altAzText(s.sunApp, az),
	}
}

func (s *Sky) moonInfo() []string {
	az := math.Atan2(s.moonDir[0], s.moonDir[1]) * 180 / math.Pi
	return []string{
		"Moon",
		fmt.Sprintf("%.0f%% lit, %s, %s km away", s.moonLit*100, astro.MoonPhaseName(s.moonLit, s.moonWaxing), commas(math.Round(s.moonDist/10)*10)),
		fmt.Sprintf("RA %s  Dec %s (of date)", FormatRA(s.moonRA), FormatDec(s.moonDec)),
		altAzText(s.moonApp, az),
	}
}

// altAzText writes an apparent altitude and an azimuth, which is measured from
// north through east.
func altAzText(alt, az float64) string {
	az = math.Mod(az+360, 360)
	where := ""
	if alt < 0 {
		where = ", below the horizon"
	}
	return fmt.Sprintf("Altitude %.1f°, azimuth %.1f° (%s)%s", alt, az, CompassName(az), where)
}

func commas(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// FormatRA writes a right ascension given in degrees as hours, minutes and
// seconds to a tenth, e.g. "5h 55m 10.3s".
func FormatRA(deg float64) string {
	const perDay = 24 * 36000 // tenths of a second of time in a day
	t := int(math.Round(deg/15*36000)) % perDay
	if t < 0 {
		t += perDay
	}
	return fmt.Sprintf("%dh %02dm %04.1fs", t/36000, t/600%60, float64(t%600)/10)
}

// FormatDec writes a declination given in degrees as degrees, minutes and
// seconds, e.g. "+7° 24′ 25″".
func FormatDec(deg float64) string {
	sign := "+"
	if deg < 0 {
		sign, deg = "−", -deg
	}
	t := int(math.Round(deg * 3600))
	return fmt.Sprintf("%s%d° %02d′ %02d″", sign, t/3600, t/60%60, t%60)
}

// selectedOnScreen places the selected object in the projection p: its centre
// and the radius of its dot or disc. ok is false when it is out of the
// projection or below the horizon.
func (s *Sky) selectedOnScreen(p *projection) (x, y, rad float64, ok bool) {
	zoom := math.Pow(100/s.view.FOV, 0.25)
	switch s.selected.kind {
	case selStar:
		st := s.stars[s.selected.star]
		jd := astro.JulianDate(s.when)
		alt, az, up := starAltAz(st, jd, astro.LST(jd, s.site.Lon), s.site.Lat)
		if !up {
			return 0, 0, 0, false
		}
		x, y, ok = p.project(direction(alt, az))
		return x, y, float64(StarRadius(st.Mag)) * zoom, ok
	case selSun:
		return s.sunOnScreen(p, 6*zoom)
	case selMoon:
		m, ok := s.moonOnScreen(p, moonMinRadius*zoom)
		return m.x, m.y, m.rad, ok
	case selPlanet:
		return s.planetOnScreen(p, s.selected.planet, zoom)
	case selMessier:
		return s.messierOnScreen(p, s.selected.messier, zoom)
	}
	return 0, 0, 0, false
}

// selectionObjects draws a ring round the selected object, when it is in view,
// and a card describing it in the top right corner. The card's pieces come
// first and the ring last so that the placer can keep names off the card.
func (r *renderer) selectionObjects(p *projection) (card []fyne.CanvasObject, ring fyne.CanvasObject) {
	s := r.sky
	lines := s.Info()
	if len(lines) == 0 {
		return nil, nil
	}
	var texts []*canvas.Text
	width, height := float32(0), float32(0)
	links := map[int]passageLink{}
	for _, l := range s.cardLinks(len(lines)) {
		links[l.line] = l
	}
	for i, l := range lines {
		col, size := color.Color(textCol), float32(13)
		style := fyne.TextStyle{}
		if i == 0 {
			col, size, style = cardTitleCol, 16, fyne.TextStyle{Bold: true}
		}
		if _, ok := links[i]; ok {
			col = linkCol
		}
		txt := canvas.NewText(l, col)
		txt.TextSize, txt.TextStyle = size, style
		ms := txt.MinSize()
		txt.Move(fyne.NewPos(0, height))
		width, height = max(width, ms.Width), height+ms.Height
		texts = append(texts, txt)
	}
	// The list button sits under the lines, as wide as its words need.
	textsHeight := height
	var action *canvas.Text
	var actionSize fyne.Size
	if words := s.TonightAction(); words != "" {
		action = canvas.NewText(words, cardTitleCol)
		action.TextSize = 13
		ms := action.MinSize()
		actionSize = fyne.NewSize(ms.Width+2*buttonPadX, ms.Height+2*buttonPadY)
		width = max(width, actionSize.Width)
		height += buttonGap + actionSize.Height
	}
	const pad = 8
	pos := fyne.NewPos(r.size.Width-width-2*pad-8, 8)
	back := canvas.NewRectangle(cardBacking)
	back.CornerRadius = 6
	back.StrokeColor, back.StrokeWidth = cardBorder, 1
	back.Move(pos)
	back.Resize(fyne.NewSize(width+2*pad, height+2*pad))
	card = append(card, back)
	for _, txt := range texts {
		txt.Move(fyne.NewPos(pos.X+pad+txt.Position().X, pos.Y+pad+txt.Position().Y))
		card = append(card, txt)
	}
	// Lines that name a moment are links: underlined, and a click on one takes
	// the clock there with this still selected.
	for i, txt := range texts {
		l, ok := links[i]
		if !ok {
			continue
		}
		ms := txt.MinSize()
		s.cardLinkBoxes = append(s.cardLinkBoxes, &cardLink{box: textBox{txt.Position(), ms}, label: lines[0] + linkSuffix[l.kind], kind: l.kind, at: l.at})
		y := txt.Position().Y + ms.Height - 3
		under := canvas.NewLine(linkCol)
		under.StrokeWidth = 1
		under.Position1 = fyne.NewPos(txt.Position().X, y)
		under.Position2 = fyne.NewPos(txt.Position().X+ms.Width, y)
		card = append(card, under)
	}

	if action != nil {
		at := fyne.NewPos(pos.X+pad, pos.Y+pad+textsHeight+buttonGap)
		btn := canvas.NewRectangle(buttonFill)
		btn.CornerRadius = 4
		btn.StrokeColor, btn.StrokeWidth = linkCol, 1
		btn.Move(at)
		btn.Resize(actionSize)
		action.Move(fyne.NewPos(at.X+buttonPadX, at.Y+buttonPadY))
		card = append(card, btn, action)
		s.cardLinkBoxes = append(s.cardLinkBoxes, &cardLink{box: textBox{at, actionSize}, label: action.Text, kind: linkTonight})
	}

	if x, y, rad, ok := s.selectedOnScreen(p); ok && onScreen(x, y, rad, r.size) {
		d := float32(2 * (math.Max(rad, 3) + selectionGap - 2))
		c := canvas.NewCircle(color.Transparent)
		c.StrokeColor, c.StrokeWidth = ringCol, 1.5
		c.Move(fyne.NewPos(float32(x)-d/2, float32(y)-d/2))
		c.Resize(fyne.NewSize(d, d))
		ring = c
	}
	return card, ring
}
