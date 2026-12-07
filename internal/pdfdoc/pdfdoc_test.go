package pdfdoc

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestWidthsAreHelveticas(t *testing.T) {
	for _, c := range []struct {
		s    string
		bold bool
		want float64 // thousandths of the size
	}{
		{" ", false, 278}, {"A", false, 667}, {"a", false, 556}, {"i", false, 222}, {"W", false, 944},
		{"~", false, 584}, {"|", false, 260}, {"@", false, 1015}, {"0", false, 556},
		{"A", true, 722}, {"i", true, 278}, {"W", true, 944}, {"~", true, 584}, {"b", true, 611}, {"r", true, 389},
		{"°", false, 400}, {"é", false, 556}, {"É", false, 667}, {"’", false, 222}, {"’", true, 278},
		{"Hello", false, 722 + 556 + 222 + 222 + 556},
	} {
		if got := Width(c.s, 1000, c.bold); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("width of %q (bold %v) = %v, want %v", c.s, c.bold, got, c.want)
		}
	}
	if got := Width("Hello", 10, false); math.Abs(got-(722+556+222+222+556)/100.0) > 1e-9 {
		t.Errorf("scaling: %v", got)
	}
}

func TestEncodeSpellsOutWhatTheFontsLack(t *testing.T) {
	for in, want := range map[string]string{
		"α Orionis":       "alpha Orionis",
		"π³ Orionis":      "pi\xb3 Orionis",
		"ζ Ursae Majoris": "zeta Ursae Majoris",
		"Bode’s Galaxy":   "Bode\x92s Galaxy",
		"33.2° at 21:00":  "33.2\xb0 at 21:00",
		"71′ × 42′":       "71' \xd7 42'",
		"Boötes":          "Bo\xf6tes",
		"北斗":              "??",
	} {
		if got := string(Encode(in)); got != want {
			t.Errorf("Encode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWrapKeepsLinesInsideTheWidthAndLosesNothing(t *testing.T) {
	text := "Best 61.4° at 21:00, as your window opens, then sinking and a longer tail to wrap"
	for _, width := range []float64{60, 90, 140, 400} {
		lines := Wrap(text, 9, false, width)
		for _, l := range lines {
			if w := Width(l, 9, false); w > width+1e-9 {
				t.Errorf("width %.0f: %q is %.1f wide", width, l, w)
			}
		}
		if got := strings.Join(lines, " "); got != text {
			t.Errorf("width %.0f lost text: %q", width, got)
		}
	}
	if got := Wrap("", 9, false, 100); len(got) != 1 || got[0] != "" {
		t.Errorf("empty text wraps to %q", got)
	}
	// A word wider than the line is broken rather than overflowing.
	long := Wrap("Supercalifragilisticexpialidocious", 10, false, 50)
	if len(long) < 2 {
		t.Fatalf("%q", long)
	}
	for _, l := range long {
		if Width(l, 10, false) > 50 {
			t.Errorf("%q is too wide", l)
		}
	}
	if strings.Join(long, "") != "Supercalifragilisticexpialidocious" {
		t.Errorf("%q", long)
	}
}

// checkStructure reads a PDF back as a viewer would: the header, the
// cross-reference table pointing at each object, stream lengths, the page tree.
func checkStructure(t *testing.T, pdf []byte) (pages int) {
	t.Helper()
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatal("not framed as a PDF")
	}
	sx := bytes.LastIndex(pdf, []byte("startxref\n"))
	var xrefAt int
	if _, err := fmt.Sscanf(string(pdf[sx:]), "startxref\n%d\n", &xrefAt); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf[xrefAt:], []byte("xref\n0 ")) {
		t.Fatalf("startxref %d does not point at the table", xrefAt)
	}
	lines := strings.Split(string(pdf[xrefAt:]), "\n")
	var n int
	fmt.Sscanf(lines[1], "0 %d", &n)
	if lines[2] != "0000000000 65535 f " {
		t.Errorf("free entry %q", lines[2])
	}
	for i := 1; i < n; i++ {
		var off, gen int
		var kind string
		if _, err := fmt.Sscanf(lines[2+i], "%d %d %s", &off, &gen, &kind); err != nil || kind != "n" {
			t.Fatalf("entry %d %q: %v", i, lines[2+i], err)
		}
		if want := fmt.Sprintf("%d 0 obj\n", i); !bytes.HasPrefix(pdf[off:], []byte(want)) {
			t.Fatalf("object %d is not at offset %d", i, off)
		}
		if !bytes.Contains(pdf[off:min(off+4000000, len(pdf))], []byte("endobj\n")) {
			t.Errorf("object %d never ends", i)
		}
	}
	if !strings.Contains(string(pdf), fmt.Sprintf("/Size %d", n)) {
		t.Errorf("trailer size is not %d", n)
	}
	// Each stream is as long as it says.
	for _, m := range regexp.MustCompile(`<< /Length (\d+) >>\nstream\n`).FindAllSubmatchIndex(pdf, -1) {
		length, _ := strconv.Atoi(string(pdf[m[2]:m[3]]))
		end := m[1] + length
		if !bytes.HasPrefix(pdf[end:], []byte("endstream\nendobj")) {
			t.Errorf("stream at %d is not %d bytes long", m[1], length)
		}
	}
	m := regexp.MustCompile(`/Count (\d+)`).FindSubmatch(pdf)
	pages, _ = strconv.Atoi(string(m[1]))
	if got := len(regexp.MustCompile(`/Type /Page /`).FindAll(pdf, -1)); got != pages {
		t.Errorf("%d page objects, /Count %d", got, pages)
	}
	return pages
}

func TestDocumentIsWellFormed(t *testing.T) {
	d := New(A4Long, A4Short)
	d.Title = "Observing list"
	for i := 0; i < 3; i++ {
		p := d.AddPage()
		p.Text(36, 50, 18, true, 0, fmt.Sprintf("Page %d (a) \\ b) with ° and α", i+1))
		p.TextRight(800, 70, 9, false, 0.4, "right")
		p.Line(36, 80, 800, 80, 0.5, 0)
		p.Rect(36, 90, 10, 10, 0.7, 0)
	}
	pdf := d.Bytes()
	if got := checkStructure(t, pdf); got != 3 || d.Pages() != 3 {
		t.Errorf("%d pages", got)
	}
	s := string(pdf)
	for _, want := range []string{
		"/MediaBox [0 0 841.89 595.28]",
		`(Page 1 \(a\) \\ b\) with \260 and alpha) Tj`,
		"36.00 545.28 Td", // the baseline 50pt down a 595.28pt page
		"36.00 515.28 m", "36.00 495.28 10.00 10.00 re S",
		"/BaseFont /Helvetica-Bold", "/Title (Observing list)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("PDF lacks %q", want)
		}
	}
	// Right-aligned text starts at the right edge less its width.
	wantX := num(800 - Width("right", 9, false))
	if !strings.Contains(s, wantX+" 525.28 Td") {
		t.Errorf("right-aligned text not at %s", wantX)
	}
}

func TestEmptyDocumentStillMakesAFile(t *testing.T) {
	if got := checkStructure(t, New(A4Short, A4Long).Bytes()); got != 0 {
		t.Errorf("%d pages", got)
	}
}
