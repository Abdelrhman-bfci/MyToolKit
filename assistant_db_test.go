package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mytoolkit/internal/oracle"
)

// Needs MTK_ORA_TEST, like the tests of internal/oracle. It makes the table
// MTK_TEST and drops it again. Nothing is sent to an AI service.
func TestTableFacts(t *testing.T) {
	m := regexp.MustCompile(`^([^/]+)/(.+)@([^:@]+):(\d+):(\w+)$`).FindStringSubmatch(os.Getenv("MTK_ORA_TEST"))
	if m == nil {
		t.Skip("MTK_ORA_TEST is not set")
	}
	t.Setenv("MYTOOLKIT_CONFIG", t.TempDir())
	a := NewApp()
	port, _ := strconv.Atoi(m[4])
	id, err := a.SaveConnection(oracle.Conn{Name: "local", Host: m[3], Port: port, SID: m[5], User: m[1]})
	if err != nil {
		t.Fatal(err)
	}
	key := "browse:" + id
	if o, err := a.OpenSheet(key, id, m[2], false); err != nil || o.NeedPassword {
		t.Fatal("not connected", err)
	}
	defer a.db.closeAll()
	run := func(sql string) {
		t.Helper()
		if r, err := a.RunSQL(key, oracle.Split(sql)[0], nil); err != nil || r.Error != "" {
			t.Fatal(sql, err, r.Error)
		}
	}
	if o, err := a.DBResolve(key, "MTK_TEST"); err == nil {
		t.Fatal("a table MTK_TEST exists already, so it was left alone", o)
	}
	run(`create table mtk_test (id number(10) constraint mtk_test_pk primary key, parent number(10) constraint mtk_test_fk references mtk_test, code varchar2(20) not null)`)
	defer run(`drop table mtk_test purge`)
	run(`comment on column mtk_test.code is 'Ask a.b@example.com or 01005550123'`)

	p, err := a.AIPreview(Question{Conn: id, Text: "how many?", Tables: []string{"MTK_TEST", "MTK_NOT_THERE"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"table MTK_TEST\n", "  ID NUMBER(10) PK", "  CODE VARCHAR2(20", "not null -- Ask HIDDEN_1 or HIDDEN_2", "(PARENT) refers to MTK_TEST (ID)", "MTK_NOT_THERE was not found"} {
		if !strings.Contains(p.Text, w) {
			t.Errorf("%q is missing in\n%s", w, p.Text)
		}
	}
	for sql, want := range map[string]string{
		`select x.id, x.rowid from mtk_test x`:                                   "",
		`select x.idd, y.id from mtk_test x join mtk_not_there y on y.id = x.id`: "There is no table MTK_NOT_THERE. There is no column IDD in X",
		`with q as (select id from mtk_test) select q.any_name from q`:           "",
		`select u.username from all_users u`:                                     "",
	} {
		if got, err := a.CheckNames(key, sql); err != nil || strings.Join(got, ". ") != want {
			t.Errorf("%s: %v %v", sql, got, err)
		}
	}
}
