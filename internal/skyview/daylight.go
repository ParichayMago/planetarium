package skyview

import (
	"image"
	"image/color"
	"math"
	"sort"

	"planetarium/internal/astro"
)

// keyframe ties a Sun altitude (degrees) to how the sky looks then.
type keyframe struct {
	sunAlt float64
	sky    [3]float64 // colour overhead
	// starLimit is the magnitude below which stars have faded out; faintLimit+1.5
	// at night leaves the night-time stars untouched.
	starLimit float64
}

// Sun altitudes at and above the first keyframe look like full night; at and
// above the last, full day. In between everything is interpolated.
var skyKeys = []keyframe{
	{-18, [3]float64{0x0a, 0x10, 0x24}, faintLimit + 1.5},
	{-15, [3]float64{0x0c, 0x14, 0x2d}, 6.5},
	{-12, [3]float64{0x10, 0x1a, 0x38}, 4.5},
	{-9, [3]float64{0x17, 0x26, 0x4c}, 2.8},
	{-6, [3]float64{0x22, 0x3a, 0x6c}, 1.5},
	{-3, [3]float64{0x30, 0x52, 0x8e}, 0.3},
	{0, [3]float64{0x3c, 0x66, 0xa6}, -1.2},
	{8, [3]float64{0x4a, 0x88, 0xd8}, -3},
}

var (
	dayGround   = [3]float64{0x2c, 0x34, 0x28}
	hazeColour  = [3]float64{0xb4, 0xd2, 0xf2}
	dayHorizon  = [3]float64{0xe8, 0xf0, 0xff}
	white       = [3]float64{0xff, 0xff, 0xff}
	sunColour   = [3]float64{0xff, 0xf4, 0xc8}
	sunLabelCol = color.NRGBA{R: 0xff, G: 0xf0, B: 0xb0, A: 0xff}

	moonSurface = [3]float64{0xec, 0xe8, 0xd8}
	earthshine  = [3]float64{0x3c, 0x46, 0x5a}
	moonLabel   = color.NRGBA{R: 0xe8, G: 0xe8, B: 0xf4, A: 0xff}
)

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func lerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)}
}

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }

func smoothstep(lo, hi, x float64) float64 {
	t := clamp01((x - lo) / (hi - lo))
	return t * t * (3 - 2*t)
}

// frame interpolates the keyframes at a Sun altitude.
func frame(sunAlt float64) keyframe {
	k := skyKeys
	if sunAlt <= k[0].sunAlt {
		return k[0]
	}
	if sunAlt >= k[len(k)-1].sunAlt {
		return k[len(k)-1]
	}
	i := sort.Search(len(k), func(i int) bool { return k[i].sunAlt > sunAlt })
	a, b := k[i-1], k[i]
	t := (sunAlt - a.sunAlt) / (b.sunAlt - a.sunAlt)
	return keyframe{sunAlt, lerp3(a.sky, b.sky, t), lerp(a.starLimit, b.starLimit, t)}
}

// skyColourAt is the colour of the sky overhead for a Sun altitude.
func skyColourAt(sunAlt float64) [3]float64 { return frame(sunAlt).sky }

// starFade is how visible a star of magnitude mag is against the sky for a
// Sun altitude: 1 is unaffected and 0 is lost in the glare.
func starFade(mag, sunAlt float64) float64 {
	return clamp01((frame(sunAlt).starLimit - mag) / 1.5)
}

// daylight is 0 when the sky is dark enough for light text and lines to read
// well against it and 1 when it is bright enough that they need help.
func daylight(sunAlt float64) float64 { return clamp01((sunAlt + 6) / 6) }

// groundAt is the colour of the ground for a Sun altitude.
func groundAt(sunAlt float64) [3]float64 {
	return lerp3(groundColour, dayGround, smoothstep(-9, 3, sunAlt))
}

// SunAltitude returns the altitude of the Sun's centre in degrees at the
// displayed time and place.
func (s *Sky) SunAltitude() float64 { return s.sunAlt }

// pinTop returns how far down the screen, in pixels, to move a disc drawn at
// radius rad instead of its true radius trueRad so that, near the horizon,
// its upper edge stays where the real one is: that edge is what sunrise,
// sunset, moonrise and moonset are timed by. The shift fades out by 3° up,
// where a disc is simply centred. alt is the altitude of the centre.
func pinTop(rad, trueRad, alt float64) float64 {
	return (rad - trueRad) * clamp01(1-alt/3)
}

// sunOnScreen places the Sun in the projection p: the centre and radius in
// pixels, no smaller than minRad. It is false when the Sun is out of the
// projection or too far below the horizon to show.
func (s *Sky) sunOnScreen(p *projection, minRad float64) (x, y, rad float64, ok bool) {
	if s.sunApp <= -astro.SunRadius-0.3 {
		return 0, 0, 0, false
	}
	x, y, ok = p.project(s.sunDir)
	if !ok {
		return 0, 0, 0, false
	}
	// Pixels per degree here, from a point a little higher up.
	up := math.Asin(s.sunDir[2])*180/math.Pi + 0.5
	az := math.Atan2(s.sunDir[0], s.sunDir[1]) * 180 / math.Pi
	trueRad := 0.0
	if x2, y2, ok := p.project(direction(up, az)); ok {
		trueRad = astro.SunRadius * math.Hypot(x2-x, y2-y) / 0.5
	}
	rad = math.Max(minRad, trueRad)
	return x, y + pinTop(rad, trueRad, s.sunApp), rad, true
}

// drawSun paints the Sun as a pale disc with a glow. It is drawn a little
// larger than its true half-degree so it can be found at wide fields of view.
// above gives how much of a pixel is above the horizon, so that a setting Sun
// is cut off by it.
func drawSun(img *image.RGBA, cx, cy, rad, glow float64, above func(x, y float64) float64) {
	reach := rad * 6
	x0, x1 := int(math.Floor(cx-reach)), int(math.Ceil(cx+reach))
	y0, y1 := int(math.Floor(cy-reach)), int(math.Ceil(cy+reach))
	b := img.Bounds()
	for y := max(y0, b.Min.Y); y <= min(y1, b.Max.Y-1); y++ {
		for x := max(x0, b.Min.X); x <= min(x1, b.Max.X-1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			cov := math.Min(1, rad+0.5-d)
			if halo := glow * math.Pow(clamp01(1-d/reach), 2.5); halo > cov {
				cov = halo
			}
			if cov <= 0 {
				continue
			}
			cov *= above(float64(x)+0.5, float64(y)+0.5)
			i := y*img.Stride + 4*x
			for c := 0; c < 3; c++ {
				old := float64(img.Pix[i+c])
				img.Pix[i+c] = uint8(old + (sunColour[c]-old)*cov)
			}
		}
	}
}
