package oracle

import (
	"strings"
	"testing"
)

func TestBrowse(t *testing.T) {
	s := login(t, false)
	if n := cell(t, s, "select count(*) from user_objects where object_name = 'MTK_TEST'"); n != "0" {
		t.Fatal("a table MTK_TEST exists already, so it was left alone")
	}
	must(t, s, `create table mtk_test (id number(10) constraint mtk_test_pk primary key, parent number(10) constraint mtk_test_fk references mtk_test on delete cascade, code varchar2(20 char) default 'A' not null,
		day date not null, amount number(12,2), twice as (amount * 2), constraint mtk_test_ck check (amount > 0), constraint mtk_test_uk unique (code, day))
		partition by range (day) interval (numtoyminterval(1, 'MONTH')) (partition p1 values less than (to_date('2024-01-01', 'yyyy-mm-dd')))`)
	t.Cleanup(func() {
		c := login(t, false)
		if r := run(t, c, "drop table mtk_test purge"); r.Error != "" {
			t.Error("MTK_TEST was not dropped: " + r.Error)
		}
		if n := cell(t, c, "select count(*) from user_objects where object_name like 'MTK\\_TEST%' escape '\\'"); n != "0" {
			t.Error("something of MTK_TEST is still there")
		}
	})
	must(t, s, "create index mtk_test_ix on mtk_test (upper(code), amount desc) local")
	must(t, s, "comment on table mtk_test is 'test table'")
	must(t, s, "comment on column mtk_test.amount is 'how much money'")
	must(t, s, "insert into mtk_test (id, day, amount) values (1, date '2024-05-06', 5)")
	s.End(true)
	me := s.Schema()

	l, err := s.Objects(me, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range l.List {
		if o.Name == "MTK_TEST" && o.Kind == "TABLE" {
			found = o.Parts && o.Comment == "test table"
		}
	}
	if !found {
		t.Error("the table is not in the list with its comment and partitions")
	}
	if l, err := s.Objects("", "mtk_te"); err != nil || len(l.List) < 1 {
		t.Error("search in all schemas: ", err)
	}
	if _, err := s.Objects("", "%"); err == nil {
		t.Error("a search for everything was accepted")
	}
	for _, q := range []string{"amount", "money"} { // by name and by comment
		cs, err := s.FindColumns(me, q)
		ok := false
		for _, c := range cs {
			ok = ok || c.Table == "MTK_TEST" && c.Column == "AMOUNT" && c.Type == "NUMBER(12,2)"
		}
		if err != nil || !ok {
			t.Errorf("column search %s: %v %v", q, cs, err)
		}
	}
	for name, want := range map[string]string{"mtk_test": "TABLE", me + ".Mtk_Test": "TABLE", "mtk_test.amount": "TABLE", "all_objects": "VIEW", "nothing_like_it": ""} {
		o, err := s.Resolve(name)
		if (err == nil) != (want != "") || err == nil && o.Kind != want {
			t.Errorf("resolve %s: %+v %v", name, o, err)
		}
	}

	get := func(section string) string {
		t.Helper()
		d, err := s.Detail(me, "TABLE", "MTK_TEST", section)
		if err != nil {
			t.Errorf("%s: %v", section, err)
			return ""
		}
		if len(d.Links) != 0 && len(d.Links) != len(d.Rows) {
			t.Errorf("%s: %d links for %d rows", section, len(d.Links), len(d.Rows))
		}
		var sb strings.Builder
		sb.WriteString(d.Note + "\n" + d.Text + "\n")
		for _, r := range d.Rows {
			if len(r) != len(d.Columns) {
				t.Errorf("%s: %d values for %d columns", section, len(r), len(d.Columns))
			}
			sb.WriteString(strings.Join(r, "|") + "\n")
		}
		t.Logf("%s\n%.900s", section, sb.String())
		return sb.String()
	}
	for section, wants := range map[string][]string{
		"columns":     {"|ID|NUMBER(10)|PK|no|", "|PARENT|NUMBER(10)|FK|yes|", "|CODE|VARCHAR2(20 CHAR)|unique|no|'A'|", "|DAY|DATE|unique, partition|no|", "computed: \"AMOUNT\"*2", "how much money"},
		"constraints": {"MTK_TEST_PK|Primary key|ID|", "MTK_TEST_FK|Foreign key|PARENT|" + me + ".MTK_TEST (ID), on delete cascade|enabled", "MTK_TEST_CK|Check|AMOUNT|amount > 0|", "MTK_TEST_UK|Unique|CODE, DAY|", "|Not null|DAY||"},
		"referenced":  {me + ".MTK_TEST|PARENT|ID|MTK_TEST_FK|cascade"},
		"indexes":     {"MTK_TEST_PK|ID|yes|", `MTK_TEST_IX|UPPER("CODE"), "AMOUNT" desc||`, "|local|"},
		"partitions":  {"RANGE by DAY, 2 partitions", "NUMTOYMINTERVAL", "|P1|2024-01-01|", "|2024-06-01|"},
		"about":       {"Partitioned|yes", "Comment|test table", "State|valid", " MB"},
		"ddl":         {"CREATE TABLE", "PARTITION BY RANGE", "CREATE INDEX", "COMMENT ON COLUMN"},
		"triggers":    {}, "grants": {}, "used": {},
	} {
		got := get(section)
		for _, w := range wants {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q is missing", section, w)
			}
		}
	}
	if s.Open() {
		t.Error("looking opened a transaction")
	}
	// The other kinds are checked on objects that exist already; they are only read.
	done := map[string]bool{}
	for _, o := range l.List {
		if done[o.Kind] || strings.HasPrefix(o.Name, "MTK_TEST") {
			continue
		}
		done[o.Kind] = true
		sections := []string{"about", "ddl", "used"}
		switch o.Kind {
		case "PROCEDURE", "FUNCTION", "PACKAGE", "PACKAGE BODY", "TRIGGER", "TYPE", "TYPE BODY":
			sections = append(sections, "source")
		case "INDEX":
			sections = append(sections, "indexes")
		case "VIEW", "TABLE":
			sections = append(sections, "columns", "constraints", "partitions")
		}
		for _, x := range sections {
			if d, err := s.Detail(o.Owner, o.Kind, o.Name, x); err != nil {
				t.Errorf("%s %s: %v", o.Kind, x, err)
			} else if x == "about" && len(d.Rows) < 2 {
				t.Errorf("%s about: %v", o.Kind, d.Rows)
			}
		}
	}
	t.Log("other kinds read: ", done)
}
