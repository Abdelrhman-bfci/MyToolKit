// Package pdf writes a small, dependency-free PDF: the fonts every reader has
// (Helvetica, Helvetica-Bold and Courier), wrapped text, rules and tables. It
// exists so an export can be attached to a ticket as a real page with
// selectable text, without shipping a browser or a font file.
package pdf

import (
	"bytes"
	"fmt"
	"strconv"
)

// A4 in points.
const (
	PageWidth  = 595.276
	PageHeight = 841.89
)

// Writer collects pages and writes them as a PDF file.
type Writer struct {
	pages []*bytes.Buffer
	page  *bytes.Buffer
}

// New starts a writer with one empty page.
func New() *Writer {
	w := &Writer{}
	w.NewPage()
	return w
}

// NewPage starts a page and returns its content stream.
func (w *Writer) NewPage() *bytes.Buffer {
	b := &bytes.Buffer{}
	w.pages = append(w.pages, b)
	w.page = b
	return b
}

// Page returns the page being written.
func (w *Writer) Page() *bytes.Buffer { return w.page }

// Pages is how many pages were started.
func (w *Writer) Pages() int { return len(w.pages) }

// Text writes one line of text with its baseline at y.
func Text(buf *bytes.Buffer, font string, size, x, y float64, text string) {
	if text == "" {
		return
	}
	fmt.Fprintf(buf, "BT /%s %s Tf 1 0 0 1 %s %s Tm (%s) Tj ET\n", font, num(size), num(x), num(y), Escape(text))
}

// TextColor sets the fill colour used by later text.
func TextColor(buf *bytes.Buffer, r, g, b float64) {
	fmt.Fprintf(buf, "%s %s %s rg\n", num(r), num(g), num(b))
}

// Rule draws a horizontal line.
func Rule(buf *bytes.Buffer, x, y, width, thickness, r, g, b float64) {
	fmt.Fprintf(buf, "%s %s %s RG %s w %s %s m %s %s l S\n", num(r), num(g), num(b), num(thickness), num(x), num(y), num(x+width), num(y))
}

// Fill draws a filled rectangle, used for a table's header band.
func Fill(buf *bytes.Buffer, x, y, width, height, r, g, b float64) {
	fmt.Fprintf(buf, "%s %s %s rg %s %s %s %s re f\n", num(r), num(g), num(b), num(x), num(y), num(width), num(height))
}

// Bytes renders the file: the catalog, the pages, the three fonts and the xref.
func (w *Writer) Bytes(title string) []byte {
	var out bytes.Buffer
	var offsets []int
	object := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	// 1 catalog, 2 page tree, 3..5 fonts, then one page and one stream each.
	pagesID := 2
	fontIDs := map[string]int{"F1": 3, "F2": 4, "F3": 5}
	first := 6
	object("<< /Type /Catalog /Pages 2 0 R >>")
	kids := ""
	for i := range w.pages {
		kids += fmt.Sprintf("%d 0 R ", first+i*2)
	}
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(w.pages)))
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>")

	for i, page := range w.pages {
		contentID := first + i*2 + 1
		object(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 %d 0 R /F2 %d 0 R /F3 %d 0 R >> >> /Contents %d 0 R >>",
			pagesID, num(PageWidth), num(PageHeight), fontIDs["F1"], fontIDs["F2"], fontIDs["F3"], contentID))
		body := page.Bytes()
		object(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(body), body))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info << /Title (%s) /Producer (MyToolKit) >> >>\nstartxref\n%d\n%%%%EOF\n",
		len(offsets)+1, Escape(title), xref)
	return out.Bytes()
}

// Escape writes a string as a PDF literal: parentheses and backslashes are
// escaped, and everything outside Latin-1 becomes a WinAnsi byte or a fallback.
func Escape(text string) string {
	b := Sanitize(text)
	var out bytes.Buffer
	for _, c := range b {
		switch c {
		case '(', ')', '\\':
			out.WriteByte('\\')
			out.WriteByte(c)
		case '\r', '\n':
			out.WriteByte(' ')
		default:
			if c < 32 {
				out.WriteByte(' ')
				continue
			}
			out.WriteByte(c)
		}
	}
	return out.String()
}

// Sanitize converts text to the WinAnsi bytes the base fonts can draw. Anything
// with no equivalent becomes "?", so a body written in another script shows as
// placeholders instead of breaking the file.
func Sanitize(text string) []byte {
	out := make([]byte, 0, len(text))
	for _, r := range text {
		switch r {
		case '\t':
			out = append(out, ' ', ' ')
		case '→':
			out = append(out, '-', '>')
		case '←':
			out = append(out, '<', '-')
		case '·':
			out = append(out, 0xB7)
		case '…':
			out = append(out, 0x85)
		case '’', '‘':
			out = append(out, '\'')
		case '“', '”':
			out = append(out, '"')
		case '–', '—':
			out = append(out, '-')
		case '•':
			out = append(out, '*')
		case '≥':
			out = append(out, '>', '=')
		case '≤':
			out = append(out, '<', '=')
		default:
			if r < 32 {
				out = append(out, ' ')
			} else if r < 127 {
				out = append(out, byte(r))
			} else if r <= 255 {
				out = append(out, byte(r))
			} else {
				out = append(out, '?')
			}
		}
	}
	return out
}

func num(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}
