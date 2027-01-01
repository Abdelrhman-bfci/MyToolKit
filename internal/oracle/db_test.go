package oracle

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// These tests need a database: MTK_ORA_TEST=user/password@host:port:sid.
// They only write to a table named MTK_TEST, which must not exist before.
func login(t *testing.T, readOnly bool) *Session {
	t.Helper()
	m := regexp.MustCompile(`^([^/]+)/(.+)@([^:@]+):(\d+):(\w+)$`).FindStringSubmatch(os.Getenv("MTK_ORA_TEST"))
	if m == nil {
		t.Skip("MTK_ORA_TEST is not set")
	}
	port, _ := strconv.Atoi(m[4])
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	s, err := Connect(ctx, Conn{Host: m[3], Port: port, SID: m[5], User: m[1], ReadOnly: readOnly}, m[2])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func run(t *testing.T, s *Session, q string, binds ...Bind) *Result {
	t.Helper()
	st := Split(q)
	if len(st) != 1 {
		t.Fatalf("%q gives %d statements", q, len(st))
	}
	return s.Run(st[0], binds)
}

func must(t *testing.T, s *Session, q string, binds ...Bind) *Result {
	t.Helper()
	r := run(t, s, q, binds...)
	if r.Error != "" || r.Page.Error != "" {
		t.Fatalf("%.80s: %s%s", q, r.Error, r.Page.Error)
	}
	return r
}

func cell(t *testing.T, s *Session, q string) string {
	t.Helper()
	r := must(t, s, q)
	if len(r.Page.Rows) != 1 || r.Page.Rows[0][0] == nil {
		return "(null)"
	}
	return *r.Page.Rows[0][0]
}

func p(s string) *string { return &s }

const arabic = "مرحبا بالعالم"

func TestDatabase(t *testing.T) {
	a := login(t, false)
	if n := cell(t, a, "select count(*) from user_objects where object_name = 'MTK_TEST'"); n != "0" {
		t.Fatal("a table MTK_TEST exists already, so it was left alone")
	}
	must(t, a, `create table mtk_test (id number(10) primary key, name varchar2(50), arab nvarchar2(50), price number, day date, ts timestamp(6), tz timestamp with time zone, bd binary_double, note clob, nnote nclob, raw1 raw(10), pic blob, twice as (id * 2))`)
	t.Cleanup(func() {
		c := login(t, false)
		if r := run(t, c, "drop table mtk_test purge"); r.Error != "" {
			t.Error("MTK_TEST was not dropped: " + r.Error)
		}
		if n := cell(t, c, "select count(*) from user_objects where object_name = 'MTK_TEST'"); n != "0" {
			t.Error("MTK_TEST is still there")
		}
	})
	b := login(t, false)
	const sel = "select * from mtk_test order by id"

	t.Run("insert, edit, commit and roll back", func(t *testing.T) {
		if a.Open() {
			t.Error("open before any change")
		}
		long := strings.Repeat("a'b\\", 3000)
		full := map[string]*string{"ID": p("1"), "NAME": p("it's"), "ARAB": p(arabic), "PRICE": p("-12345678901234567890.123456"), "DAY": p("2024-02-29 13:14:15"), "TS": p("2024-02-29 13:14:15.123456"),
			"TZ": p("2024-02-29 13:14:15 +03:00"), "BD": p("1.5e-10"), "NOTE": p(long), "NNOTE": p(arabic + long), "RAW1": p("00FFAB")}
		if err := a.Apply(a.Schema(), "MTK_TEST", []Change{{Action: "insert", Values: full}, {Action: "insert", Values: map[string]*string{"ID": p("2"), "NAME": nil}}}); err != nil {
			t.Fatal(err)
		}
		if !a.Open() {
			t.Error("the change is not shown as uncommitted")
		}
		r := must(t, a, sel)
		if r.Table != "MTK_TEST" || len(r.Page.Rows) != 2 || len(r.Page.RowIDs) != 2 || len(r.Columns) != 13 {
			t.Fatalf("%+v", r)
		}
		for i, c := range r.Columns {
			want, got := full[c.Name], r.Page.Rows[0][i]
			if strings.HasSuffix(c.Type, "CLOB") { // only the beginning comes with the row
				v, err := a.ReadText(r.Source[0], r.Source[1], c.Name, r.Page.RowIDs[0])
				if err != nil || !strings.HasPrefix(v, deref(got)) {
					t.Error(c.Name, err)
				}
				got = &v
			}
			if c.Name == "BD" {
				want = p("1.5e-10")
			}
			if want != nil && (got == nil || *got != *want) {
				t.Errorf("%s: got %.60v, want %.60s", c.Name, deref(got), *want)
			}
			if fixed := c.Name == "PIC" || c.Name == "TWICE"; c.Fixed != fixed {
				t.Errorf("%s fixed=%v", c.Name, c.Fixed)
			}
		}
		if n := cell(t, b, "select count(*) from mtk_test"); n != "0" {
			t.Error("another session sees uncommitted rows")
		}
		if err := a.End(false); err != nil || a.Open() || cell(t, a, "select count(*) from mtk_test") != "0" {
			t.Error("rollback failed", err)
		}
		if err := a.Apply(a.Schema(), "MTK_TEST", []Change{{Action: "insert", Values: full}, {Action: "insert", Values: map[string]*string{"ID": p("2")}}}); err != nil {
			t.Fatal(err)
		}
		if err := a.End(true); err != nil || a.Open() || cell(t, b, "select count(*) from mtk_test") != "2" {
			t.Error("commit failed", err)
		}
	})

	t.Run("bad edits change nothing", func(t *testing.T) {
		id := must(t, a, sel).Page.RowIDs
		for name, c := range map[string]Change{
			"changed by somebody": {Action: "update", RowID: id[1], Values: map[string]*string{"NAME": p("x")}, Old: map[string]*string{"NAME": p("other")}},
			"same key":            {Action: "insert", Values: map[string]*string{"ID": p("1")}},
			"not a number":        {Action: "update", RowID: id[1], Values: map[string]*string{"PRICE": p("abc")}, Old: map[string]*string{"PRICE": nil}},
			"not a date":          {Action: "update", RowID: id[1], Values: map[string]*string{"DAY": p("31/12/2024")}, Old: map[string]*string{"DAY": nil}},
			"virtual column":      {Action: "update", RowID: id[1], Values: map[string]*string{"TWICE": p("1")}},
			"no such column":      {Action: "update", RowID: id[1], Values: map[string]*string{"X\" = 1 --": p("1")}},
			"arabic in varchar2":  {Action: "update", RowID: id[1], Values: map[string]*string{"NAME": p(arabic)}, Old: map[string]*string{"NAME": nil}},
		} {
			err := a.Apply(a.Schema(), "MTK_TEST", []Change{{Action: "update", RowID: id[0], Values: map[string]*string{"NAME": p("first")}, Old: map[string]*string{"NAME": p("it's")}}, c})
			if name == "arabic in varchar2" && err == nil && strings.Contains(a.charset, "UTF") {
				continue
			}
			if err == nil {
				t.Errorf("%s was accepted", name)
			} else {
				t.Logf("%s: %v", name, err)
			}
			if n := cell(t, a, "select name from mtk_test where id = 1"); n != "it's" {
				t.Errorf("%s: the first edit stayed: %s", name, n)
			}
			a.End(false)
		}
	})

	t.Run("a row locked or changed by another session", func(t *testing.T) {
		id := must(t, a, sel).Page.RowIDs[1]
		must(t, b, "update mtk_test set name = 'b' where id = 2")
		c := []Change{{Action: "update", RowID: id, Values: map[string]*string{"NAME": p("a")}, Old: map[string]*string{"NAME": nil}}}
		if err := a.Apply(a.Schema(), "MTK_TEST", c); err == nil || !strings.Contains(err.Error(), "another session") {
			t.Error(err)
		}
		b.End(true)
		if err := a.Apply(a.Schema(), "MTK_TEST", c); err == nil || !strings.Contains(err.Error(), "somebody else changed NAME") {
			t.Error(err)
		}
		c[0].Old["NAME"] = p("b")
		c[0].Values["ARAB"] = p(arabic)
		c[0].Old["ARAB"] = nil
		c[0].Values["PRICE"] = p("0.5")
		if err := a.Apply(a.Schema(), "MTK_TEST", c); err != nil {
			t.Error(err)
		}
		must(t, a, "alter session set nls_numeric_characters = ',.'")
		c[0] = Change{Action: "update", RowID: id, Values: map[string]*string{"PRICE": p("1.25")}}
		if err := a.Apply(a.Schema(), "MTK_TEST", c); err != nil {
			t.Error("with a decimal comma: ", err)
		}
		if n := cell(t, a, "select price from mtk_test where id = 2"); n != "1.25" {
			t.Error("price ", n)
		}
		must(t, a, "alter session set nls_numeric_characters = '.,'")
		if err := a.Apply(a.Schema(), "MTK_TEST", []Change{{Action: "delete", RowID: id, Old: map[string]*string{"NAME": p("a")}}}); err != nil {
			t.Error(err)
		}
		a.End(false)
	})

	t.Run("closing the session rolls back", func(t *testing.T) {
		c := login(t, false)
		must(t, c, "insert into mtk_test (id) values (99)")
		if !c.Open() {
			t.Error("not open")
		}
		c.Close()
		if n := cell(t, b, "select count(*) from mtk_test where id = 99"); n != "0" {
			t.Error("closing committed the change")
		}
	})

	t.Run("read-only connection", func(t *testing.T) {
		c := login(t, true)
		for _, q := range []string{"delete from mtk_test where id = 1", "begin null; end;", "drop table mtk_test", "commit"} {
			if r := run(t, c, q); !strings.Contains(r.Error, "read only") {
				t.Errorf("%s: %q", q, r.Error)
			}
		}
		if r := run(t, c, "select id from mtk_test for update"); !strings.Contains(r.Error, "ORA-01456") {
			t.Errorf("for update: %q", r.Error)
		}
		r := must(t, c, sel)
		if r.Table != "" || c.Apply(c.Schema(), "MTK_TEST", []Change{{Action: "delete", RowID: "x"}}) == nil {
			t.Error("rows can be edited")
		}
		must(t, b, "insert into mtk_test (id) values (50)")
		b.End(true)
		if n := cell(t, c, "select count(*) from mtk_test"); n != "3" {
			t.Error("old data shown: ", n)
		}
		must(t, b, "delete from mtk_test where id = 50")
		b.End(true)
	})

	t.Run("export", func(t *testing.T) {
		dir := t.TempDir()
		st := Split(sel)[0]
		for _, f := range []string{"csv", "xlsx", "sql"} {
			if n, err := a.Export(st, nil, f, "mtk_test", filepath.Join(dir, "x."+f)); err != nil || n != 2 {
				t.Fatal(f, n, err)
			}
		}
		csvText, _ := os.ReadFile(filepath.Join(dir, "x.csv"))
		if !strings.Contains(string(csvText), arabic) || !strings.Contains(string(csvText), "-12345678901234567890.123456") {
			t.Error("csv")
		}
		z, err := zip.OpenReader(filepath.Join(dir, "x.xlsx"))
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		for _, f := range z.File {
			if strings.HasSuffix(f.Name, "sheet1.xml") {
				r, _ := f.Open()
				b, _ := io.ReadAll(r)
				if !strings.Contains(string(b), arabic) || !strings.Contains(string(b), "<v>45351.55156") {
					t.Error("xlsx content")
				}
			}
		}
		// The INSERT file must give back the same rows.
		before := all(t, a, sel)
		text, _ := os.ReadFile(filepath.Join(dir, "x.sql"))
		script := strings.ReplaceAll(strings.ReplaceAll(string(text), ", TWICE", ""), ", 2);", ");")
		script = strings.ReplaceAll(script, ", 4);", ");")
		must(t, a, "delete from mtk_test where 1 = 1")
		for _, st := range Split(script) {
			if r := a.Run(st, nil); r.Error != "" {
				t.Fatal(r.Error)
			}
		}
		if after := all(t, a, sel); after != before {
			t.Errorf("the rows differ after the round trip\n%.300s\n%.300s", before, after)
		}
		a.End(false)
	})
}

func all(t *testing.T, s *Session, q string) string {
	var sb strings.Builder
	for _, r := range must(t, s, q).Page.Rows {
		for _, c := range r {
			sb.WriteString(deref(c) + "|")
		}
	}
	return sb.String()
}

func deref(s *string) string {
	if s == nil {
		return "(null)"
	}
	return *s
}

func TestQueries(t *testing.T) {
	s := login(t, false)
	r := must(t, s, "select level n from dual connect by level <= 1000")
	n := len(r.Page.Rows)
	must(t, s, "select 1 from dual") // a second query must not disturb the first
	for r.Page.More {
		r.Page = s.Fetch(r.Cursor, 300)
		n += len(r.Page.Rows)
		if r.Page.Error != "" {
			t.Fatal(r.Page.Error)
		}
	}
	if n != 1000 || *r.Page.Rows[len(r.Page.Rows)-1][0] != "1000" {
		t.Error("rows: ", n)
	}
	r = must(t, s, "select :a || :b || :a, case when :d = date '2024-01-02' then 'ok' end, :n x from dual", Bind{"A", "text", "x"}, Bind{"B", "text", arabic}, Bind{"D", "date", "2024-01-02"}, Bind{"N", "null", ""})
	if deref(r.Page.Rows[0][0]) != "x"+arabic+"x" || deref(r.Page.Rows[0][1]) != "ok" || r.Page.Rows[0][2] != nil {
		t.Errorf("binds: %s %s", deref(r.Page.Rows[0][0]), deref(r.Page.Rows[0][1]))
	}
	r = must(t, s, "select dump(:d), to_char(:d, 'yyyy-mm-dd hh24:mi:ss'), case when :ts = timestamp '2024-07-02 03:04:05.5' then 'ok' end from dual", Bind{"D", "date", "2024-07-02 03:04:05"}, Bind{"TS", "date", "2024-07-02 03:04:05.5"})
	if !strings.HasPrefix(deref(r.Page.Rows[0][0]), "Typ=13 ") || deref(r.Page.Rows[0][1]) != "2024-07-02 03:04:05" || deref(r.Page.Rows[0][2]) != "ok" {
		t.Errorf("date bind: %s %s %s", deref(r.Page.Rows[0][0]), deref(r.Page.Rows[0][1]), deref(r.Page.Rows[0][2]))
	}
	r = must(t, s, "begin dbms_output.put_line('one'); dbms_output.put_line(:x); dbms_output.put_line(null); dbms_output.put_line(:x); end;", Bind{"X", "text", "é"})
	if strings.Join(r.Output, "|") != "one|é||é" || r.Page.Open {
		t.Errorf("output %q open %v", r.Output, r.Page.Open)
	}
	if r = run(t, s, "select 'é',\n  nothing_here from dual"); r.ErrorAt != 14 || !strings.Contains(r.Error, "ORA-00904") || strings.Contains(r.Error, "position") {
		t.Errorf("error at %d: %q", r.ErrorAt, r.Error)
	}
	if r = run(t, s, "begin\n null;\n nothing_here;\nend;"); r.ErrorLine != 3 {
		t.Errorf("error line %d: %q", r.ErrorLine, r.Error)
	}
	go func() { time.Sleep(700 * time.Millisecond); s.Cancel() }()
	begin := time.Now()
	r = run(t, s, "select count(*) from (select level a from dual connect by level <= 20000) x, (select level b from dual connect by level <= 20000) y where mod(a * b, 7) = 3")
	if !r.Cancelled || time.Since(begin) > 4*time.Second {
		t.Errorf("cancel: %+v after %v", r, time.Since(begin))
	}
	if cell(t, s, "select 7 from dual") != "7" {
		t.Error("the session was lost after stopping")
	}
	if !strings.Contains(s.charset, "UTF") && s.Unstorable("select '"+arabic+" é' from dual -- ش") != "مرحبالع" {
		t.Errorf("unstorable: %q", s.Unstorable("select '"+arabic+" é' from dual -- ش"))
	}
	n2, err := s.Names()
	if err != nil || len(n2.Tables) == 0 {
		t.Error("names: ", err)
	}
	r = must(t, s, "desc all_objects")
	if len(r.Page.Rows) < 10 {
		t.Error("desc")
	}
	for _, e := range []string{"empty_clob()", "to_blob(hextoraw('00'))", "interval '1' day", "xmltype('<a/>')", "cursor(select 1 from dual)", "systimestamp"} {
		must(t, s, "select "+e+" from dual")
	}
}
