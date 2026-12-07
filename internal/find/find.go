// Package find looks things up by name: stars by proper name, Bayer letter,
// Flamsteed number, HR or HD number, constellations by name or abbreviation,
// Messier objects by number, NGC number or name, the planets, and the Sun and
// Moon.
package find

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"planetarium/internal/astro"
	"planetarium/internal/catalog"
)

// Kind says what a Match is.
type Kind int

const (
	Star Kind = iota
	Constellation
	Sun
	Moon
	Planet
	Messier
)

// order says how kinds rank among matches of the same quality: the Sun, Moon
// and planets first, then constellations, then Messier objects, then stars.
func (k Kind) order() int {
	switch k {
	case Planet:
		return 5
	case Moon:
		return 4
	case Sun:
		return 3
	case Constellation:
		return 2
	case Messier:
		return 1
	}
	return 0
}

// Match is one thing a query can mean.
type Match struct {
	Kind  Kind
	Index int    // into the stars (Star), constellation names (Constellation) or Messier objects (Messier) the Index was built from, or the planet's number (Planet)
	Label string // how to refer to it: "Mizar", "α Lyrae", "Lyra"
	tier  int    // 0 exact, 1 prefix, 2 contained
	mag   float64
	rank  int
}

// Index finds things by name.
type Index struct {
	stars []catalog.Star
	cons  []catalog.ConstellationName

	messier   []catalog.Messier
	byMessier map[int]int    // Messier number to object
	byNGC     map[string]int // "ngc 224" to object

	proper   []int            // stars that have a proper name
	byKey    map[string][]int // designation keys to stars
	byHR     map[int]int
	byHD     map[int]int
	conAbbr  map[string]string // normalised abbreviation or genitive to abbreviation
	genitive map[string]string // abbreviation to genitive, as written
}

var greekFull = map[string]string{
	"Alp": "alpha", "Bet": "beta", "Gam": "gamma", "Del": "delta", "Eps": "epsilon", "Zet": "zeta",
	"Eta": "eta", "The": "theta", "Iot": "iota", "Kap": "kappa", "Lam": "lambda", "Mu": "mu",
	"Nu": "nu", "Xi": "xi", "Omi": "omicron", "Pi": "pi", "Rho": "rho", "Sig": "sigma",
	"Tau": "tau", "Ups": "upsilon", "Phi": "phi", "Chi": "chi", "Psi": "psi", "Ome": "omega",
}

var greekSymbol = map[string]string{
	"α": "alpha", "β": "beta", "γ": "gamma", "δ": "delta", "ε": "epsilon", "ζ": "zeta",
	"η": "eta", "θ": "theta", "ι": "iota", "κ": "kappa", "λ": "lambda", "μ": "mu",
	"ν": "nu", "ξ": "xi", "ο": "omicron", "π": "pi", "ρ": "rho", "σ": "sigma", "ς": "sigma",
	"τ": "tau", "υ": "upsilon", "φ": "phi", "χ": "chi", "ψ": "psi", "ω": "omega",
}

// greekQuery maps what a person might type for a Greek letter to its full name.
var greekQuery = map[string]string{}

func init() {
	for abbr, full := range greekFull {
		greekQuery[strings.ToLower(abbr)] = full
		greekQuery[full] = full
	}
	greekQuery["omikron"], greekQuery["ypsilon"] = "omicron", "upsilon"
}

var normaliser = strings.NewReplacer(
	"¹", "1", "²", "2", "³", "3", "⁴", "4", "⁵", "5", "⁶", "6", "⁷", "7", "⁸", "8", "⁹", "9", "⁰", "0",
	"ö", "o", "ó", "o", "ô", "o", "ò", "o", "é", "e", "è", "e", "ê", "e", "ë", "e", "á", "a", "à", "a",
	"â", "a", "ä", "a", "ã", "a", "ā", "a", "í", "i", "î", "i", "ï", "i", "ú", "u", "û", "u", "ü", "u",
	"ñ", "n", "ç", "c", "'", "", "’", "", "´", "", ".", " ", ",", " ", "-", " ", "_", " ",
)

// norm lower-cases a query or a name, takes the accents off, writes Greek
// letters out and squeezes the spaces.
func norm(s string) string {
	s = normaliser.Replace(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if g, ok := greekSymbol[string(r)]; ok {
			b.WriteString(g)
		} else {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// NewIndex indexes stars, whose proper names must already be attached, and
// the constellations, whose order the Matches refer back to.
func NewIndex(stars []catalog.Star, cons []catalog.ConstellationName) *Index {
	ix := &Index{
		stars: stars, cons: cons,
		byKey: map[string][]int{}, byHR: map[int]int{}, byHD: map[int]int{},
		conAbbr: map[string]string{}, genitive: map[string]string{},
	}
	for _, c := range cons {
		ix.conAbbr[norm(c.Abbr)] = c.Abbr
		ix.conAbbr[norm(c.Genitive)] = c.Abbr
		ix.genitive[c.Abbr] = c.Genitive
	}
	for i, st := range stars {
		ix.byHR[st.HR] = i
		if st.HD != 0 {
			if j, ok := ix.byHD[st.HD]; !ok || st.Mag < stars[j].Mag {
				ix.byHD[st.HD] = i
			}
		}
		if st.Proper != "" {
			ix.proper = append(ix.proper, i)
		}
		if st.Con == "" {
			continue
		}
		con := norm(st.Con)
		if st.Flam != 0 {
			ix.add(fmt.Sprintf("%d %s", st.Flam, con), i)
		}
		if st.Bayer != "" {
			letter, digits := splitDigits(st.Bayer)
			name := greekFull[letter]
			ix.add(name+digits+" "+con, i)
			if digits != "" {
				ix.add(name+" "+con, i)
			}
		}
	}
	return ix
}

// SetMessier teaches the index the Messier objects, which Matches refer back to
// by their position in objs. They are found by number (M31, Messier 31), by NGC
// or IC number (NGC 224) and by name (Andromeda Galaxy).
func (ix *Index) SetMessier(objs []catalog.Messier) {
	ix.messier = objs
	ix.byMessier, ix.byNGC = map[int]int{}, map[string]int{}
	for i, m := range objs {
		ix.byMessier[m.Number] = i
		for _, k := range ngcKeys(m.Desig) {
			ix.byNGC[k] = i
		}
	}
}

// ngcKeys turns a designation such as "NGC 224" or "NGC 5194/5" into the keys
// it is found by, here "ngc 224" and "ngc 5194", "ngc 5195". Others, such as
// "WN 4", have none.
func ngcKeys(desig string) []string {
	cat, rest, ok := strings.Cut(strings.ToLower(strings.TrimSpace(desig)), " ")
	if !ok || (cat != "ngc" && cat != "ic") {
		return nil
	}
	first, more, _ := strings.Cut(rest, "/")
	if !isDigits(first) {
		return nil
	}
	keys := []string{cat + " " + first}
	if more != "" && isDigits(more) && len(more) <= len(first) {
		// "5194/5" is 5194 and 5195: the tail replaces the end of the first.
		keys = append(keys, cat+" "+first[:len(first)-len(more)]+more)
	}
	return keys
}

func (ix *Index) add(key string, star int) { ix.byKey[key] = append(ix.byKey[key], star) }

func splitDigits(s string) (letters, digits string) {
	i := strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// Label is how a star is referred to: its proper name, else its Bayer letter
// or Flamsteed number with the constellation, else its HR number.
func (ix *Index) Label(star int) string {
	st := ix.stars[star]
	if st.Proper != "" {
		return st.Proper
	}
	if st.Con != "" {
		con := ix.genitive[st.Con]
		if con == "" {
			con = st.Con
		}
		if l := st.BayerLetter(); l != "" {
			return l + " " + con
		}
		return fmt.Sprintf("%d %s", st.Flam, con)
	}
	return fmt.Sprintf("HR %d", st.HR)
}

var catalogNumber = regexp.MustCompile(`^(hr|hd)\s*(\d+)$`)
var messierNumber = regexp.MustCompile(`^(m|messier)\s*(\d+)$`)
var ngcNumber = regexp.MustCompile(`^(ngc|ic)\s*(\d+)$`)

// Search returns what a query could mean, best first: exact matches before
// prefixes before names that merely contain it, and brighter stars first among
// equals. It is empty when nothing matches.
func (ix *Index) Search(query string) []Match {
	q := norm(query)
	if q == "" {
		return nil
	}
	var out []Match
	seen := map[[2]int]bool{}
	addStar := func(i, tier int) {
		if k := [2]int{int(Star), i}; !seen[k] {
			seen[k] = true
			out = append(out, Match{Kind: Star, Index: i, Label: ix.Label(i), tier: tier, mag: ix.stars[i].Mag})
		}
	}
	addCon := func(i, tier int) {
		if k := [2]int{int(Constellation), i}; !seen[k] {
			seen[k] = true
			out = append(out, Match{Kind: Constellation, Index: i, Label: ix.cons[i].Name, tier: tier, rank: ix.cons[i].Rank})
		}
	}

	addMessier := func(i, tier int) {
		if k := [2]int{int(Messier), i}; !seen[k] {
			seen[k] = true
			out = append(out, Match{Kind: Messier, Index: i, Label: ix.messier[i].Label(), tier: tier, mag: ix.messier[i].Mag})
		}
	}

	addPlanet := func(p astro.Planet, tier int) {
		out = append(out, Match{Kind: Planet, Index: int(p), Label: p.String(), tier: tier})
	}

	switch q {
	case "sun":
		out = append(out, Match{Kind: Sun, Label: "Sun"})
	case "moon":
		out = append(out, Match{Kind: Moon, Label: "Moon"})
	}
	if m := catalogNumber.FindStringSubmatch(q); m != nil {
		n, _ := strconv.Atoi(m[2])
		table := ix.byHR
		if m[1] == "hd" {
			table = ix.byHD
		}
		if i, ok := table[n]; ok {
			addStar(i, 0)
		}
	}
	if m := messierNumber.FindStringSubmatch(q); m != nil {
		n, _ := strconv.Atoi(m[2])
		if i, ok := ix.byMessier[n]; ok {
			addMessier(i, 0)
		}
	}
	if m := ngcNumber.FindStringSubmatch(q); m != nil {
		if i, ok := ix.byNGC[m[1]+" "+strings.TrimLeft(m[2], "0")]; ok {
			addMessier(i, 0)
		}
	}
	for _, i := range ix.designated(q) {
		addStar(i, 0)
	}

	// Names, from exact to contained.
	for tier := 0; tier <= 2; tier++ {
		if tier == 1 && len(out) > 0 {
			break // an exact match is what was meant
		}
		if tier == 2 && (len(q) < 3 || len(out) > 0) {
			break
		}
		for _, i := range ix.proper {
			if nameMatches(norm(ix.stars[i].Proper), q, tier) {
				addStar(i, tier)
			}
		}
		for p := astro.Mercury; p < astro.NumPlanets; p++ {
			if nameMatches(norm(p.String()), q, tier) {
				addPlanet(p, tier)
			}
		}
		for i, m := range ix.messier {
			for _, n := range []string{m.Alt, m.Name()} {
				if n != "" && nameMatches(norm(n), q, tier) {
					addMessier(i, tier)
				}
			}
		}
		for i, c := range ix.cons {
			for _, n := range []string{c.Name, c.Abbr, c.English} {
				if nameMatches(norm(n), q, tier) && (n != c.Abbr || tier == 0) {
					addCon(i, tier)
				}
			}
		}
	}

	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.tier != y.tier {
			return x.tier < y.tier
		}
		if x.Kind != y.Kind {
			return x.Kind.order() > y.Kind.order()
		}
		if x.Kind == Constellation {
			return x.rank < y.rank
		}
		return x.mag < y.mag
	})
	return out
}

func nameMatches(name, q string, tier int) bool {
	switch tier {
	case 0:
		return name == q
	case 1:
		if strings.HasPrefix(name, q) {
			return true
		}
		for _, w := range strings.Fields(name) {
			if strings.HasPrefix(w, q) {
				return true
			}
		}
		return false
	}
	return strings.Contains(name, q)
}

// designated finds stars by a designation: a Flamsteed number or Bayer letter,
// then the constellation as an abbreviation or in the genitive, e.g. "61
// Cygni", "alpha lyr" or "pi 3 ori".
func (ix *Index) designated(q string) []int {
	t := strings.Fields(q)
	if len(t) < 2 {
		return nil
	}
	head, rest := t[0], t[1:]
	letters, digits := splitDigits(head)
	var key string
	if letters == "" && digits != "" { // Flamsteed number
		key = digits
	} else {
		full, ok := greekQuery[letters]
		if !ok {
			return nil
		}
		if digits == "" && len(rest) > 1 && isDigits(rest[0]) { // "pi 3 ori"
			digits, rest = rest[0], rest[1:]
		}
		key = full + digits
	}
	abbr, ok := ix.conAbbr[strings.Join(rest, " ")]
	if !ok {
		return nil
	}
	return ix.byKey[key+" "+norm(abbr)]
}

func isDigits(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}
