// Package skyview draws the sky as seen standing at a place, looking in one
// direction, as a Fyne widget that can be dragged to turn and scrolled to zoom.
package skyview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

const faintLimit = 6.5 // magnitude at which stars are barely drawn

var (
	skyColour    = [3]float64{0x0a, 0x10, 0x24}
	groundColour = [3]float64{0x0b, 0x0a, 0x09}
	horizonCol   = [3]float64{0x6a, 0x8f, 0xc8}
	gridColour   = [3]float64{0x5a, 0x78, 0xb0}
	gridTextCol  = color.NRGBA{R: 0x86, G: 0xa0, B: 0xd0, A: 0xff}
	northCol     = color.NRGBA{R: 0xff, G: 0x7a, B: 0x6a, A: 0xff}
	compassCol   = color.NRGBA{R: 0xd8, G: 0xe4, B: 0xff, A: 0xff}
	minorCol     = color.NRGBA{R: 0x9a, G: 0xaa, B: 0xcb, A: 0xff}
	textCol      = color.NRGBA{R: 0xb0, G: 0xbc, B: 0xd4, A: 0xff}
)

// visibleStar is a star above the horizon at the displayed time.
type visibleStar struct {
	dir    [3]float64 // unit vector (east, north, up)
	mag    float64
	proper string // proper name, if it has one
	star   int    // index in the Sky's stars
}

// Sky is a widget showing the stars above the horizon for a site and time.
// Drag with the mouse to turn and tilt the view; scroll to zoom.
type Sky struct {
	widget.BaseWidget

	stars []catalog.Star
	site  astro.Site
	label string
	loc   *time.Location // zone the caption shows the time in
	when  time.Time
	view  View
	grid  bool

	visible []visibleStar

	figures       []catalog.Figure
	names         []catalog.ConstellationName
	showFigures   bool
	showStarNames bool
	showEcliptic  bool
	showMessier   bool
	showField     bool
	limitOn       bool      // stars fainter than limitMag are not drawn
	limitMag      float64   // the limiting magnitude for stars
	faintest      float64   // the faintest star in the catalogue
	fieldDegs     []float64 // diameters of the field circles in degrees, widest first; none means the default
	messier       []catalog.Messier
	messierPos    []messierState // where each of them is now, in step with messier
	selected      selection
	nameHits      []textHit         // the names last written on the sky, for clicks
	genitive      map[string]string // constellation abbreviation to the name used in a designation
	figureLines   [][][3]float64    // figure polylines as directions, including points below the horizon
	figureLabels  []figureLabel     // most prominent first
	eclipticLine  [][3]float64      // the ecliptic as directions, including points below the horizon

	sunDir        [3]float64 // unit vector to the Sun as it appears, refracted (east, north, up)
	sunRA, sunDec float64    // right ascension and declination of the Sun of date, degrees
	sunAlt        float64    // true altitude of the Sun's centre, degrees
	sunApp        float64    // altitude of the Sun's centre as it appears, degrees

	moonDir         [3]float64 // unit vector to the Moon as it appears: parallax and refraction
	moonAlt         float64    // true altitude of the Moon's centre from the ground, degrees
	moonApp         float64    // altitude of the Moon's centre as it appears, degrees
	moonRA, moonDec float64    // as seen from the ground, of date, degrees
	moonDist        float64    // km
	moonLit         float64    // fraction of the disc lit
	moonPhase       float64    // phase angle, degrees: 0 full, 180 new
	moonWaxing      bool

	planets [astro.NumPlanets]planetState

	passageKey   string        // what passageText was worked out for
	passageText  []string      // rise, transit and set lines for the selection
	passageLinks []passageLink // which of those lines name a moment

	cardLinkBoxes []*cardLink // the clickable lines of the card, as last laid out
	overLink      bool        // the pointer is over one
	onJump        func(label string, t time.Time)

	window    *Window                       // when the observer will be out; nil means dusk to dawn
	tonight   []selection                   // the targets picked for the night, in the order they were added
	onTonight func(added bool, name string) // told when the list changes
}

// New returns a sky for the given stars and place. label names the place and
// loc is the time zone in which the time is displayed.
func New(stars []catalog.Star, site astro.Site, label string, loc *time.Location, when time.Time) *Sky {
	s := &Sky{stars: stars, site: site, label: label, loc: loc, view: DefaultView(), grid: true, showFigures: true, showStarNames: true, showEcliptic: true, showMessier: true}
	s.limitMag = DefaultLimitingMagnitude
	for _, st := range stars {
		s.faintest = math.Max(s.faintest, st.Mag)
	}
	s.ExtendBaseWidget(s)
	s.setTime(when)
	return s
}

// SetTime changes the moment shown and redraws.
func (s *Sky) SetTime(t time.Time) {
	s.setTime(t)
	s.Refresh()
}

// SetPlace moves the observer. label names the place for the caption and loc
// is the zone the time is shown in. The moment and the view are unchanged.
func (s *Sky) SetPlace(site astro.Site, label string, loc *time.Location) {
	s.site, s.label, s.loc = site, label, loc
	s.setTime(s.when)
	s.Refresh()
}

// Time returns the moment being shown.
func (s *Sky) Time() time.Time { return s.when }

// SetGrid turns the altitude and azimuth grid on or off and redraws.
func (s *Sky) SetGrid(on bool) {
	s.grid = on
	s.Refresh()
}

// Grid reports whether the altitude and azimuth grid is shown.
func (s *Sky) Grid() bool { return s.grid }

// SetInverted turns the picture through 180° about its middle, as a finder
// without a diagonal shows the sky, or back, and redraws. Where the view is
// looking and the positions of things on the sky are the same; only how they
// are drawn changes, and with them the direction on the screen from one thing
// to another.
func (s *Sky) SetInverted(on bool) {
	s.view.Inverted = on
	s.Refresh()
}

// Inverted reports whether the picture is turned through 180°.
func (s *Sky) Inverted() bool { return s.view.Inverted }

// View returns the current viewing direction and field of view.
func (s *Sky) View() View { return s.view }

// SetView points the view somewhere and redraws.
func (s *Sky) SetView(v View) {
	s.view = v.Clamped()
	s.Refresh()
}

func (s *Sky) setTime(t time.Time) {
	s.when = t
	jd := astro.JulianDate(t)
	lst := astro.LST(jd, s.site.Lon)
	sunAlt, sunAz := astro.SunHorizontal(jd, s.site)
	s.sunAlt, s.sunApp = sunAlt, astro.ApparentCentre(sunAlt, astro.SunRadius)
	s.sunDir = direction(s.sunApp, sunAz)
	s.sunRA, s.sunDec = astro.Sun(jd)
	moonAlt, moonAz, moonDist := astro.MoonHorizontal(jd, s.site)
	s.moonAlt, s.moonDist = moonAlt, moonDist
	s.moonApp = astro.ApparentCentre(moonAlt, astro.MoonRadius(moonDist))
	s.moonDir = direction(s.moonApp, moonAz)
	s.moonLit, s.moonPhase, s.moonWaxing = astro.MoonPhase(jd)
	moonRA, moonDec, _ := astro.MoonEquatorial(jd)
	s.moonRA, s.moonDec = astro.Topocentric(moonRA, moonDec, moonDist, lst, s.site.Lat)
	s.setPlanets(jd)
	s.placeEcliptic(jd, lst)
	s.placeConstellations()
	s.placeMessier(jd, lst)
	s.visible = s.visible[:0]
	for i, st := range s.stars {
		alt, az, ok := starAltAz(st, jd, lst, s.site.Lat)
		if !ok {
			continue
		}
		s.visible = append(s.visible, visibleStar{dir: direction(alt, az), mag: st.Mag, proper: st.Proper, star: i})
	}
}

// starAltAz returns where a star appears in the sky: its altitude, with
// refraction, and azimuth in degrees. ok is false when it is below the
// horizon, give or take horizonSlack.
func starAltAz(st catalog.Star, jd, lst, lat float64) (alt, az float64, ok bool) {
	return skyAltAz(st.RA, st.Dec, jd, lst, lat)
}

// skyAltAz does the same for any point given by its J2000 right ascension and
// declination in degrees.
func skyAltAz(raJ2000, decJ2000, jd, lst, lat float64) (alt, az float64, ok bool) {
	ra, dec := astro.Precess(raJ2000, decJ2000, jd)
	alt, az = astro.Horizontal(ra, dec, lst, lat)
	if alt < -1 {
		return alt, az, false
	}
	// Refraction lifts a star just below the horizon into view.
	alt = astro.Apparent(alt)
	return alt, az, alt >= -horizonSlack
}

// Dragged turns the view as if the sky were grabbed and pulled.
func (s *Sky) Dragged(e *fyne.DragEvent) {
	size := s.Size()
	if size.Width <= 0 {
		return
	}
	p := newProjection(s.view, float64(size.Width), float64(size.Height))
	degPerPx := 180 / math.Pi / p.scale
	v := s.view
	dx, dy := float64(e.Dragged.DX), float64(e.Dragged.DY)
	if v.Inverted {
		dx, dy = -dx, -dy
	}
	v.Az -= dx * degPerPx
	v.Alt += dy * degPerPx
	s.SetView(v)
}

func (s *Sky) DragEnd() {}

// Scrolled zooms in when the wheel turns away from the user, keeping the sky
// under the pointer where it is.
func (s *Sky) Scrolled(e *fyne.ScrollEvent) {
	size := s.Size()
	fov := math.Max(minFOV, math.Min(maxFOV, s.view.FOV*math.Exp(-float64(e.Scrolled.DY)*0.0065)))
	s.SetView(ZoomAbout(s.view, fov, float64(e.Position.X), float64(e.Position.Y),
		float64(size.Width), float64(size.Height)))
}

// StarRadius returns the dot radius in logical pixels for a visual magnitude
// at the default zoom.
func StarRadius(mag float64) float32 {
	r := 0.8 + (faintLimit-mag)*0.55
	return float32(math.Max(0.8, r))
}

func starBrightness(mag float64) float64 {
	return 0.45 + 0.55*math.Min(1, math.Max(0, (faintLimit-mag)/4.5))
}

func (s *Sky) CreateRenderer() fyne.WidgetRenderer {
	r := &renderer{sky: s}
	r.raster = canvas.NewRaster(r.draw)
	r.raster.ScaleMode = canvas.ImageScalePixels
	r.rebuild()
	return r
}

type renderer struct {
	sky     *Sky
	size    fyne.Size
	raster  *canvas.Raster
	overlay []fyne.CanvasObject
	objects []fyne.CanvasObject
}

func (r *renderer) MinSize() fyne.Size           { return fyne.NewSize(480, 360) }
func (r *renderer) Destroy()                     {}
func (r *renderer) Objects() []fyne.CanvasObject { return r.objects }

func (r *renderer) Layout(size fyne.Size) {
	r.size = size
	r.raster.Resize(size)
	r.rebuild()
}

func (r *renderer) Refresh() {
	r.rebuild()
	r.raster.Refresh()
	canvas.Refresh(r.sky)
}

func (r *renderer) rebuild() {
	r.overlay = r.labels()
	r.objects = append([]fyne.CanvasObject{r.raster}, r.overlay...)
}

// draw paints the sky, ground, horizon line and stars at pixel resolution.
func (r *renderer) draw(w, h int) image.Image {
	s := r.sky
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	p := newProjection(s.view, float64(w), float64(h))
	day := daylight(s.sunAlt)
	zenith, ground := skyColourAt(s.sunAlt), groundAt(s.sunAlt)
	haze := 0.55 * smoothstep(-4, 6, s.sunAlt)
	ml := newMoonlight(s.moonDir, s.moonApp, s.moonPhase, s.sunAlt)
	var lifts *liftGrid
	if ml != nil {
		lifts = newLiftGrid(ml, &p, w, h)
	}
	horizon, gridCol := lerp3(horizonCol, dayHorizon, day), lerp3(gridColour, white, day)

	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+4*w]
		for x := 0; x < w; x++ {
			term := p.horizonTerm(float64(x)+0.5, float64(y)+0.5)
			base := ground
			if term >= 0 {
				base = zenith
				// The daytime sky is paler towards the horizon.
				if haze > 0 {
					up := math.Max(0, p.unproject(float64(x)+0.5, float64(y)+0.5)[2])
					base = lerp3(zenith, hazeColour, haze*(1-up)*(1-up)*(1-up))
				}
				// Moonlight brightens it, most near the Moon.
				if lifts != nil {
					lit := lerp3(base, moonSky, lifts.at(x, y))
					for i := range base {
						base[i] = math.Max(base[i], lit[i])
					}
				}
			}
			// Distance in pixels from the horizon, for a 2px anti-aliased line.
			d := math.Abs(term) * p.scale / 4
			if cov := math.Min(1, 1.5+0.5-d); cov > 0 {
				for i := range base {
					base[i] += (horizon[i] - base[i]) * cov
				}
			}
			row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = uint8(base[0]), uint8(base[1]), uint8(base[2]), 0xff
		}
	}

	if s.grid {
		step := gridStep(s.view.FOV, float64(r.size.Width))
		drawGrid(img, gridLines(&p, step), gridCol, lerp(0.5, 0.4, day))
	}

	if vis := figureVisibility(s.sunAlt); s.showFigures && vis > 0 {
		drawFigures(img, &p, s.figureLines, figureColour, figureAlpha*vis)
	}

	if s.showEcliptic {
		drawFigures(img, &p, s.eclipticLines(), eclipticColour, eclipticAlpha)
	}

	// above is how much of the pixel at (px, py) lies above the horizon, with
	// the same one-pixel softness as the horizon line.
	above := func(px, py float64) float64 {
		return clamp01(0.5 + p.horizonTerm(px, py)*p.scale/4)
	}

	// Stars grow a little as you zoom in, but far more slowly than the sky does.
	zoom := math.Pow(100/s.view.FOV, 0.25)
	pxPerLogical := 1.0
	if r.size.Width > 0 {
		pxPerLogical = float64(w) / float64(r.size.Width)
	}
	sunLimit := frame(s.sunAlt).starLimit
	for _, st := range s.visible {
		x, y, ok := p.project(st.dir)
		if !ok {
			continue
		}
		rad := float64(StarRadius(st.mag)) * zoom * pxPerLogical
		if x < -rad-2 || y < -rad-2 || x > float64(w)+rad+2 || y > float64(h)+rad+2 {
			continue
		}
		if fade := s.starVisibility(st.mag, st.dir, sunLimit, ml); fade > 0 {
			drawStar(img, x, y, rad, starBrightness(st.mag)*fade)
		}
	}
	s.drawMessier(img, &p, ml, zoom, pxPerLogical)
	for _, c := range s.fieldCircles() {
		drawFigures(img, &p, [][][3]float64{c.line}, c.colour, fieldAlpha)
	}
	if g, ok := s.selectedGuide(); ok {
		// The hop from the guide star to the selected Messier object.
		drawFigures(img, &p, [][][3]float64{{g.dir, s.messierPos[s.selected.messier].dir}}, guideColour, 0.9)
	}
	s.drawPlanets(img, &p, ml, zoom, pxPerLogical)
	if x, y, rad, ok := s.sunOnScreen(&p, 6*zoom*pxPerLogical); ok {
		glow := 0.35 + 0.65*smoothstep(-0.3, 15, s.sunApp)
		drawSun(img, x, y, rad, glow, above)
	}
	if m, ok := s.moonOnScreen(&p, moonMinRadius*zoom*pxPerLogical); ok {
		// A glow round the Moon, stronger the fuller it is, fading out by day.
		if glow := s.moonLit * s.moonLit * (1 - day); glow > 0 {
			drawHalo(img, m.x, m.y, m.rad*7, 0.35*glow, moonSurface, above)
		}
		drawMoon(img, m, s.moonPhase, day, above)
	}
	return img
}

// drawStar blends a soft-edged white disc into img.
func drawStar(img *image.RGBA, cx, cy, rad, brightness float64) {
	x0, x1 := int(math.Floor(cx-rad-1)), int(math.Ceil(cx+rad+1))
	y0, y1 := int(math.Floor(cy-rad-1)), int(math.Ceil(cy+rad+1))
	b := img.Bounds()
	for y := max(y0, b.Min.Y); y <= min(y1, b.Max.Y-1); y++ {
		for x := max(x0, b.Min.X); x <= min(x1, b.Max.X-1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			cov := math.Min(1, rad+0.5-d) * brightness
			if cov <= 0 {
				continue
			}
			i := y*img.Stride + 4*x
			for c := 0; c < 3; c++ {
				old := float64(img.Pix[i+c])
				img.Pix[i+c] = uint8(old + (255-old)*cov)
			}
		}
	}
}

// labels builds the compass letters on the ground just under the horizon and
// the captions in the corners.
func (r *renderer) labels() []fyne.CanvasObject {
	s := r.sky
	size := r.size
	var objs []fyne.CanvasObject
	s.nameHits = nil
	s.cardLinkBoxes = nil
	if size.Width <= 0 {
		return objs
	}
	p := newProjection(s.view, float64(size.Width), float64(size.Height))

	for i, name := range []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"} {
		major := i%2 == 0
		// Tick on the horizon and the letter a little below it.
		az := float64(i) * 45
		x, y, ok := p.project(direction(-2.5, az))
		if !ok {
			continue
		}
		col, textSize := color.Color(minorCol), float32(14)
		if major {
			col, textSize = compassCol, 24
		}
		if i == 0 {
			col = northCol
		}
		txt := canvas.NewText(name, col)
		txt.TextSize = textSize
		txt.TextStyle = fyne.TextStyle{Bold: major}
		ms := txt.MinSize()
		if x < -float64(ms.Width) || x > float64(size.Width)+float64(ms.Width) ||
			y < -float64(ms.Height) || y > float64(size.Height)+float64(ms.Height) {
			continue
		}
		txt.Move(fyne.NewPos(float32(x)-ms.Width/2, float32(y)-ms.Height/2))
		objs = append(objs, txt)
	}

	if s.grid {
		objs = append(objs, r.gridLabelObjects(&p)...)
	}

	if x, y, rad, ok := s.sunOnScreen(&p, 6*math.Pow(100/s.view.FOV, 0.25)); ok && s.sunApp > -0.3 && onScreen(x, y, rad, size) {
		txt := canvas.NewText("Sun", sunLabelCol)
		txt.TextSize = 14
		txt.TextStyle = fyne.TextStyle{Bold: true}
		// Above the horizon, not on the ground, when the Sun is setting.
		ty := y
		if p.horizonTerm(x, y) < 0 {
			ty = y - 2*rad - 4
		}
		txt.Move(fyne.NewPos(float32(x+rad)+8, float32(ty)-txt.MinSize().Height/2))
		objs = append(objs, txt)
	}

	if m, ok := s.moonOnScreen(&p, moonMinRadius*math.Pow(100/s.view.FOV, 0.25)); ok && onScreen(m.x, m.y, m.rad, size) {
		txt := canvas.NewText("Moon", moonLabel)
		txt.TextSize = 14
		txt.TextStyle = fyne.TextStyle{Bold: true}
		txt.Move(fyne.NewPos(float32(m.x+m.rad)+6, float32(m.y)-txt.MinSize().Height/2))
		objs = append(objs, txt)
	}

	title := canvas.NewText(s.label, compassCol)
	title.TextSize = 15
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Move(fyne.NewPos(10, 6))

	when := canvas.NewText(s.when.In(s.loc).Format("Mon 2 Jan 2006, 15:04 MST"), textCol)
	when.TextSize = 13
	when.Move(fyne.NewPos(10, 6+title.MinSize().Height))

	sun := canvas.NewText(sunCaption(s.sunApp, s.sunAlt), textCol)
	sun.TextSize = 13
	sun.Move(fyne.NewPos(10, when.Position().Y+when.MinSize().Height))

	moon := canvas.NewText(moonCaption(s.moonApp, s.moonLit, s.moonWaxing), textCol)
	moon.TextSize = 13
	moon.Move(fyne.NewPos(10, sun.Position().Y+sun.MinSize().Height))

	// The captions in the top corner, with the limiting magnitude's last when
	// it is on.
	top := []*canvas.Text{title, when, sun, moon}
	if text, col, ok := s.limitCaption(); ok {
		limit := canvas.NewText(text, col)
		limit.TextSize = 13
		limit.TextStyle = fyne.TextStyle{Bold: col != color.Color(textCol)}
		limit.Move(fyne.NewPos(10, moon.Position().Y+moon.MinSize().Height))
		top = append(top, limit)
	}
	last := top[len(top)-1]

	v := s.view
	facing := canvas.NewText(fmt.Sprintf("Facing %s (%.0f°), altitude %.0f°, field of view %.0f°",
		CompassName(v.Az), v.Az, v.Alt, v.FOV), textCol)
	facing.TextSize = 13
	facing.Move(fyne.NewPos(10, size.Height-facing.MinSize().Height-26))

	hint := canvas.NewText("Drag to look around. Scroll to zoom. Click a star, constellation, planet, Messier object, the Sun or the Moon to identify it.", textCol)
	hint.TextSize = 12
	hint.Move(fyne.NewPos(10, size.Height-hint.MinSize().Height-6))

	card, ring := r.selectionObjects(&p)

	// Planet names are placed first, then star names, and the constellation
	// names work round them. All keep off the text already there and the names
	// off the figures' lines.
	var segs []pixelSeg
	if s.showFigures && figureVisibility(s.sunAlt) > 0 {
		segs = visibleFigureSegments(&p, s.figureLines, size)
	}
	eclSegs := []pixelSeg(nil)
	if s.showEcliptic {
		eclSegs = s.eclipticSegments(&p, size)
	}
	taken := append([]fyne.CanvasObject(nil), objs...)
	for _, t := range top {
		taken = append(taken, t)
	}
	taken = append(taken, facing, hint)
	taken = append(taken, card...)
	pl := newPlacer(&p, size, taken, segs)
	objs = append(objs, r.planetNameObjects(&p, pl)...)
	objs = append(objs, r.eclipticLabelObjects(&p, pl)...)
	objs = append(objs, r.fieldLabelObjects(&p, pl)...)
	guideRing, guideLabel := r.guideObjects(&p, pl)
	if guideLabel != nil {
		objs = append(objs, guideLabel)
	}
	// Names of stars and constellations keep off the ecliptic's line too.
	pl.segs = append(pl.segs, eclSegs...)
	if s.showStarNames {
		objs = append(objs, r.starNameObjects(&p, pl)...)
	}
	objs = append(objs, r.messierNameObjects(&p, pl)...)
	if s.showFigures {
		objs = append(objs, r.figureLabelObjects(&p, pl)...)
	}
	s.nameHits = pl.hits

	objs = append(objs, card...)
	if ring != nil {
		objs = append(objs, ring)
	}
	if guideRing != nil {
		objs = append(objs, guideRing)
	}

	// By day the corner captions sit on bright sky, so they get a dark
	// backing to stay readable.
	if day := daylight(s.sunAlt); day > 0 {
		backing := color.NRGBA{R: 0x0a, G: 0x10, B: 0x24, A: uint8(0xc0 * day)}
		topWidth := float32(0)
		for _, t := range top {
			topWidth = max(topWidth, t.MinSize().Width)
		}
		topBox := fyne.NewSize(topWidth+16, last.Position().Y+last.MinSize().Height+2)
		bottom := fyne.NewSize(max(facing.MinSize().Width, hint.MinSize().Width)+16,
			hint.MinSize().Height+facing.MinSize().Height+14)
		objs = append([]fyne.CanvasObject{
			backingRect(backing, fyne.NewPos(2, 2), topBox),
			backingRect(backing, fyne.NewPos(2, size.Height-bottom.Height-2), bottom),
		}, objs...)
	}
	for _, t := range top {
		objs = append(objs, t)
	}
	return append(objs, facing, hint)
}

func backingRect(c color.NRGBA, pos fyne.Position, size fyne.Size) *canvas.Rectangle {
	r := canvas.NewRectangle(c)
	r.CornerRadius = 4
	r.Move(pos)
	r.Resize(size)
	return r
}

// sunCaption says how high the Sun appears and how dark that makes the sky.
// app is the altitude of its centre as it appears and trueAlt is its true
// altitude, which sets the stage of twilight.
func sunCaption(app, trueAlt float64) string {
	stage := astro.Twilight(trueAlt)
	switch {
	case app >= 0:
		return fmt.Sprintf("Sun %.1f° above the horizon", app)
	case stage == "day":
		return "Sun on the horizon, its upper edge still showing"
	}
	return fmt.Sprintf("Sun %.1f° below the horizon: %s", -app, stage)
}

// gridLabelObjects writes the degrees on the grid lines, skipping any label
// that would land on top of one already placed.
func (r *renderer) gridLabelObjects(p *projection) []fyne.CanvasObject {
	w, h := float64(r.size.Width), float64(r.size.Height)
	step := gridStep(r.sky.view.FOV, w)
	var objs []fyne.CanvasObject
	var placed []fyne.Position
	var sizes []fyne.Size

	// Labels are chosen for the picture the right way up, where the horizon
	// is at the bottom, and then turned with it.
	upright := *p
	labels := []gridLabel(nil)
	if p.inverted {
		upright = p.turned()
	}
	labels = gridLabels(gridLines(&upright, step), w, h)
	for _, l := range labels {
		if p.inverted {
			l.x, l.y = w-l.x, h-l.y
		}
		txt := canvas.NewText(l.text, gridTextColour(r.sky.sunAlt))
		txt.TextSize = 12
		ms := txt.MinSize()
		pos := fyne.NewPos(float32(l.x)-ms.Width/2, float32(l.y)-ms.Height/2)
		switch {
		case l.above && p.inverted:
			pos.Y = float32(l.y) + 2
		case l.above:
			pos.Y = float32(l.y) - ms.Height - 2
		case p.inverted:
			pos.X = float32(l.x) - ms.Width
		default:
			pos.X = float32(l.x)
		}
		clash := false
		for i, q := range placed {
			if pos.X < q.X+sizes[i].Width+4 && q.X < pos.X+ms.Width+4 &&
				pos.Y < q.Y+sizes[i].Height && q.Y < pos.Y+ms.Height {
				clash = true
				break
			}
		}
		if clash {
			continue
		}
		placed = append(placed, pos)
		sizes = append(sizes, ms)
		txt.Move(pos)
		objs = append(objs, txt)
	}
	return objs
}

// FormatSite describes a latitude and longitude, e.g. "54.97°N 2.10°W".
func FormatSite(site astro.Site) string {
	ns, ew := "N", "E"
	lat, lon := site.Lat, site.Lon
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%.2f°%s %.2f°%s", lat, ns, lon, ew)
}

// gridTextColour is the grid's degree labels' colour: bluish at night,
// white by day so they stand out against bright sky.
func gridTextColour(sunAlt float64) color.Color {
	c := lerp3([3]float64{float64(gridTextCol.R), float64(gridTextCol.G), float64(gridTextCol.B)}, white, daylight(sunAlt))
	return color.NRGBA{R: uint8(c[0]), G: uint8(c[1]), B: uint8(c[2]), A: 0xff}
}

// onScreen reports whether a disc of radius rad at (x, y) touches a widget of
// the given size.
func onScreen(x, y, rad float64, size fyne.Size) bool {
	return x >= -rad && y >= -rad && x <= float64(size.Width)+rad && y <= float64(size.Height)+rad
}
