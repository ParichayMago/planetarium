package skyview

import (
	"image"
	"math"
)

// The Moon's light scattered in the atmosphere brightens the sky and hides
// faint stars. The brightness follows Krisciunas and Schaefer (1991,
// PASP 103, 1033): it depends on how much of the Moon is lit, how high it is
// (low it is dimmed by the air it shines through) and how far the sky patch is
// from it, and is greatest close to the Moon and, for the sky, near the
// horizon.

const (
	darkSkyNL    = 79.0 // brightness of a moonless dark sky, nanolamberts (V = 21.6)
	extinctionK  = 0.172
	limitPerMag  = 0.8 // naked-eye limiting magnitude lost per magnitude of sky brightening
	moonSkyLimit = 1.5 // see keyframe.starLimit: a star fades out this far fainter than the limit
)

// moonSky is the colour a sky tends to as moonlight grows.
var moonSky = [3]float64{0x34, 0x50, 0x86}

const (
	scatterSteps = 512
	airSteps     = 256
)

var (
	scatterTable [scatterSteps + 1]float64 // f(rho) by cos(rho) from -1 to 1
	skyAirTable  [airSteps + 1]float64     // 1 - 10^(-0.4 k X) by cos(zenith distance) from 0 to 1
)

func init() {
	for i := range scatterTable {
		c := -1 + 2*float64(i)/scatterSteps
		rho := math.Acos(c) * 180 / math.Pi
		scatterTable[i] = math.Pow(10, 5.36)*(1.06+c*c) + math.Pow(10, 6.15-rho/40)
	}
	for i := range skyAirTable {
		skyAirTable[i] = 1 - math.Pow(10, -0.4*extinctionK*airmass(float64(i)/airSteps))
	}
}

// airmass is the amount of air looked through at a zenith distance with the
// given cosine, which stays finite at the horizon (Rozenberg).
func airmass(cosZ float64) float64 {
	c := math.Max(0, cosZ)
	return 1 / (c + 0.025*math.Exp(-11*c))
}

func lookup(table []float64, x float64) float64 {
	x = clamp01(x) * float64(len(table)-1)
	i := int(x)
	if i >= len(table)-1 {
		return table[len(table)-1]
	}
	f := x - float64(i)
	return table[i]*(1-f) + table[i+1]*f
}

// moonlight is the brightening of the sky by the Moon at one moment.
type moonlight struct {
	dir  [3]float64 // where the Moon appears
	peak float64    // moonlight scattered, nanolamberts, before the scattering and airmass factors of the sky patch
}

// newMoonlight works out how much light the Moon puts into the sky. It is nil
// when there is none to speak of: the Moon is down, or the Sun is up or
// bright enough in twilight that the Moon makes no difference.
func newMoonlight(dir [3]float64, appAlt, phase, sunAlt float64) *moonlight {
	alpha := phase
	// Moonlight is dimmed by the air it crosses, and goes out as it sets.
	moonShine := math.Pow(10, -0.4*(3.84+0.026*alpha+4e-9*alpha*alpha*alpha*alpha)) *
		math.Pow(10, -0.4*extinctionK*airmass(math.Sin(appAlt*math.Pi/180))) *
		smoothstep(-1.5, 0.5, appAlt)
	// The Sun swamps it, fully by the end of civil twilight.
	night := 1 - smoothstep(-14, -4, sunAlt)
	peak := moonShine * night
	if peak < 1e-7 {
		return nil
	}
	return &moonlight{dir: dir, peak: peak}
}

// brightness is the moonlight in the sky in direction d, in nanolamberts.
func (m *moonlight) brightness(d [3]float64) float64 {
	cosRho := d[0]*m.dir[0] + d[1]*m.dir[1] + d[2]*m.dir[2]
	f := lookup(scatterTable[:], (cosRho+1)/2)
	return f * m.peak * lookup(skyAirTable[:], d[2])
}

// skyV converts a sky brightness in nanolamberts to V magnitudes per square
// arcsecond.
func skyV(nl float64) float64 { return (20.7233 - math.Log(nl/34.08)) / 0.92104 }

// darkSkyV is the moonless dark sky in V magnitudes per square arcsecond.
var darkSkyV = skyV(darkSkyNL)

// limitingMag is the faintest star a keen eye sees in a sky of the given
// brightness, with the moonless dark sky at the usual 6.5.
func limitingMag(nl float64) float64 {
	return faintLimit - limitPerMag*math.Max(0, darkSkyV-skyV(nl))
}

// starLimit is the magnitude at which a star in direction d has faded out
// completely, because of the Moon.
func (m *moonlight) starLimit(d [3]float64) float64 {
	return limitingMag(darkSkyNL+m.brightness(d)) + moonSkyLimit
}

// lift is how far the sky in direction d moves towards moonSky.
func (m *moonlight) lift(d [3]float64) float64 {
	return clamp01(math.Log10(1+m.brightness(d)/darkSkyNL) / 1.5)
}

// starFadeAt is how visible a star of magnitude mag is when it fades out at
// the given limit magnitude.
func starFadeAt(mag, limit float64) float64 { return clamp01((limit - mag) / 1.5) }

// drawHalo adds a soft glow of the given colour around (cx, cy).
func drawHalo(img *image.RGBA, cx, cy, reach, strength float64, col [3]float64, above func(x, y float64) float64) {
	x0, x1 := int(math.Floor(cx-reach)), int(math.Ceil(cx+reach))
	y0, y1 := int(math.Floor(cy-reach)), int(math.Ceil(cy+reach))
	b := img.Bounds()
	for y := max(y0, b.Min.Y); y <= min(y1, b.Max.Y-1); y++ {
		for x := max(x0, b.Min.X); x <= min(x1, b.Max.X-1); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			a := strength * math.Pow(clamp01(1-d/reach), 2.2) * above(float64(x)+0.5, float64(y)+0.5)
			if a <= 0 {
				continue
			}
			i := y*img.Stride + 4*x
			for c := 0; c < 3; c++ {
				old := float64(img.Pix[i+c])
				img.Pix[i+c] = uint8(old + (col[c]-old)*a)
			}
		}
	}
}

// liftCell is the spacing in pixels of the grid on which the moonlit sky is
// worked out; it varies smoothly, so the pixels between are interpolated.
const liftCell = 8

// liftGrid holds lift() sampled on a coarse grid over the picture.
type liftGrid struct {
	nx   int
	vals []float64
}

func newLiftGrid(m *moonlight, p *projection, w, h int) *liftGrid {
	nx, ny := (w+liftCell-1)/liftCell+2, (h+liftCell-1)/liftCell+2
	g := &liftGrid{nx: nx, vals: make([]float64, nx*ny)}
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			// Nodes sit at the corners of cells whose edges are at multiples of liftCell.
			u := p.unproject(float64(i*liftCell), float64(j*liftCell))
			g.vals[j*nx+i] = m.lift(u)
		}
	}
	return g
}

// at returns the lift for the pixel in column x and row y.
func (g *liftGrid) at(x, y int) float64 {
	fx, fy := (float64(x)+0.5)/liftCell, (float64(y)+0.5)/liftCell
	i, j := int(fx), int(fy)
	tx, ty := fx-float64(i), fy-float64(j)
	v := g.vals
	a := v[j*g.nx+i]*(1-tx) + v[j*g.nx+i+1]*tx
	b := v[(j+1)*g.nx+i]*(1-tx) + v[(j+1)*g.nx+i+1]*tx
	return a*(1-ty) + b*ty
}
