// Package skyview draws the whole visible sky as a Fyne widget.
package skyview

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

const (
	margin     = 40.0 // pixels between the horizon circle and the widget edge
	faintLimit = 6.5  // magnitude at which stars are barely drawn
)

var (
	background = color.NRGBA{R: 0x05, G: 0x06, B: 0x0a, A: 0xff}
	skyColour  = color.NRGBA{R: 0x0a, G: 0x10, B: 0x24, A: 0xff}
	horizonCol = color.NRGBA{R: 0x6a, G: 0x8f, B: 0xc8, A: 0xff}
	gridCol    = color.NRGBA{R: 0x2a, G: 0x3a, B: 0x5c, A: 0xff}
	northCol   = color.NRGBA{R: 0xff, G: 0x7a, B: 0x6a, A: 0xff}
	compassCol = color.NRGBA{R: 0xd8, G: 0xe4, B: 0xff, A: 0xff}
	minorCol   = color.NRGBA{R: 0x8a, G: 0x9a, B: 0xbb, A: 0xff}
	textCol    = color.NRGBA{R: 0xb0, G: 0xbc, B: 0xd4, A: 0xff}
)

// Sky is a widget showing the stars above the horizon for a site and time.
// The view looks straight up: the zenith is at the centre, north at the top
// and east on the left, as on a paper star chart held overhead.
type Sky struct {
	widget.BaseWidget

	stars []catalog.Star
	site  astro.Site
	label string
	loc   *time.Location // zone the caption shows the time in
	when  time.Time
}

// New returns a sky for the given stars and place. label names the place and
// loc is the time zone in which the time is displayed.
func New(stars []catalog.Star, site astro.Site, label string, loc *time.Location, when time.Time) *Sky {
	s := &Sky{stars: stars, site: site, label: label, loc: loc, when: when}
	s.ExtendBaseWidget(s)
	return s
}

// SetTime changes the moment shown and redraws.
func (s *Sky) SetTime(t time.Time) {
	s.when = t
	s.Refresh()
}

// Project places an altitude and azimuth (degrees) on a disc whose radius is
// 1 at the horizon and 0 at the zenith, using a stereographic projection.
// The result is in screen orientation relative to the centre: x grows to the
// right, y grows downward.
func Project(alt, az float64) (x, y float64) {
	r := math.Tan((90 - alt) * math.Pi / 360)
	a := az * math.Pi / 180
	return -r * math.Sin(a), -r * math.Cos(a)
}

// StarRadius returns the dot radius in pixels for a visual magnitude.
func StarRadius(mag float64) float32 {
	r := 0.8 + (faintLimit-mag)*0.55
	return float32(math.Max(0.8, r))
}

func starColour(mag float64) color.NRGBA {
	b := 0.45 + 0.55*math.Min(1, math.Max(0, (faintLimit-mag)/4.5))
	v := uint8(255 * b)
	return color.NRGBA{R: v, G: v, B: v, A: 0xff}
}

func (s *Sky) CreateRenderer() fyne.WidgetRenderer {
	return &renderer{sky: s}
}

type renderer struct {
	sky     *Sky
	size    fyne.Size
	objects []fyne.CanvasObject
}

func (r *renderer) MinSize() fyne.Size           { return fyne.NewSize(480, 480) }
func (r *renderer) Destroy()                     {}
func (r *renderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *renderer) Layout(size fyne.Size)        { r.size = size; r.rebuild() }
func (r *renderer) Refresh()                     { r.rebuild(); canvas.Refresh(r.sky) }

func (r *renderer) rebuild() {
	size := r.size
	cx, cy := size.Width/2, size.Height/2
	radius := float32(math.Min(float64(size.Width), float64(size.Height)))/2 - margin
	if radius < 10 {
		radius = 10
	}
	at := func(x, y float64) fyne.Position {
		return fyne.NewPos(cx+float32(x)*radius, cy+float32(y)*radius)
	}

	objs := make([]fyne.CanvasObject, 0, 5200)

	bg := canvas.NewRectangle(background)
	bg.Resize(size)
	objs = append(objs, bg)

	disc := canvas.NewCircle(skyColour)
	disc.StrokeColor = horizonCol
	disc.StrokeWidth = 2
	disc.Move(fyne.NewPos(cx-radius, cy-radius))
	disc.Resize(fyne.NewSize(2*radius, 2*radius))
	objs = append(objs, disc)

	for _, alt := range []float64{30, 60} {
		x, _ := Project(alt, 90)
		rr := float32(-x) * radius
		ring := canvas.NewCircle(color.Transparent)
		ring.StrokeColor = gridCol
		ring.StrokeWidth = 1
		ring.Move(fyne.NewPos(cx-rr, cy-rr))
		ring.Resize(fyne.NewSize(2*rr, 2*rr))
		objs = append(objs, ring)
	}

	objs = append(objs, r.compass(cx, cy, radius, at)...)
	objs = append(objs, r.starDots(at)...)
	objs = append(objs, r.captions(size)...)
	r.objects = objs
}

func (r *renderer) compass(cx, cy, radius float32, at func(x, y float64) fyne.Position) []fyne.CanvasObject {
	var objs []fyne.CanvasObject
	names := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	for i, name := range names {
		az := float64(i) * 45
		major := i%2 == 0
		x, y := Project(0, az)
		inner, outer := 1.0, 1.04
		if major {
			outer = 1.07
		}
		line := canvas.NewLine(horizonCol)
		line.StrokeWidth = 2
		line.Position1 = at(x*inner, y*inner)
		line.Position2 = at(x*outer, y*outer)
		objs = append(objs, line)

		col, textSize := color.Color(minorCol), float32(13)
		if major {
			col, textSize = compassCol, 20
		}
		if i == 0 {
			col = northCol
		}
		txt := canvas.NewText(name, col)
		txt.TextSize = textSize
		txt.TextStyle = fyne.TextStyle{Bold: major}
		ms := txt.MinSize()
		lx, ly := x*1.0, y*1.0
		offset := float32(12)
		if major {
			offset = 16
		}
		p := at(lx, ly)
		dx, dy := float32(x), float32(y)
		p.X += dx*(offset+8) - ms.Width/2
		p.Y += dy*(offset+8) - ms.Height/2
		txt.Move(p)
		objs = append(objs, txt)
	}
	return objs
}

func (r *renderer) starDots(at func(x, y float64) fyne.Position) []fyne.CanvasObject {
	s := r.sky
	jd := astro.JulianDate(s.when)
	lst := astro.LST(jd, s.site.Lon)
	objs := make([]fyne.CanvasObject, 0, len(s.stars)/2+1)
	for _, st := range s.stars {
		ra, dec := astro.Precess(st.RA, st.Dec, jd)
		alt, az := astro.Horizontal(ra, dec, lst, s.site.Lat)
		if alt < 0 {
			continue
		}
		x, y := Project(alt, az)
		c := canvas.NewCircle(starColour(st.Mag))
		rad := StarRadius(st.Mag)
		p := at(x, y)
		c.Position1 = fyne.NewPos(p.X-rad, p.Y-rad)
		c.Position2 = fyne.NewPos(p.X+rad, p.Y+rad)
		objs = append(objs, c)
	}
	return objs
}

func (r *renderer) captions(size fyne.Size) []fyne.CanvasObject {
	s := r.sky
	title := canvas.NewText(s.label, compassCol)
	title.TextSize = 15
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Move(fyne.NewPos(10, 6))

	when := canvas.NewText(s.when.In(s.loc).Format("Mon 2 Jan 2006, 15:04 MST"), textCol)
	when.TextSize = 13
	when.Move(fyne.NewPos(10, 6+title.MinSize().Height))

	hint := canvas.NewText("Looking straight up: north at top, east at left. Rim is the horizon.", textCol)
	hint.TextSize = 12
	hint.Move(fyne.NewPos(10, size.Height-hint.MinSize().Height-6))
	return []fyne.CanvasObject{title, when, hint}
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
