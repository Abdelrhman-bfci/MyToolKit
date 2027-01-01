package oracle

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	src := `-- first
select 'a;b' x, q'[it's; ok]' y, "odd;name" from dual; /* ; */
update t set a = :a, b = ':no' where c = :A;
delete from t
/
set serveroutput on
exec pkg.run(1);
begin
  x := 1; y := :v;
end;
/
create or replace trigger tr before insert on t for each row
begin :new.id := 1; end;
/
set transaction read only;
select (select 1 from b where 1=1) from a
`
	got := Split(src)
	want := []struct{ verb, kind, end string }{
		{"SELECT", "query", "from dual"}, {"UPDATE", "change", "= :A"}, {"DELETE", "change", "from t"}, {"SET", "none", "on"}, {"BEGIN", "block", "end;"},
		{"BEGIN", "block", "end;"}, {"CREATE", "ddl", "end;"}, {"SET", "other", "read only"}, {"SELECT", "query", "from a"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d statements: %+v", len(got), got)
	}
	for i, w := range want {
		if g := got[i]; g.Verb != w.verb || g.Kind != w.kind || !strings.HasSuffix(g.Text, w.end) {
			t.Errorf("%d: %+v", i, g)
		}
	}
	if !reflect.DeepEqual(got[1].Binds, []string{"A"}) || !reflect.DeepEqual(got[5].Binds, []string{"V"}) || len(got[6].Binds) != 0 {
		t.Errorf("binds: %v %v %v", got[1].Binds, got[5].Binds, got[6].Binds)
	}
	if got[1].Risk != "" || got[2].Risk == "" {
		t.Errorf("risk: %q %q", got[1].Risk, got[2].Risk)
	}
	if got[4].Text != "begin pkg.run(1); end;" {
		t.Errorf("exec: %q", got[4].Text)
	}
	if got[2].Line != 4 {
		t.Errorf("line: %d", got[2].Line)
	}
}

func TestSplitEdges(t *testing.T) {
	for src, n := range map[string]int{"": 0, "-- x": 0, ";;": 0, "/": 0, "select 1 from dual": 1, "select 'open": 1, "select 1/2 from dual": 1, "select 4\n/ 2 from dual": 1, "@file.sql": 1, "q'": 1, "n'": 1, ":": 1, "\"": 1, "'": 1, "(select 1 from dual)": 1, "/*": 0, "<<a>> begin null; end;": 1} {
		if g := Split(src); len(g) != n {
			t.Errorf("%q: %+v", src, g)
		}
	}
	// Positions are in UTF-16 units, as the editor counts them.
	g := Split("select 'م😀' from dual;\nselect 2 from dual")
	if g[0].End != 22 || g[1].Start != 24 || g[1].Line != 2 {
		t.Errorf("%+v", g)
	}
	// A subquery's WHERE does not make the DELETE safe.
	if Split("delete from (select * from t where a=1)")[0].Risk == "" || Split("update t set a=(select 1 from b where c=1)")[0].Risk == "" {
		t.Error("WHERE inside parentheses was counted")
	}
	if u := bindUses("select :a, :b, :A from dual", false); len(u) != 3 {
		t.Errorf("%v", u)
	}
	if u := bindUses("begin x(:a, :A); end;", true); len(u) != 1 {
		t.Errorf("%v", u)
	}
}

func TestEditable(t *testing.T) {
	for src, want := range map[string]string{
		"select * from emp":                                                "select emp.*, emp.rowid mtk_row from emp",
		"SELECT * FROM s.emp where a=1 order by b":                         "select emp.*, emp.rowid mtk_row from s.emp where a=1 order by b",
		"select * from emp e where e.a in (select 1 from x join y on 1=1)": "select e.*, e.rowid mtk_row from emp e where e.a in (select 1 from x join y on 1=1)",
		`select * from "Emp"`:                                              `select "Emp".*, "Emp".rowid mtk_row from "Emp"`,
		"select * from a, b":                                               "",
		"select * from a join b on 1=1":                                    "",
		"select * from a natural join b":                                   "",
		"select * from (select 1 from dual)":                               "",
		"select * from a where x=1 union select * from b":                  "",
		"select a from b":                                                  "",
		"select * from t for update":                                       "",
		"select * from table(f(1))":                                        "",
		"select * from a@link":                                             "",
	} {
		_, _, q, ok := editable(src)
		if ok != (want != "") || (ok && q != want) {
			t.Errorf("%s: %v %s", src, ok, q)
		}
	}
}
