package oracle

import (
	"strings"
	"testing"
	"time"
)

func TestLighten(t *testing.T) {
	if lighten("select 1 from dual", []described{{kind: 2, name: "1"}}, false) != nil {
		t.Error("nothing large, so nothing to change")
	}
	l := lighten("select x", []described{{kind: 2, name: "ID"}, {kind: typeClob, name: "N"}, {kind: typeBlob, name: "B"}, {kind: 11, name: "MTK_ROW"}}, true)
	if want := `select q."ID" "ID", dbms_lob.substr(q."N", 1000, 1) "N", dbms_lob.getlength(q."B") "B", dbms_lob.getlength(q."N") mtk_size1, q."MTK_ROW" from (` + "\nselect x\n) q"; l.query != want {
		t.Error(l.query)
	}
	if l.size[1] != 3 || l.size[2] != 2 || l.extra != 1 {
		t.Error(l.size, l.extra)
	}
}

// Files of 2 MB in 60 rows: 120 MB that must stay in the database.
func TestLargeValues(t *testing.T) {
	s := login(t, false)
	if n := cell(t, s, "select count(*) from user_objects where object_name = 'MTK_TEST'"); n != "0" {
		t.Fatal("a table MTK_TEST exists already, so it was left alone")
	}
	must(t, s, `create table mtk_test (id number(10) primary key, pic blob, note clob, nnote nclob, name varchar2(20))`)
	t.Cleanup(func() {
		c := login(t, false)
		if r := run(t, c, "drop table mtk_test purge"); r.Error != "" {
			t.Error("MTK_TEST was not dropped: " + r.Error)
		}
	})
	must(t, s, `declare b blob; n clob; begin
  dbms_lob.createtemporary(b, true); dbms_lob.createtemporary(n, true);
  for i in 1 .. 64 loop dbms_lob.writeappend(b, 32000, utl_raw.copies(hextoraw('AB'), 32000)); end loop;
  for i in 1 .. 20 loop dbms_lob.writeappend(n, 2000, rpad('x', 1999, 'y') || 'z'); end loop;
  for i in 1 .. 60 loop insert into mtk_test values (i, b, n, 'short', 'n' || i); end loop;
  insert into mtk_test values (61, null, null, null, 'empty');
  insert into mtk_test values (62, empty_blob(), empty_clob(), 'x', 'zero');
end;
/`)
	must(t, s, "commit")
	for name, x := range map[string]struct {
		sql  string
		edit bool
	}{
		"table":      {"select * from mtk_test order by id", true},
		"condition":  {"select * from mtk_test\nwhere (id > 0 -- all\n)\norder by id", true},
		"columns":    {"select id, pic, note, nnote, name from mtk_test order by id", false},
		"same names": {"select a.id, a.pic, a.note, a.nnote, b.name, b.id from mtk_test a join mtk_test b on b.id = a.id order by a.id", false},
	} {
		b := time.Now()
		r := must(t, s, x.sql)
		took := time.Since(b)
		t.Logf("%s: %d ms", name, took.Milliseconds())
		if took > 5*time.Second {
			t.Errorf("%s: too slow, %v", name, took)
		}
		if len(r.Page.Rows) != 62 || r.Columns[0].Name != "ID" || r.Columns[1].Type != "BLOB" || (r.Table != "") != x.edit || len(r.Columns) != len(r.Page.Rows[0]) {
			t.Fatalf("%s: %d rows, %+v", name, len(r.Page.Rows), r.Columns)
		}
		a, none, zero := r.Page.Rows[0], r.Page.Rows[60], r.Page.Rows[61]
		if deref(a[1]) != "(binary, 2048000 bytes)" || len(deref(a[2])) != 1000 || deref(a[3]) != "short" || deref(a[4]) != "n1" {
			t.Errorf("%s: %.40s %d %s", name, deref(a[1]), len(deref(a[2])), deref(a[3]))
		}
		if none[1] != nil || none[2] != nil || none[3] != nil || deref(zero[1]) != "(binary, 0 bytes)" || zero[2] == nil || *zero[2] != "" {
			t.Errorf("%s: empty values %v %v", name, none, zero)
		}
		if len(r.Page.Cut) != 60 || r.Page.Cut[0] != [2]int{0, 2} {
			t.Errorf("%s: %d shortened", name, len(r.Page.Cut))
		}
		s.CloseCursor(r.Cursor)
	}
	r := must(t, s, "select * from mtk_test order by id")
	v, err := s.ReadText(r.Source[0], r.Source[1], "NOTE", r.Page.RowIDs[0])
	if err != nil || len(v) != 40000 || !strings.HasSuffix(v, "yz") {
		t.Fatal(len(v), err)
	}
	if err := s.Apply(r.Owner, r.Table, []Change{{Action: "update", RowID: r.Page.RowIDs[0], Values: map[string]*string{"NOTE": p(v + "!")}, Old: map[string]*string{"NOTE": &v}}}); err != nil {
		t.Error(err)
	}
	if n := cell(t, s, "select dbms_lob.getlength(note) from mtk_test where id = 1"); n != "40001" {
		t.Error(n)
	}
	s.End(false)
	if r := must(t, s, "select id, pic from mtk_test where id = 1 for update"); len(r.Page.Rows) != 1 {
		t.Error("for update")
	}
	s.End(false)
	if r := run(t, s, "select id, pic, nothing from mtk_test"); r.Error == "" || r.ErrorAt != 16 {
		t.Error("the place of an error must stay right", r.ErrorAt, r.Error)
	}
	ro := login(t, true)
	if r := must(t, ro, "select * from mtk_test order by id"); r.Table != "" || len(r.Source) != 2 || !r.Columns[4].Fixed || len(r.Page.RowIDs) != 62 {
		t.Error("read only", r.Table, r.Source)
	} else if v, err := ro.ReadText(r.Source[0], r.Source[1], "NOTE", r.Page.RowIDs[1]); len(v) != 40000 || err != nil {
		t.Error("read only text", len(v), err)
	}
}
