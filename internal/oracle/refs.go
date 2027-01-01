package oracle

import "strings"

// Piece is a part of a SQL text that can hold a real value.
type Piece struct {
	Kind       string // text, number or note
	Start, End int
}

// Values gives the literals, numbers and comments of a SQL text, in order.
func Values(sql string) []Piece {
	var out []Piece
	for _, t := range scan(sql) {
		if k := map[tokKind]string{tText: "text", tNumber: "number", tNote: "note"}[t.kind]; k != "" {
			out = append(out, Piece{k, t.start, t.end})
		}
	}
	return out
}

// TableRef is a table or view that a statement reads or changes.
type TableRef struct {
	Name  string // as written, in upper case: T, S.T or "t"
	Alias string // what columns are written with; the table name when there is no alias
}

// ColumnRef is a column written as alias.column.
type ColumnRef struct{ Alias, Column string }

var notAlias = map[string]bool{}

func init() {
	for w := range strings.FieldsSeq("WHERE ON JOIN LEFT RIGHT INNER FULL CROSS NATURAL GROUP ORDER HAVING UNION MINUS INTERSECT EXCEPT SET USING WHEN CONNECT START FETCH OFFSET FOR VALUES SELECT PARTITION SUBPARTITION SAMPLE PIVOT UNPIVOT MODEL LOG RETURNING LOOP OUTER WINDOW AS WITH FROM INTO") {
		notAlias[w] = true
	}
}

// References lists the tables and the alias.column pairs of a SQL text. Names
// made by WITH, functions and tables behind a database link are left out.
func References(sql string) (tables []TableRef, columns []ColumnRef) {
	ts := code(scan(sql))
	is := func(i int, p string) bool { return i >= 0 && i < len(ts) && ts[i].kind == tPunct && ts[i].up == p }
	kw := func(i int) string {
		if i < 0 {
			return ""
		}
		return word(ts, i)
	}
	closing := func(i int) int { // from "(" to just after its ")"
		for depth := 0; i < len(ts); i++ {
			if is(i, "(") {
				depth++
			} else if is(i, ")") {
				if depth--; depth == 0 {
					return i + 1
				}
			}
		}
		return i
	}
	made := map[string]bool{}
	for i := range ts {
		if (kw(i) == "WITH" || is(i, ",") || kw(i) == "RECURSIVE") && kw(i+1) != "" {
			k := i + 2
			if is(k, "(") {
				k = closing(k)
			}
			if kw(k) == "AS" && is(k+1, "(") {
				made[kw(i+1)] = true
			}
		}
	}
	seen := map[TableRef]bool{}
	inName := map[int]bool{}             // words that belong to a table name
	item := func(i int, into bool) int { // one table with its alias; gives the place after it
		if is(i, "(") {
			i = closing(i)
		} else {
			if kw(i) == "" || notAlias[kw(i)] {
				return i
			}
			r := TableRef{Name: kw(i), Alias: kw(i)}
			inName[i] = is(i+1, ".")
			i++
			for is(i, ".") && kw(i+1) != "" {
				inName[i+1] = true
				r.Name, r.Alias = r.Name+"."+kw(i+1), kw(i+1)
				i += 2
			}
			skip := made[r.Name] || r.Name == "DUAL"
			if is(i, "(") && !into {
				skip, i = true, closing(i)
			}
			if is(i, "@") {
				skip = true
				for i++; is(i, ".") || kw(i) != "" && (is(i-1, ".") || is(i-1, "@")); i++ {
					inName[i] = true
				}
			}
			if kw(i) == "PARTITION" || kw(i) == "SUBPARTITION" {
				i = closing(i + 1)
			}
			if kw(i) == "AS" {
				i++
			}
			if a := kw(i); a != "" && !notAlias[a] {
				r.Alias = a
				i++
			}
			if !skip && !seen[r] {
				seen[r] = true
				tables = append(tables, r)
			}
			return i
		}
		if kw(i) == "AS" {
			i++
		}
		if a := kw(i); a != "" && !notAlias[a] {
			i++
		}
		return i
	}
	var calls []string // the word before each open bracket
	for i := range ts {
		switch {
		case is(i, "("):
			calls = append(calls, kw(i-1))
		case is(i, ")") && len(calls) > 0:
			calls = calls[:len(calls)-1]
		}
		switch kw(i) {
		case "FROM":
			if len(calls) > 0 && (calls[len(calls)-1] == "EXTRACT" || calls[len(calls)-1] == "TRIM") {
				continue
			}
			for k := item(i+1, false); is(k, ","); {
				k = item(k+1, false)
			}
		case "JOIN":
			item(i+1, false)
		case "INTO":
			if kw(i-1) == "INSERT" || kw(i-1) == "MERGE" {
				item(i+1, true)
			}
		case "USING": // MERGE ... USING t; a join has USING (columns)
			if !is(i+1, "(") {
				item(i+1, false)
			}
		case "UPDATE":
			if p := kw(i - 1); p != "FOR" && p != "THEN" && kw(i+1) != "SET" {
				item(i+1, false)
			}
		case "DELETE":
			if p := kw(i + 1); p != "" && p != "FROM" && p != "WHERE" && kw(i-1) != "THEN" {
				item(i+1, false)
			}
		}
	}
	for i := range ts {
		if kw(i) != "" && !inName[i] && !is(i-1, ".") && is(i+1, ".") && kw(i+2) != "" && !is(i+3, ".") && !is(i+3, "(") {
			columns = append(columns, ColumnRef{kw(i), kw(i + 2)})
		}
	}
	return tables, columns
}
