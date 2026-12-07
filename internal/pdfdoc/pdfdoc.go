// Package pdfdoc writes simple PDF documents: pages of text in the standard
// Helvetica fonts, ruled lines and boxes. It exists so the program can make a
// printout without a PDF library; it has no images, colour or compression.
package pdfdoc

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// A4 landscape and portrait sizes in points (1/72 inch).
const (
	A4Short = 595.28
	A4Long  = 841.89
)

// Doc is a document being written. Coordinates on its pages are in points
// from the top left corner, with y growing downwards.
type Doc struct {
	W, H  float64
	Title string
	pages []*Page
}

// Page is one page of a Doc.
type Page struct {
	doc *Doc
	buf bytes.Buffer
}

// New starts a document of pages w points wide and h high.
func New(w, h float64) *Doc { return &Doc{W: w, H: h} }

// AddPage appends an empty page and returns it.
func (d *Doc) AddPage() *Page {
	p := &Page{doc: d}
	d.pages = append(d.pages, p)
	return p
}

// PageAt returns the page with the given index, counting from 0.
func (d *Doc) PageAt(i int) *Page { return d.pages[i] }

// Pages is how many pages the document has.
func (d *Doc) Pages() int { return len(d.pages) }

func num(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// Text writes s with its left end at x and its baseline at y, in the given size
// and gray level (0 black, 1 white).
func (p *Page) Text(x, y, size float64, bold bool, gray float64, s string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(&p.buf, "BT %s g /%s %s Tf %s %s Td (%s) Tj ET\n", num(gray), font, num(size), num(x), num(p.doc.H-y), escape(Encode(s)))
}

// TextRight writes s so that its right end is at x.
func (p *Page) TextRight(x, y, size float64, bold bool, gray float64, s string) {
	p.Text(x-Width(s, size, bold), y, size, bold, gray, s)
}

// Line draws a straight line of the given width and gray level.
func (p *Page) Line(x1, y1, x2, y2, width, gray float64) {
	fmt.Fprintf(&p.buf, "%s G %s w %s %s m %s %s l S\n", num(gray), num(width), num(x1), num(p.doc.H-y1), num(x2), num(p.doc.H-y2))
}

// Rect outlines the rectangle with its top left corner at (x, y).
func (p *Page) Rect(x, y, w, h, width, gray float64) {
	fmt.Fprintf(&p.buf, "%s G %s w %s %s %s %s re S\n", num(gray), num(width), num(x), num(p.doc.H-y-h), num(w), num(h))
}

func escape(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		switch {
		case c == '(' || c == ')' || c == '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		case c < 32 || c > 126:
			fmt.Fprintf(&sb, "\\%03o", c)
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// Bytes returns the document as a PDF file.
func (d *Doc) Bytes() []byte {
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	// Objects: 1 catalogue, 2 page tree, 3 and 4 fonts, 5 info, then a page
	// and its content stream for each page.
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	for i := range d.pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 6+2*i))
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Title (%s) /Producer (Planetarium) >>", escape(Encode(d.Title))))
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			num(d.W), num(d.H), 7+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.buf.Len(), p.buf.String()))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}
