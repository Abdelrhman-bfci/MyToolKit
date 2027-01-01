package oracle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	ora "github.com/sijms/go-ora/v2"
)

// The driver reads every BLOB and CLOB of a result completely, for hundreds of
// rows at once. A table of scanned documents would then send gigabytes only to
// show "(binary)". So Oracle is asked for the size of a BLOB and for the
// beginning of a CLOB instead.

const (
	firstChars = 1000      // of a text that can be read in full later. Up to 3 bytes each must fit in 4,000
	wholeChars = 32_000    // longest text sent in full where it cannot be read later
	maxText    = 5_000_000 // longest text opened in the grid
)

type described struct {
	kind     int
	name     string
	national bool // NCLOB
}

const typeClob, typeBlob = 112, 113

// Only queries come here: parsing one never runs it.
const describeSQL = `declare
  c integer; n integer; d dbms_sql.desc_tab2; s varchar2(32767);
begin
  c := dbms_sql.open_cursor;
  begin
    dbms_sql.parse(c, :1, dbms_sql.native);
    dbms_sql.describe_columns2(c, n, d);
    for i in 1 .. n loop s := s || d(i).col_type || ' ' || nvl(d(i).col_charsetform, 0) || ' ' || d(i).col_name || chr(10); end loop;
  exception when others then dbms_sql.close_cursor(c); raise;
  end;
  dbms_sql.close_cursor(c);
  :2 := s;
end;`

func (s *Session) describeQuery(ctx context.Context, text string) ([]described, error) {
	var out string
	if _, err := s.tx.ExecContext(ctx, describeSQL, text, ora.Out{Dest: &out, Size: 32767}); err != nil {
		return nil, err
	}
	var l []described
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		p := strings.SplitN(line, " ", 3)
		n, err := strconv.Atoi(p[0])
		if len(p) < 3 || err != nil {
			return nil, errors.New("the columns could not be read")
		}
		l = append(l, described{n, p[2], p[1] == "2"})
	}
	return l, nil
}

// light is a query without the contents of large values. size gives for a
// column the place of its length; for a BLOB that is the column itself.
type light struct {
	query string
	cols  []described
	size  map[int]int
	extra int // columns after the shown ones, before the row address
}

// lighten rewrites a query. later tells that the last column is the row
// address, so a long text can be read in full when it is opened.
func lighten(text string, cols []described, later bool) *light {
	l := &light{cols: cols, size: map[int]int{}}
	n := len(cols)
	if later {
		n--
	}
	names, large := map[string]bool{}, false
	for _, c := range cols {
		large = large || c.kind == typeClob || c.kind == typeBlob
		names[c.name] = true
	}
	if !large {
		return nil
	}
	// Columns with the same name need new ones to be told apart.
	same := len(names) < len(cols)
	ref := func(i int) string {
		if same {
			return fmt.Sprintf("q.c%d", i+1)
		}
		return "q." + quote(cols[i].name)
	}
	var list, sizes []string
	for i, c := range cols[:n] {
		e := ref(i)
		switch c.kind {
		case typeBlob:
			l.size[i] = i
			e = "dbms_lob.getlength(" + e + ")"
		case typeClob:
			l.size[i] = n + len(sizes)
			sizes = append(sizes, "dbms_lob.getlength("+e+")")
			if later {
				e = fmt.Sprintf("dbms_lob.substr(%s, %d, 1)", e, firstChars)
			} else {
				to := "to_clob"
				if c.national {
					to = "to_nclob"
				}
				e = fmt.Sprintf("case when dbms_lob.getlength(%s) <= %d then %s else %s(dbms_lob.substr(%s, %d, 1)) end", e, wholeChars, e, to, e, firstChars)
			}
		}
		list = append(list, e+" "+quote(c.name))
	}
	for i, e := range sizes {
		list = append(list, fmt.Sprintf("%s mtk_size%d", e, i+1))
	}
	l.extra = len(sizes)
	if later {
		list = append(list, ref(n))
	}
	body := "(\n" + text + "\n) q"
	if !same {
		l.query = "select " + strings.Join(list, ", ") + " from " + body
		return l
	}
	made := make([]string, len(cols))
	for i := range cols {
		made[i] = fmt.Sprintf("c%d", i+1)
	}
	l.query = "with q (" + strings.Join(made, ", ") + ") as (\n" + text + "\n) select " + strings.Join(list, ", ") + " from q"
	return l
}

// openRows runs a query, without the contents of large values when that is possible.
func (s *Session) openRows(ctx context.Context, text string, args []any, later bool) (*sql.Rows, *light, error) {
	cols, err := s.describeQuery(ctx, text)
	if err == nil {
		if l := lighten(text, cols, later); l != nil {
			var rows *sql.Rows
			if rows, err = s.tx.QueryContext(ctx, l.query, args...); err == nil {
				return rows, l, nil
			}
		}
	}
	if err != nil && (lost(err) || ctx.Err() != nil) {
		return nil, nil, err
	}
	// As it was written: nothing large in it, or Oracle does not take the other
	// form, for example with FOR UPDATE. An error then points to the right place.
	rows, err := s.tx.QueryContext(ctx, text, args...)
	return rows, nil, err
}

// ReadText gives the whole text of one CLOB.
func (s *Session) ReadText(owner, table, col, rowID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return "", errClosed
	}
	ctx, stop := s.begin()
	defer stop()
	defer s.finish()
	from := " from " + quote(owner) + "." + quote(table) + " where rowid = :1"
	var n sql.NullInt64
	err := s.tx.QueryRowContext(ctx, "select dbms_lob.getlength("+quote(col)+")"+from, rowID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("this row was deleted. Read the rows again")
	}
	if err == nil && n.Int64 > maxText {
		return "", fmt.Errorf("this text has %d characters, too many to open here. Export the rows to CSV", n.Int64)
	}
	var v any
	if err == nil {
		err = s.tx.QueryRowContext(ctx, "select "+quote(col)+from, rowID).Scan(&v)
	}
	if err != nil {
		return "", s.lostOr(err)
	}
	t, _ := show(v, Column{Type: "CLOB"})
	return t, nil
}
