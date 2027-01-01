package ai

import (
	"strings"
	"testing"
)

func TestMaskSQL(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`select * from t where name = 'Mona Samir' and id = 29801011234567 and n = 5`, `select * from t where name = 'HIDDEN_1' and id = HIDDEN_2 and n = 5`},
		{`where a = 'O''Neil' and b like '%abc%' and f = 'Y'`, `where a = 'HIDDEN_1' and b like '%HIDDEN_2%' and f = 'Y'`},
		{`to_date('01/02/2026', 'DD/MM/YYYY hh24:mi:ss')`, `to_date('HIDDEN_1', 'DD/MM/YYYY hh24:mi:ss')`},
		{`x = q'[it's me]' or y = N'كريم'`, `x = q'[HIDDEN_1]' or y = N'HIDDEN_2'`},
		{"select 1 -- mail a.b@c.com or 'secret one'\nfrom t", "select 1 -- mail HIDDEN_2 or 'HIDDEN_1'\nfrom t"},
		{`where a = 'never closed 123`, `where a = 'HIDDEN_1`},
		{`where a = 'AA' or b = 'AA'`, `where a = 'HIDDEN_1' or b = 'HIDDEN_1'`},
		{`select HIDDEN_1 from t where a = 'xx'`, `select HIDDEN_1 from t where a = 'HIDDEN_2'`},
		{`where a = ''`, `where a = ''`},
	} {
		m := NewMask()
		got := m.SQL(c.in)
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
		if back := m.Show(got); back != c.in {
			t.Errorf("not the same after putting back: %s", back)
		}
	}
}

func TestMaskText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"I don't know what's wrong, isn't it?", "I don't know what's wrong, isn't it?"},
		{"find 0100 555 0123 and +201005550123 after 2026-01-01", "find HIDDEN_1 and HIDDEN_2 after 2026-01-01"},
		{"العميل رقم ٢٩٨٠١٠١١٢٣٤٥٦٧ لا يظهر", "العميل رقم HIDDEN_1 لا يظهر"},
		{"status 'ACTIVE' of TMP_20260101", "status 'HIDDEN_1' of TMP_20260101"},
		{"ORA-00942: table or view does not exist", "ORA-00942: table or view does not exist"},
	} {
		if got := NewMask().Text(c.in); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
	m := NewMask()
	m.SQL(`select 'Mona Samir' from t`)
	if got := m.Error(`PLS-00103: Encountered "Mona Samir" near 'FOO'`); strings.Contains(got, "Mona") || !strings.Contains(got, "'FOO'") {
		t.Error(got)
	}
	n := m.Copy()
	n.Text("'other value'")
	if m.Count() != 1 || n.Count() != 2 {
		t.Error("a copy must not change the first one")
	}
}
