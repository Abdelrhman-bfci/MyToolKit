package oracle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreAndImport(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "in.json")
	os.WriteFile(f, []byte(`{"connections":[
		{"name":"a","type":"jdbc","info":{"hostname":"h1","port":"1521","sid":"x","user":"u","password":"SECRET-BLOB","OracleConnectionType":"BASIC","RaptorConnectionType":"Oracle"}},
		{"name":"b","info":{"hostname":"h2","port":1522,"serviceName":"s","user":"sys as sysdba","OracleConnectionType":"BASIC"}},
		{"name":"c","info":{"OracleConnectionType":"TNS","user":"u"}}]}`), 0o600)
	cs, notes, err := ReadSQLDeveloper(f)
	if err != nil || len(cs) != 2 || len(notes) != 1 || cs[1].User != "sys" || cs[1].Role != "SYSDBA" || cs[1].Port != 1522 {
		t.Fatalf("%+v %v %v", cs, notes, err)
	}
	file := filepath.Join(d, "conns.json")
	s, _ := OpenStore(file)
	if n, _ := s.Import(cs); n != 2 {
		t.Error("import")
	}
	if n, _ := s.Import(cs); n != 0 {
		t.Error("imported twice")
	}
	c := s.List()[0]
	const pw = "p${x}@/:ü"
	if err := s.SetPassword(c.ID, pw); err != nil {
		t.Fatal(err)
	}
	c = s.List()[0]
	c.Color = "red"
	if _, err := s.Save(c); err != nil { // "saved" must keep the password
		t.Fatal(err)
	}
	s, err = OpenStore(file)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(c.ID)
	if p, err := got.Reveal(); err != nil || p != pw || got.Color != "red" {
		t.Errorf("%q %v", p, err)
	}
	b, _ := os.ReadFile(file)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), pw) || s.List()[0].Password != "saved" {
		t.Error("a password is readable")
	}
	h := OpenHistory(filepath.Join(d, "h.jsonl"))
	h.Add(Past{SQL: "select 1", Conn: "a"})
	h.Add(Past{SQL: "alter user x identified by y", Conn: "a"})
	h.Add(Past{SQL: "select 1", Conn: "a"})
	if l := OpenHistory(filepath.Join(d, "h.jsonl")).Find("SELECT"); len(l) != 1 || len(OpenHistory(filepath.Join(d, "h.jsonl")).Find("")) != 1 {
		t.Errorf("%v", l)
	}
}
