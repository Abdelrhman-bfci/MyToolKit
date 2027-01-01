package oracle

import (
	"testing"
	"time"
)

// TestBrowseSpeed only reads. It shows how long each list takes on a real table.
func TestBrowseSpeed(t *testing.T) {
	s := login(t, false)
	me := s.Schema()
	clock := func(what string, f func() (int, error)) {
		t.Helper()
		b := time.Now()
		n, err := f()
		d := time.Since(b)
		t.Logf("%-28s %6d ms, %d rows %v", what, d.Milliseconds(), n, err)
		if d > 3*time.Second {
			t.Errorf("%s takes %v", what, d)
		}
	}
	var table Object
	clock("objects", func() (int, error) {
		l, err := s.Objects(me, "")
		for _, o := range l.List {
			if o.Kind == "TABLE" && table.Name == "" {
				table = o
			}
		}
		return len(l.List), err
	})
	clock("objects, all schemas", func() (int, error) { l, err := s.Objects("", "user"); return len(l.List), err })
	clock("columns of mine", func() (int, error) { l, err := s.FindColumns(me, "id"); return len(l), err })
	clock("columns, all schemas", func() (int, error) { l, err := s.FindColumns("", "status"); return len(l), err })
	clock("schemas", func() (int, error) { l, err := s.Schemas(); return len(l), err })
	clock("resolve", func() (int, error) { _, err := s.Resolve("all_objects"); return 1, err })
	for _, x := range []string{"columns", "constraints", "referenced", "indexes", "partitions", "triggers", "grants", "used", "about", "ddl"} {
		clock(x, func() (int, error) {
			d, err := s.Detail(me, "TABLE", table.Name, x)
			if err != nil {
				return 0, err
			}
			return len(d.Rows), nil
		})
	}
}
