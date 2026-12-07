package skyview

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
)

const (
	// catalogueComplete is the magnitude to which the Bright Star Catalogue
	// lists every star. It holds some fainter ones, to its faintest, but only
	// some.
	catalogueComplete = 6.5
	// MinLimitingMagnitude and MaxLimitingMagnitude bound what can be set.
	MinLimitingMagnitude = -2.0
	MaxLimitingMagnitude = 15.0
	// DefaultLimitingMagnitude is what the control starts at.
	DefaultLimitingMagnitude = 4.5
)

// limitLevel says how the limiting magnitude stands against the catalogue.
type limitLevel int

const (
	limitInside   limitLevel = iota // within what the catalogue is complete to
	limitComplete                   // at or past the magnitude it is complete to
	limitAll                        // at or past its faintest star
)

// SetMagnitudeLimit turns the limiting magnitude on or off and redraws. With
// it on, stars fainter than the limit are neither drawn, named nor picked.
func (s *Sky) SetMagnitudeLimit(on bool) {
	s.limitOn = on
	s.Refresh()
}

// MagnitudeLimitOn reports whether the limiting magnitude is applied.
func (s *Sky) MagnitudeLimitOn() bool { return s.limitOn }

// SetLimitingMagnitude sets the faintest magnitude of star drawn when the limit
// is on, held within MinLimitingMagnitude and MaxLimitingMagnitude, and redraws.
func (s *Sky) SetLimitingMagnitude(m float64) {
	s.limitMag = math.Max(MinLimitingMagnitude, math.Min(MaxLimitingMagnitude, m))
	s.Refresh()
}

// LimitingMagnitude is the faintest magnitude of star drawn when the limit is
// on.
func (s *Sky) LimitingMagnitude() float64 { return s.limitMag }

// FaintestStar is the magnitude of the faintest star in the catalogue.
func (s *Sky) FaintestStar() float64 { return s.faintest }

// beyondLimit reports whether a star of this magnitude is fainter than the
// limiting magnitude, when that is on.
func (s *Sky) beyondLimit(mag float64) bool {
	return s.limitOn && mag > s.LimitingMagnitude()+1e-9
}

// guideMagLimit is the faintest star a Messier card gives as a guide: not one
// fainter than the limiting magnitude, which could not be seen.
func (s *Sky) guideMagLimit() float64 {
	if s.limitOn {
		return math.Min(nearStarMag, s.LimitingMagnitude())
	}
	return nearStarMag
}

func (s *Sky) limitLevel() limitLevel {
	m := s.LimitingMagnitude()
	switch {
	case s.faintest > 0 && m >= s.faintest-1e-9:
		return limitAll
	case m >= catalogueComplete-1e-9:
		return limitComplete
	}
	return limitInside
}

// starsWithin counts the stars above the horizon that the limit lets through.
func (s *Sky) starsWithin() int {
	n := 0
	for _, st := range s.visible {
		if !s.beyondLimit(st.mag) {
			n++
		}
	}
	return n
}

// MagnitudeLimitNote says in a sentence what the limiting magnitude shows and,
// when it has reached the catalogue's own limit, that there is no more to see.
// It is empty when the limit is off.
func (s *Sky) MagnitudeLimitNote() string {
	if !s.limitOn {
		return ""
	}
	m := s.LimitingMagnitude()
	switch s.limitLevel() {
	case limitAll:
		return fmt.Sprintf("Magnitude %.1f is at the catalogue's own limit: its faintest star is %.2f, so raising the limit shows nothing more. %s", m, s.faintest, s.countNote())
	case limitComplete:
		return fmt.Sprintf("Magnitude %.1f is at or past where the catalogue is complete (%.1f): it lists only some of the stars between %.1f and %.2f, so the sky is thinner than the real one. %s", m, catalogueComplete, catalogueComplete, s.faintest, s.countNote())
	}
	return fmt.Sprintf("Showing stars to magnitude %.1f. %s", m, s.countNote())
}

func (s *Sky) countNote() string {
	n := s.starsWithin()
	if n == 1 {
		return "1 star above the horizon."
	}
	return fmt.Sprintf("%d stars above the horizon.", n)
}

var (
	limitWarnCol = color.NRGBA{R: 0xf0, G: 0xc0, B: 0x68, A: 0xff}
	limitAllCol  = color.NRGBA{R: 0xff, G: 0x7a, B: 0x6a, A: 0xff}
)

// limitCaption is the line under the other captions that says the limit is on,
// and in a warning colour when it has reached the catalogue's own limit. ok is
// false when the limit is off.
func (s *Sky) limitCaption() (text string, col color.Color, ok bool) {
	if !s.limitOn {
		return "", nil, false
	}
	m := s.LimitingMagnitude()
	switch s.limitLevel() {
	case limitAll:
		return fmt.Sprintf("Stars to magnitude %.1f: CATALOGUE LIMIT, it has nothing fainter than %.2f", m, s.faintest), limitAllCol, true
	case limitComplete:
		return fmt.Sprintf("Stars to magnitude %.1f: catalogue complete only to %.1f, fainter ones are partial", m, catalogueComplete), limitWarnCol, true
	}
	n := s.starsWithin()
	return fmt.Sprintf("Stars to magnitude %.1f (%d above the horizon)", m, n), textCol, true
}

// ParseLimitingMagnitude reads a magnitude as a person types it: "4.5",
// "4.5 mag" or "mag 4.5".
func ParseLimitingMagnitude(text string) (float64, error) {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, w := range []string{"magnitudes", "magnitude", "mag"} {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(t, w), w))
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a magnitude; type the faintest star you can see, e.g. 4.5", text)
	}
	if v < MinLimitingMagnitude || v > MaxLimitingMagnitude {
		return 0, fmt.Errorf("the limiting magnitude can be from %.0f to %.0f, not %g", MinLimitingMagnitude, MaxLimitingMagnitude, v)
	}
	return v, nil
}
