package oracle

import (
	"archive/zip"
	"bufio"
	"encoding/csv"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type writer interface {
	head(cols []Column) error
	row(vals []any, cols []Column) error
	end() error
}

// Export runs the query again and writes every row to a file. The file only
// appears when everything was written.
func (s *Session) Export(st Statement, binds []Bind, format, table, path string) (n int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return 0, errClosed
	}
	if st.Kind != "query" {
		return 0, errors.New("only the result of a query can be exported")
	}
	text, args, _, err := s.args(st, binds)
	if err != nil {
		return 0, err
	}
	ctx, stop := s.begin()
	defer stop()
	defer s.finish()
	rows, err := s.tx.QueryContext(ctx, text, args...)
	if err != nil {
		return 0, s.exportError(err)
	}
	defer rows.Close()
	cts, err := rows.ColumnTypes()
	if err != nil {
		return 0, clean(err)
	}
	var cols []Column
	for _, c := range cts {
		cols = append(cols, column(c))
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	buf := bufio.NewWriterSize(f, 1<<16)
	var w writer
	switch format {
	case "csv":
		w = &csvFile{w: buf}
	case "xlsx":
		w = &xlsxFile{out: buf}
	case "sql":
		w = &sqlFile{w: buf, table: table}
	default:
		return 0, errors.New("unknown format")
	}
	if err = w.head(cols); err != nil {
		return 0, err
	}
	vals, ptrs := scanners(len(cols))
	for rows.Next() {
		if err = ctx.Err(); err != nil {
			return 0, errors.New("Stopped")
		}
		if err = rows.Scan(ptrs...); err != nil {
			return 0, clean(err)
		}
		if err = w.row(vals, cols); err != nil {
			return 0, fmt.Errorf("row %d: %w", n+1, err)
		}
		n++
	}
	if err = rows.Err(); err != nil {
		return 0, s.exportError(err)
	}
	if err = w.end(); err == nil {
		err = buf.Flush()
	}
	if err == nil {
		err = f.Close()
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	return n, err
}

func (s *Session) exportError(err error) error {
	r := Result{}
	s.fail(&r, "", err)
	return errors.New(r.Error)
}

func full(v any, c Column) (string, bool) {
	if b, ok := v.([]byte); ok {
		return strings.ToUpper(hex.EncodeToString(b)), false
	}
	return show(v, c)
}

type csvFile struct {
	w io.Writer
	c *csv.Writer
}

func (f *csvFile) head(cols []Column) error {
	if _, err := io.WriteString(f.w, "\ufeff"); err != nil { // Excel needs it to read Arabic
		return err
	}
	f.c = csv.NewWriter(f.w)
	f.c.UseCRLF = true
	h := make([]string, len(cols))
	for i, c := range cols {
		h[i] = c.Name
	}
	return f.c.Write(h)
}
func (f *csvFile) row(vals []any, cols []Column) error {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i], _ = full(v, cols[i])
	}
	return f.c.Write(out)
}
func (f *csvFile) end() error { f.c.Flush(); return f.c.Error() }

// xlsxFile writes the few parts Excel needs, row by row.
type xlsxFile struct {
	out io.Writer
	z   *zip.Writer
	w   io.Writer
	n   int
}

func (f *xlsxFile) head(cols []Column) error {
	f.z = zip.NewWriter(f.out)
	const h = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	for _, p := range [][2]string{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Result" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd\ hh:mm:ss"/></numFmts><fonts count="2"><font/><font><b/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="3"><xf xfId="0"/><xf xfId="0" fontId="1" applyFont="1"/><xf xfId="0" numFmtId="164" applyNumberFormat="1"/></cellXfs></styleSheet>`},
	} {
		w, err := f.z.Create(p[0])
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, h+p[1]); err != nil {
			return err
		}
	}
	var err error
	if f.w, err = f.z.Create("xl/worksheets/sheet1.xml"); err != nil {
		return err
	}
	if _, err = io.WriteString(f.w, h+`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetData><row>`); err != nil {
		return err
	}
	if len(cols) > 16384 {
		return errors.New("Excel allows at most 16,384 columns")
	}
	for _, c := range cols {
		if err := f.text(c.Name, ` s="1"`); err != nil {
			return err
		}
	}
	f.n = 1
	_, err = io.WriteString(f.w, "</row>")
	return err
}

func (f *xlsxFile) text(t, style string) error {
	if utf8.RuneCountInString(t) > 32767 {
		return errors.New("a value is longer than the 32,767 characters Excel allows in a cell. Use CSV")
	}
	if _, err := io.WriteString(f.w, `<c t="inlineStr"`+style+`><is><t xml:space="preserve">`); err != nil {
		return err
	}
	if err := xml.EscapeText(f.w, []byte(t)); err != nil {
		return err
	}
	_, err := io.WriteString(f.w, "</t></is></c>")
	return err
}

func (f *xlsxFile) row(vals []any, cols []Column) error {
	if f.n++; f.n > 1048576 {
		return errors.New("Excel allows at most 1,048,576 rows. Use CSV")
	}
	if _, err := io.WriteString(f.w, "<row>"); err != nil {
		return err
	}
	for i, v := range vals {
		t, null := full(v, cols[i])
		var err error
		d, isTime := v.(time.Time)
		switch {
		case null:
			_, err = io.WriteString(f.w, "<c/>")
		case cols[i].Right && digits(t) <= 15: // Excel keeps 15 digits; longer numbers stay text
			_, err = io.WriteString(f.w, "<c><v>"+t+"</v></c>")
		case isTime && cols[i].driver == "DATE" && d.Year() >= 1901:
			days := d.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Seconds() / 86400
			_, err = io.WriteString(f.w, `<c s="2"><v>`+strconv.FormatFloat(days, 'f', -1, 64)+"</v></c>")
		default:
			err = f.text(t, "")
		}
		if err != nil {
			return err
		}
	}
	_, err := io.WriteString(f.w, "</row>")
	return err
}

func digits(n string) int {
	k := 0
	for _, r := range n {
		if r >= '0' && r <= '9' {
			k++
		} else if r != '.' && r != '-' && r != 'e' && r != '+' {
			return 99 // Inf and NaN
		}
	}
	return k
}

func (f *xlsxFile) end() error {
	if _, err := io.WriteString(f.w, "</sheetData></worksheet>"); err != nil {
		return err
	}
	return f.z.Close()
}

type sqlFile struct {
	w     io.Writer
	table string
	start string
}

func (f *sqlFile) head(cols []Column) error {
	if strings.TrimSpace(f.table) == "" {
		f.table = "TABLE_NAME"
	}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = plainName(c.Name)
	}
	f.start = "insert into " + f.table + " (" + strings.Join(names, ", ") + ") values ("
	_, err := io.WriteString(f.w, "set define off\n")
	return err
}

func plainName(n string) string {
	for i, r := range n {
		if !(r >= 'A' && r <= 'Z' || i > 0 && (r >= '0' && r <= '9' || r == '_' || r == '$' || r == '#')) {
			return quote(n)
		}
	}
	return n
}

func (f *sqlFile) row(vals []any, cols []Column) error {
	out := make([]string, len(vals))
	for i, v := range vals {
		l, err := literal(v, cols[i])
		if err != nil {
			return fmt.Errorf("%s: %w", cols[i].Name, err)
		}
		out[i] = l
	}
	_, err := io.WriteString(f.w, f.start+strings.Join(out, ", ")+");\n")
	return err
}
func (f *sqlFile) end() error { return nil }

func literal(v any, c Column) (string, error) {
	switch v := v.(type) {
	case nil:
		return "null", nil
	case time.Time:
		switch c.driver {
		case "DATE":
			return "to_date('" + v.Format("2006-01-02 15:04:05") + "', 'YYYY-MM-DD HH24:MI:SS')", nil
		case "TimeStampDTY":
			return "to_timestamp('" + v.Format("2006-01-02 15:04:05.000000000") + "', 'YYYY-MM-DD HH24:MI:SS.FF9')", nil
		}
		return "to_timestamp_tz('" + v.Format("2006-01-02 15:04:05.000000000 -07:00") + "', 'YYYY-MM-DD HH24:MI:SS.FF9 TZH:TZM')", nil
	case []byte:
		if len(v) > 2000 {
			return "", errors.New("a binary value over 2,000 bytes does not fit in an INSERT")
		}
		return "hextoraw('" + strings.ToUpper(hex.EncodeToString(v)) + "')", nil
	case float32, float64:
		t, _ := show(v, c)
		return "to_binary_double('" + t + "')", nil
	case string:
		if c.Type == "NUMBER" {
			return v, nil
		}
		if strings.HasPrefix(c.Type, "INTERVAL DAY") {
			return "to_dsinterval('" + v + "')", nil
		}
		if strings.HasPrefix(c.Type, "INTERVAL YEAR") {
			return "to_yminterval('" + v + "')", nil
		}
		// Pieces of 900 characters stay under the 4,000 bytes a literal may have.
		var parts []string
		for r := []rune(v); len(r) > 0; {
			n := min(900, len(r))
			parts = append(parts, textLiteral(string(r[:n])))
			r = r[n:]
		}
		if len(parts) == 0 {
			return "null", nil
		}
		if len(parts) == 1 {
			return parts[0], nil
		}
		fn := "to_clob("
		if strings.Contains(strings.Join(parts, ""), "unistr(") { // to_clob would lose letters the database character set lacks
			fn = "to_nclob("
		}
		return fn + strings.Join(parts, ") || "+fn) + ")", nil
	}
	return "", fmt.Errorf("a %s value does not fit in an INSERT", c.Type)
}

// textLiteral writes letters outside ASCII as \codes, so the file gives the same
// text on any database and with any file encoding.
func textLiteral(t string) string {
	ascii := true
	for _, r := range t {
		if r > 0x7e {
			ascii = false
		}
	}
	t = strings.ReplaceAll(t, "'", "''")
	if ascii {
		return "'" + t + "'"
	}
	var sb strings.Builder
	for _, r := range t {
		switch {
		case r == '\\':
			sb.WriteString(`\\`)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&sb, `\%04X\%04X`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		case r > 0x7e:
			fmt.Fprintf(&sb, `\%04X`, r)
		default:
			sb.WriteRune(r)
		}
	}
	return "unistr('" + sb.String() + "')"
}
