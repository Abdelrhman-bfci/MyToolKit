package pdf

import (
	"strings"
)

// Doc is one document to lay out: a title, a subtitle and a list of sections.
// It is the same model the window renders as text and as a page, so the three
// exports always say the same thing.
type Doc struct {
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"`
	Sections []Section `json:"sections"`
	Footer   string    `json:"footer"`
}

// Section is one heading with facts, a table, a list or a block of text.
type Section struct {
	Kind    string     `json:"kind"`
	Heading string     `json:"heading"`
	Facts   [][]string `json:"facts"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Items   []string   `json:"items"`
	Note    string     `json:"note"`
	Code    string     `json:"code"`
}

const (
	marginX = 48.0
	marginT = 56.0
	marginB = 58.0
	content = PageWidth - marginX*2

	inkR, inkG, inkB       = 0.106, 0.125, 0.188
	mutedR, mutedG, mutedB = 0.42, 0.447, 0.502
	ruleR, ruleG, ruleB    = 0.89, 0.902, 0.937
	bandR, bandG, bandB    = 0.973, 0.976, 0.988
)

type layout struct {
	doc  Doc
	w    *Writer
	y    float64
	page int
}

// Build lays the document out and returns the PDF file.
func Build(doc Doc) []byte {
	l := &layout{doc: doc, w: New(), y: PageHeight - marginT}
	l.head()
	for i, section := range doc.Sections {
		l.section(section, i == 0)
	}
	l.footers()
	return l.w.Bytes(doc.Title)
}

func (l *layout) line(font string, size, x, y float64, text string, r, g, b float64) {
	TextColor(l.w.Page(), r, g, b)
	Text(l.w.Page(), font, size, x, y, text)
}

// need starts a new page when a block of the given height would not fit.
func (l *layout) need(height float64) {
	if l.y-height >= marginB {
		return
	}
	l.w.NewPage()
	l.y = PageHeight - marginT
	l.page++
}

func (l *layout) head() {
	l.line("F2", 17, marginX, l.y, l.doc.Title, inkR, inkG, inkB)
	l.y -= 16
	if l.doc.Subtitle != "" {
		for _, line := range wrap("F1", 9, content, l.doc.Subtitle) {
			l.line("F1", 9, marginX, l.y, line, mutedR, mutedG, mutedB)
			l.y -= 12
		}
	}
	l.y -= 4
	Rule(l.w.Page(), marginX, l.y, content, 0.8, ruleR, ruleG, ruleB)
	l.y -= 18
}

func (l *layout) section(s Section, first bool) {
	if !first {
		l.need(46)
		l.y -= 10
	}
	l.need(30)
	l.line("F2", 11, marginX, l.y, s.Heading, inkR, inkG, inkB)
	l.y -= 6
	Rule(l.w.Page(), marginX, l.y, content, 0.6, ruleR, ruleG, ruleB)
	l.y -= 14

	switch s.Kind {
	case "facts":
		l.facts(s)
	case "table":
		l.table(s)
	case "list":
		l.list(s)
	case "code":
		l.code(s)
	}
	l.y -= 6
}

func (l *layout) facts(s Section) {
	labelWidth := 0.0
	for _, fact := range s.Facts {
		if len(fact) == 0 {
			continue
		}
		if w := Width("F2", 9, fact[0]); w > labelWidth {
			labelWidth = w
		}
	}
	labelWidth += 16
	if labelWidth > 170 {
		labelWidth = 170
	}
	for _, fact := range s.Facts {
		if len(fact) == 0 {
			continue
		}
		value := ""
		if len(fact) > 1 {
			value = fact[1]
		}
		lines := wrap("F1", 9, content-labelWidth, value)
		if len(lines) == 0 {
			lines = []string{""}
		}
		l.need(float64(len(lines)) * 13)
		l.line("F2", 9, marginX, l.y, fact[0], mutedR, mutedG, mutedB)
		for i, line := range lines {
			if i > 0 {
				l.y -= 13
			}
			l.line("F1", 9, marginX+labelWidth, l.y, line, inkR, inkG, inkB)
		}
		l.y -= 13
	}
}

func (l *layout) list(s Section) {
	if len(s.Items) == 0 {
		l.line("F1", 9, marginX, l.y, "None.", mutedR, mutedG, mutedB)
		l.y -= 13
		return
	}
	for _, item := range s.Items {
		lines := wrap("F1", 9, content-12, item)
		l.need(float64(len(lines)) * 13)
		l.line("F1", 9, marginX, l.y, "\u00b7", mutedR, mutedG, mutedB)
		for _, line := range lines {
			l.line("F1", 9, marginX+12, l.y, line, inkR, inkG, inkB)
			l.y -= 13
		}
	}
}

// table measures every column, then draws a header band and one row at a time,
// starting a new page (with the header again) when a row would not fit.
func (l *layout) table(s Section) {
	columns := len(s.Columns)
	if columns == 0 {
		return
	}
	widths := make([]float64, columns)
	for i, column := range s.Columns {
		widths[i] = Width("F2", 8.5, column) + 14
	}
	for _, row := range s.Rows {
		for i := 0; i < columns && i < len(row); i++ {
			if w := Width("F1", 8.5, row[i]) + 14; w > widths[i] {
				widths[i] = w
			}
		}
	}
	total := 0.0
	for _, w := range widths {
		total += w
	}
	if total > content {
		scale := content / total
		for i := range widths {
			if widths[i]*scale < 46 {
				widths[i] = 46
			} else {
				widths[i] = widths[i] * scale
			}
		}
		// Re-fit after the minimum widths were applied.
		total = 0
		for _, w := range widths {
			total += w
		}
		for i := range widths {
			widths[i] = widths[i] * content / total
		}
	}
	header := func() {
		l.need(30)
		Fill(l.w.Page(), marginX, l.y-5, content, 18, bandR, bandG, bandB)
		x := marginX + 7
		for i, column := range s.Columns {
			l.line("F2", 8.5, x, l.y, clip("F2", 8.5, widths[i]-12, column), mutedR, mutedG, mutedB)
			x += widths[i]
		}
		l.y -= 16
	}
	header()
	if len(s.Rows) == 0 {
		l.line("F1", 9, marginX, l.y, "None.", mutedR, mutedG, mutedB)
		l.y -= 14
		return
	}
	for _, row := range s.Rows {
		cells := make([][]string, columns)
		height := 0
		for i := 0; i < columns; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			cells[i] = wrap("F1", 8.5, widths[i]-12, cell)
			if len(cells[i]) > height {
				height = len(cells[i])
			}
		}
		if height == 0 {
			height = 1
		}
		if l.y-float64(height)*12-8 < marginB {
			l.w.NewPage()
			l.y = PageHeight - marginT
			l.page++
			header()
		}
		x := marginX + 7
		top := l.y
		for i := 0; i < columns; i++ {
			for j, line := range cells[i] {
				l.line("F1", 8.5, x, top-float64(j)*12, line, inkR, inkG, inkB)
			}
			x += widths[i]
		}
		l.y = top - float64(height)*12 - 6
		Rule(l.w.Page(), marginX, l.y+2, content, 0.4, ruleR, ruleG, ruleB)
	}
}

// code draws a body as fixed-width lines on a light band, so it reads as the
// log carried it rather than as prose.
func (l *layout) code(s Section) {
	if s.Note != "" {
		l.need(14)
		for _, line := range wrap("F1", 8.5, content, s.Note) {
			l.line("F1", 8.5, marginX, l.y, line, mutedR, mutedG, mutedB)
			l.y -= 11
		}
	}
	lines := wrapCode("F3", 7.5, content-16, s.Code)
	if len(lines) == 0 {
		return
	}
	const leading = 10.5
	for len(lines) > 0 {
		room := int((l.y - marginB - 6) / leading)
		if room < 3 {
			l.w.NewPage()
			l.y = PageHeight - marginT
			l.page++
			room = int((l.y - marginB - 6) / leading)
		}
		if room > len(lines) {
			room = len(lines)
		}
		block := lines[:room]
		height := float64(len(block))*leading + 8
		Fill(l.w.Page(), marginX, l.y-height+4, content, height, bandR, bandG, bandB)
		y := l.y - 3
		for _, line := range block {
			l.line("F3", 7.5, marginX+8, y, line, inkR, inkG, inkB)
			y -= leading
		}
		l.y -= height
		lines = lines[room:]
	}
}

// footers stamps the page number and the note on every page once the total is
// known.
func (l *layout) footers() {
	total := l.w.Pages()
	for i, page := range l.w.pages {
		l.w.page = page
		Rule(page, marginX, marginB-12, content, 0.4, ruleR, ruleG, ruleB)
		if l.doc.Footer != "" {
			l.line("F1", 8, marginX, marginB-24, clip("F1", 8, content-90, l.doc.Footer), mutedR, mutedG, mutedB)
		}
		label := "Page " + itoa(i+1) + " of " + itoa(total)
		l.line("F1", 8, PageWidth-marginX-Width("F1", 8, label), marginB-24, label, mutedR, mutedG, mutedB)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// clip shortens a string to fit a width, with an ellipsis when it does not.
func clip(font string, size, width float64, text string) string {
	if Width(font, size, text) <= width {
		return text
	}
	runes := []rune(text)
	for len(runes) > 1 && Width(font, size, string(runes)+"\u2026") > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "\u2026"
}

// wrap breaks text into lines that fit a width, on spaces where it can.
func wrap(font string, size, width float64, text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		paragraph = strings.TrimRight(paragraph, " ")
		if paragraph == "" {
			continue
		}
		line := ""
		for _, word := range strings.Split(paragraph, " ") {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if Width(font, size, try) <= width {
				line = try
				continue
			}
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			for Width(font, size, word) > width && len(word) > 1 {
				cut := len(word) - 1
				for cut > 1 && Width(font, size, word[:cut]) > width {
					cut--
				}
				lines = append(lines, word[:cut])
				word = word[cut:]
			}
			line = word
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// wrapCode breaks fixed-width text at the column that fits, keeping the
// leading spaces so indentation survives.
func wrapCode(font string, size, width float64, text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.ReplaceAll(line, "\t", "    ")
		line = strings.TrimRight(line, " ")
		for Width(font, size, line) > width && len(line) > 1 {
			cut := len(line)
			for cut > 1 && Width(font, size, line[:cut]) > width {
				cut--
			}
			lines = append(lines, line[:cut])
			line = line[cut:]
		}
		lines = append(lines, line)
	}
	return lines
}
