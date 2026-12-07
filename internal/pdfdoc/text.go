package pdfdoc

import "strings"

// winAnsi maps the characters outside ASCII and Latin-1 that the printouts
// can need to their WinAnsi codes.
var winAnsi = map[rune]byte{
	'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94,
	'•': 0x95, '–': 0x96, '—': 0x97, '™': 0x99,
}

// stand-ins for what the standard fonts can't show: Greek letters are
// spelled out, as a star's designation is read aloud, and the arcminute and
// arcsecond marks become the apostrophe and quotation mark.
var stand = map[rune]string{
	'α': "alpha", 'β': "beta", 'γ': "gamma", 'δ': "delta", 'ε': "epsilon", 'ζ': "zeta", 'η': "eta", 'θ': "theta",
	'ι': "iota", 'κ': "kappa", 'λ': "lambda", 'μ': "mu", 'ν': "nu", 'ξ': "xi", 'ο': "omicron", 'π': "pi",
	'ρ': "rho", 'σ': "sigma", 'ς': "sigma", 'τ': "tau", 'υ': "upsilon", 'φ': "phi", 'χ': "chi", 'ψ': "psi", 'ω': "omega",
	'Α': "Alpha", 'Β': "Beta", 'Γ': "Gamma", 'Δ': "Delta", 'Ε': "Epsilon", 'Ζ': "Zeta", 'Η': "Eta", 'Θ': "Theta",
	'Ι': "Iota", 'Κ': "Kappa", 'Λ': "Lambda", 'Μ': "Mu", 'Ν': "Nu", 'Ξ': "Xi", 'Ο': "Omicron", 'Π': "Pi",
	'Ρ': "Rho", 'Σ': "Sigma", 'Τ': "Tau", 'Υ': "Upsilon", 'Φ': "Phi", 'Χ': "Chi", 'Ψ': "Psi", 'Ω': "Omega",
	'′': "'", '″': "\"", '−': "-", '\u2005': " ", '\u2009': " ", '\u00a0': " ",
	'ā': "a", 'č': "c", 'ď': "d", 'ě': "e", 'ğ': "g", 'İ': "I", 'ı': "i", 'ř': "r", 'ş': "s", 'Š': "S", 'š': "s", 'ť': "t", 'Ž': "Z", 'ž': "z",
}

// Encode turns s into WinAnsi bytes for the standard fonts. Characters they
// have no glyph for are spelled out where there is a usual way (Greek letters)
// and otherwise become a question mark.
func Encode(s string) []byte {
	var out []byte
	for _, r := range s {
		switch {
		case r < 0x80, r >= 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		default:
			if c, ok := winAnsi[r]; ok {
				out = append(out, c)
			} else if sub, ok := stand[r]; ok {
				out = append(out, sub...)
			} else {
				out = append(out, '?')
			}
		}
	}
	return out
}

// Widths of Helvetica and Helvetica-Bold from the Adobe font metrics, in
// thousandths of the size, for the characters from space (32) to tilde (126).
var helvetica = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

var helveticaBold = [95]int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
	975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
	333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611,
	611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
}

// latinBase gives the letter whose width an accented Latin-1 letter shares.
var latinBase = map[rune]rune{}

func init() {
	for base, set := range map[rune]string{
		'A': "ÀÁÂÃÄÅ", 'C': "Ç", 'E': "ÈÉÊË", 'I': "ÌÍÎÏ", 'N': "Ñ", 'O': "ÒÓÔÕÖØ", 'U': "ÙÚÛÜ", 'Y': "Ý",
		'a': "àáâãäå", 'c': "ç", 'e': "èéêë", 'i': "ìíîï", 'n': "ñ", 'o': "òóôõöø", 'u': "ùúûü", 'y': "ýÿ",
	} {
		for _, r := range set {
			latinBase[r] = base
		}
	}
}

func glyphWidth(b byte, bold bool) int {
	table := &helvetica
	if bold {
		table = &helveticaBold
	}
	switch {
	case b >= 32 && b <= 126:
		return table[b-32]
	case b == 0x92 || b == 0x91:
		if bold {
			return 278
		}
		return 222
	case b == 0x93 || b == 0x94:
		if bold {
			return 500
		}
		return 333
	case b == 0x96:
		return 556
	case b == 0x97 || b == 0x85:
		return 1000
	case b == 0x95:
		return 350
	case b == 0xB0:
		return 400
	case b == 0xB1 || b == 0xD7:
		return 584
	case b == 0xB7:
		return 278
	case b == 0xB2 || b == 0xB3 || b == 0xB9:
		return 333
	}
	if base, ok := latinBase[rune(b)]; ok {
		return glyphWidth(byte(base), bold)
	}
	return 556
}

// Width is how wide s is when set in Helvetica (Helvetica-Bold if bold) at the
// given size, in points.
func Width(s string, size float64, bold bool) float64 {
	total := 0
	for _, b := range Encode(s) {
		total += glyphWidth(b, bold)
	}
	return float64(total) * size / 1000
}

// Wrap breaks s into lines no wider than width, at spaces. A word wider than
// the line is broken wherever it fits. It always returns at least one line.
func Wrap(s string, size float64, bold bool, width float64) []string {
	var lines []string
	line := ""
	flush := func() {
		lines = append(lines, line)
		line = ""
	}
	for _, word := range strings.Fields(s) {
		for Width(word, size, bold) > width && len([]rune(word)) > 1 {
			// Break a word that can't fit on any line.
			if line != "" {
				flush()
			}
			rs := []rune(word)
			n := 1
			for n < len(rs) && Width(string(rs[:n+1]), size, bold) <= width {
				n++
			}
			lines = append(lines, string(rs[:n]))
			word = string(rs[n:])
		}
		switch {
		case line == "":
			line = word
		case Width(line+" "+word, size, bold) <= width:
			line += " " + word
		default:
			flush()
			line = word
		}
	}
	if line != "" || len(lines) == 0 {
		flush()
	}
	return lines
}
