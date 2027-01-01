package oracle

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	ora "github.com/sijms/go-ora/v2"
)

func quote(n string) string { return `"` + strings.ReplaceAll(n, `"`, `""`) + `"` }

// tableColumns finds a table, also through a synonym, and describes its
// columns. The table is empty when the name is a view or something else.
func (s *Session) tableColumns(owner, name string) (string, string, map[string]Column, error) {
	if owner == "" {
		owner = s.schema
	}
	for range 2 {
		rows, err := s.tx.Query(`select c.column_name, c.data_type, c.data_length, c.char_length, c.data_precision, c.data_scale, c.nullable, c.virtual_column
			from all_tab_cols c, all_tables t where t.owner = :1 and t.table_name = :2 and c.owner = t.owner and c.table_name = t.table_name and c.hidden_column = 'NO'`, owner, name)
		if err != nil {
			return "", "", nil, err
		}
		cols := map[string]Column{}
		for rows.Next() {
			var c Column
			var length, chars int64
			var prec, scale *int64
			var nullable, virtual string
			if err := rows.Scan(&c.Name, &c.dataType, &length, &chars, &prec, &scale, &nullable, &virtual); err != nil {
				rows.Close()
				return "", "", nil, err
			}
			c.Type = typeText(c.dataType, length, chars, prec, scale)
			c.NotNull = nullable == "N"
			c.Fixed = virtual == "YES" || !canEdit(c.dataType)
			cols[c.Name] = c
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return "", "", nil, err
		}
		if len(cols) > 0 {
			return owner, name, cols, nil
		}
		var o, t string
		err = s.tx.QueryRow(`select table_owner, table_name from (select table_owner, table_name from all_synonyms where synonym_name = :1 and owner in (:2, 'PUBLIC') and db_link is null
			order by case owner when 'PUBLIC' then 1 else 0 end) where rownum = 1`, name, owner).Scan(&o, &t)
		if err != nil {
			if lost(err) {
				return "", "", nil, err
			}
			return "", "", nil, nil
		}
		owner, name = o, t
	}
	return "", "", nil, nil
}

func typeText(t string, length, chars int64, prec, scale *int64) string {
	switch t {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR":
		return fmt.Sprintf("%s(%d)", t, chars)
	case "RAW":
		return fmt.Sprintf("RAW(%d)", length)
	case "NUMBER":
		switch {
		case prec == nil && scale != nil && *scale == 0:
			return "INTEGER"
		case prec == nil:
			return t
		case scale == nil || *scale == 0:
			return fmt.Sprintf("NUMBER(%d)", *prec)
		}
		return fmt.Sprintf("NUMBER(%d,%d)", *prec, *scale)
	}
	return t
}

func canEdit(t string) bool {
	switch t {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR", "NUMBER", "FLOAT", "BINARY_DOUBLE", "BINARY_FLOAT", "DATE", "CLOB", "NCLOB", "RAW":
		return true
	}
	return strings.HasPrefix(t, "TIMESTAMP") && !strings.Contains(t, "LOCAL")
}

// Change is one edited, new or deleted row. A nil value is null.
type Change struct {
	Action string             `json:"action"` // update, insert or delete
	RowID  string             `json:"rowId"`
	Values map[string]*string `json:"values"`
	Old    map[string]*string `json:"old"` // what the grid showed before
}

// Apply writes the changes of the grid, without committing. All of them are
// written or, when one fails, none.
func (s *Session) Apply(owner, table string, changes []Change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return errClosed
	}
	if s.Conn.ReadOnly {
		return errors.New("This connection is read only")
	}
	_, _, cols, err := s.tableColumns(owner, table)
	if err == nil && len(cols) == 0 {
		err = errors.New("the table was not found")
	}
	if err != nil {
		return clean(err)
	}
	if _, err := s.tx.Exec("SAVEPOINT mtk_edit"); err != nil {
		return s.lostOr(err)
	}
	for i, c := range changes {
		if err := s.applyOne(quote(owner)+"."+quote(table), cols, c); err != nil {
			if lost(err) {
				return s.lostOr(err)
			}
			if _, e := s.tx.Exec("ROLLBACK TO SAVEPOINT mtk_edit"); e != nil {
				return fmt.Errorf("%w. Undoing the other edits also failed, so roll back: %w", clean(err), clean(e))
			}
			s.refreshOpen()
			return fmt.Errorf("Nothing was saved. Edit %d of %d (%s): %w", i+1, len(changes), c.Action, clean(err))
		}
	}
	s.refreshOpen()
	return nil
}

func (s *Session) lostOr(err error) error {
	r := Result{}
	s.fail(&r, "", err)
	return errors.New(r.Error)
}

func (s *Session) applyOne(table string, cols map[string]Column, c Change) error {
	if c.Action != "insert" {
		if err := s.unchanged(table, cols, c); err != nil {
			return err
		}
	}
	var names, marks []string
	var args []any
	for n, v := range c.Values {
		col, ok := cols[n]
		if !ok || col.Fixed {
			return fmt.Errorf("column %s cannot be edited", n)
		}
		mark, arg, err := s.value(col, v, len(args)+1)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		names = append(names, quote(n))
		marks = append(marks, mark)
		args = append(args, arg)
	}
	var q string
	switch c.Action {
	case "delete":
		q, args = "delete from "+table+" where rowid = :1", []any{c.RowID}
	case "insert":
		if len(names) == 0 {
			return errors.New("the new row has no values")
		}
		q = "insert into " + table + " (" + strings.Join(names, ", ") + ") values (" + strings.Join(marks, ", ") + ")"
	case "update":
		if len(names) == 0 {
			return nil
		}
		for i := range names {
			names[i] += " = " + marks[i]
		}
		args = append(args, c.RowID)
		q = fmt.Sprintf("update %s set %s where rowid = :%d", table, strings.Join(names, ", "), len(args))
	default:
		return errors.New("unknown edit")
	}
	res, err := s.tx.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("%d rows were touched instead of 1", n)
	}
	return nil
}

// unchanged locks the row and compares it with what the grid showed, so an
// edit never overwrites somebody else's change.
func (s *Session) unchanged(table string, cols map[string]Column, c Change) error {
	var names []string
	for n := range c.Old {
		if col, ok := cols[n]; ok && !col.Fixed {
			names = append(names, n)
		}
	}
	list := "rowid"
	for _, n := range names {
		list += ", " + quote(n)
	}
	rows, err := s.tx.Query("select "+list+" from "+table+" where rowid = :1 for update nowait", c.RowID)
	if err != nil {
		if strings.Contains(err.Error(), "ORA-00054") {
			return errors.New("another session is changing this row now")
		}
		return err
	}
	defer rows.Close()
	cts, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return errors.New("the row was deleted by somebody else")
	}
	vals, ptrs := scanners(len(cts))
	if err := rows.Scan(ptrs...); err != nil {
		return err
	}
	for i, n := range names {
		t, null := show(vals[i+1], column(cts[i+1]))
		old := c.Old[n]
		if null != (old == nil) || old != nil && *old != t {
			return fmt.Errorf("somebody else changed %s in this row. Run the query again to see the new value", n)
		}
	}
	return nil
}

var isNumber = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// decimal puts in the decimal sign of the session, which ALTER SESSION can change.
func decimal(mark string) string {
	return "replace(" + mark + ", '.', (select substr(value, 1, 1) from nls_session_parameters where parameter = 'NLS_NUMERIC_CHARACTERS'))"
}

// value gives the SQL for a value and what to bind to it.
func (s *Session) value(c Column, v *string, n int) (string, any, error) {
	mark := fmt.Sprintf(":%d", n)
	if v == nil {
		return mark, "", nil // Oracle treats an empty text as null
	}
	t := *v
	switch dt := c.dataType; {
	case dt == "NVARCHAR2" || dt == "NCHAR":
		return mark, ora.NVarChar(t), nil
	case dt == "NCLOB":
		return mark, ora.NClob{String: t, Valid: true}, nil
	case dt == "VARCHAR2" || dt == "CHAR" || dt == "CLOB":
		if bad := s.unstorable(t); bad != "" {
			return "", nil, fmt.Errorf("this column cannot store %s, because the database character set is %s. They would become ¿", bad, s.charset)
		}
		if dt == "CLOB" {
			return mark, ora.Clob{String: t, Valid: true}, nil
		}
		return mark, t, nil
	case dt == "NUMBER" || dt == "FLOAT":
		t = strings.TrimSpace(t)
		if !isNumber.MatchString(t) {
			return "", nil, fmt.Errorf("%q is not a number", t)
		}
		return "to_number(" + decimal(mark) + ")", t, nil
	case strings.HasPrefix(dt, "BINARY_"):
		if t = strings.TrimSpace(t); !isNumber.MatchString(t) {
			return "", nil, fmt.Errorf("%q is not a number", t)
		}
		return "to_" + strings.ToLower(dt) + "(" + decimal(mark) + ")", t, nil
	case dt == "DATE":
		d, err := parseTime(t)
		if err != nil {
			return "", nil, err
		}
		return "to_date(" + mark + ", 'YYYY-MM-DD HH24:MI:SS')", d.Format("2006-01-02 15:04:05"), nil
	case strings.HasPrefix(dt, "TIMESTAMP"):
		d, err := parseTime(t)
		if err != nil {
			return "", nil, err
		}
		if strings.Contains(dt, "ZONE") {
			return "to_timestamp_tz(" + mark + ", 'YYYY-MM-DD HH24:MI:SS.FF9 TZH:TZM')", d.Format("2006-01-02 15:04:05.000000000 -07:00"), nil
		}
		return "to_timestamp(" + mark + ", 'YYYY-MM-DD HH24:MI:SS.FF9')", d.Format("2006-01-02 15:04:05.000000000"), nil
	case dt == "RAW":
		if _, err := hex.DecodeString(t); err != nil {
			return "", nil, errors.New("enter hexadecimal digits, for example 00FF")
		}
		return "hextoraw(" + mark + ")", t, nil
	}
	return "", nil, errors.New("this type cannot be edited here")
}

func (s *Session) describe(r *Result, name string) {
	r.Kind = "query"
	ts := code(scan(name))
	owner, table := s.schema, ""
	if len(ts) == 3 && ts[1].up == "." {
		owner, table = strings.Trim(ts[0].up, `"`), strings.Trim(ts[2].up, `"`)
	} else if len(ts) == 1 {
		table = strings.Trim(ts[0].up, `"`)
	} else {
		r.Error = "Enter one name after DESC"
		return
	}
	s.query(r, `select column_name, data_type || case when data_type like '%CHAR%' then '(' || char_length || ')' when data_type = 'NUMBER' and data_precision is not null then '(' || data_precision || case when data_scale > 0 then ',' || data_scale end || ')' end type,
		case nullable when 'N' then 'NOT NULL' end nullable, data_default from all_tab_columns where (owner, table_name) in (select :1, :2 from dual union all select table_owner, table_name from all_synonyms where synonym_name = :3 and owner in (:4, 'PUBLIC')) order by owner, column_id`,
		[]any{owner, table, table, owner})
	if r.Error == "" && r.Page.Error == "" && len(r.Page.Rows) == 0 {
		r.Error = "No table or view named " + name + " was found"
	}
}

// Names are the tables, views and columns offered while typing.
type Names struct {
	Schema string              `json:"schema"`
	Tables map[string][]string `json:"tables"`
	Cut    bool                `json:"cut"`
}

const maxNames = 60_000

func (s *Session) Names() (*Names, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return nil, errClosed
	}
	n := &Names{Schema: s.schema, Tables: map[string][]string{}}
	rows, err := s.tx.Query(`select table_name, column_name from all_tab_columns where owner = :1 and table_name not like 'BIN$%' order by table_name, column_id`, s.schema)
	if err != nil {
		return nil, clean(err)
	}
	defer rows.Close()
	k := 0
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			return nil, clean(err)
		}
		n.Tables[t] = append(n.Tables[t], c)
		if k++; k >= maxNames {
			n.Cut = true
			break
		}
	}
	return n, clean(rows.Err())
}
