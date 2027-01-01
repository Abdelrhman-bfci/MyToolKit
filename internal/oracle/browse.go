package oracle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Object is one entry of the object list.
type Object struct {
	Owner   string `json:"owner"`
	Kind    string `json:"kind"` // TABLE, VIEW, SEQUENCE and so on
	Name    string `json:"name"`
	Rows    string `json:"rows,omitempty"` // from the last statistics
	Comment string `json:"comment,omitempty"`
	Invalid bool   `json:"invalid,omitempty"`
	Parts   bool   `json:"parts,omitempty"` // partitioned
}

type Objects struct {
	Schema string   `json:"schema"` // the schema of the login
	List   []Object `json:"list"`
	Cut    bool     `json:"cut"`
}

// FoundColumn is a column found by name in any table or view.
type FoundColumn struct {
	Owner   string `json:"owner"`
	Table   string `json:"table"`
	Kind    string `json:"kind"`
	Column  string `json:"column"`
	Type    string `json:"type"`
	Comment string `json:"comment,omitempty"`
}

// Section is one page of details: a list, or a text such as the DDL.
type Section struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Links   []*Object  `json:"links,omitempty"` // for each row, the object it refers to
	Note    string     `json:"note,omitempty"`
	Text    string     `json:"text,omitempty"`
}

const maxObjects = 20_000
const maxFound = 500

// rows runs a dictionary query and reads everything as text.
func (s *Session) rows(ctx context.Context, q string, args ...any) ([][]string, error) {
	r, err := s.tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cts, err := r.ColumnTypes()
	if err != nil {
		return nil, err
	}
	cols := make([]Column, len(cts))
	for i, c := range cts {
		cols[i] = column(c)
	}
	vals, ptrs := scanners(len(cols))
	out := [][]string{}
	for r.Next() {
		if err := r.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			row[i], _ = show(v, cols[i])
		}
		out = append(out, row)
	}
	return out, r.Err()
}

// read runs f under the session's lock, so that Cancel stops it.
func (s *Session) read(f func(ctx context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return errClosed
	}
	ctx, stop := s.begin()
	defer stop()
	defer s.finish()
	if err := f(ctx); err != nil {
		return s.lostOr(err)
	}
	return nil
}

// Closed tells whether the login is gone, for example after a network error.
func (s *Session) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tx == nil
}

func (s *Session) Schemas() (out []string, err error) {
	out = []string{}
	err = s.read(func(ctx context.Context) error {
		rows, err := s.rows(ctx, `select username from all_users order by username`)
		for _, r := range rows {
			out = append(out, r[0])
		}
		return err
	})
	return out, err
}

// like turns what the user typed into a LIKE pattern. % works as in SQL; a _ is
// taken literally because it is part of most names.
func like(text string) string {
	t := strings.ToUpper(strings.TrimSpace(text))
	t = strings.NewReplacer(`\`, `\\`, `_`, `\_`).Replace(t)
	if strings.Contains(t, "%") {
		return t
	}
	return "%" + t + "%"
}

// Objects lists a schema. With no schema it searches all of them by name.
func (s *Session) Objects(owner, text string) (*Objects, error) {
	out := &Objects{List: []Object{}}
	if owner == "" && len(strings.Trim(text, "% ")) < 2 {
		return out, errors.New("type at least 2 letters to search all schemas")
	}
	limit := maxObjects
	if owner == "" {
		limit = maxFound
	}
	err := s.read(func(ctx context.Context) error {
		out.Schema = s.schema
		// Small queries joined here: Oracle 11g needs many seconds to join these views.
		cond, arg := "%s = :1", any(owner)
		if owner == "" {
			cond, arg = "%s like :1 escape '\\'", any(like(text))
		}
		by := func(own, name string) string {
			if owner == "" {
				return fmt.Sprintf(cond, name)
			}
			return fmt.Sprintf(cond, own)
		}
		rows, err := s.rows(ctx, fmt.Sprintf(`select * from (select owner, object_type, object_name, status from all_objects
			where object_type in ('TABLE', 'VIEW', 'MATERIALIZED VIEW', 'SEQUENCE', 'INDEX', 'SYNONYM', 'TRIGGER', 'PROCEDURE', 'FUNCTION', 'PACKAGE', 'PACKAGE BODY', 'TYPE', 'TYPE BODY')
			and object_name not like 'BIN$%%' and object_name not like 'SYS\_%%' escape '\' and %s order by object_name, owner, object_type) where rownum <= %d`, by("owner", "object_name"), limit+1), arg)
		if err != nil {
			return err
		}
		tables, err := s.rows(ctx, "select owner, table_name, num_rows, partitioned from all_tables where "+by("owner", "table_name"), arg)
		if err != nil {
			return err
		}
		comments, err := s.rows(ctx, "select owner, table_name, comments from all_tab_comments where comments is not null and "+by("owner", "table_name"), arg)
		if err != nil {
			return err
		}
		about, note := map[string][]string{}, map[string]string{}
		for _, r := range tables {
			about[r[0]+"."+r[1]] = r[2:]
		}
		for _, r := range comments {
			note[r[0]+"."+r[1]] = r[2]
		}
		for i, r := range rows {
			if i == limit {
				out.Cut = true
				break
			}
			// A materialized view also appears as a table with the same name.
			if n := len(out.List); n > 0 && r[1] == "TABLE" && out.List[n-1].Kind == "MATERIALIZED VIEW" && out.List[n-1].Name == r[2] && out.List[n-1].Owner == r[0] {
				continue
			}
			o := Object{Owner: r[0], Kind: r[1], Name: r[2], Invalid: r[3] == "INVALID"}
			if k := r[0] + "." + r[2]; o.Kind == "TABLE" || o.Kind == "VIEW" || o.Kind == "MATERIALIZED VIEW" {
				o.Comment = note[k]
				if a := about[k]; a != nil {
					o.Rows, o.Parts = a[0], a[1] == "YES"
				}
			}
			out.List = append(out.List, o)
		}
		return err
	})
	return out, err
}

// FindColumns looks for a column by its name or its comment.
func (s *Session) FindColumns(owner, text string) (out []FoundColumn, err error) {
	out = []FoundColumn{}
	if len(strings.Trim(text, "% ")) < 2 {
		return out, errors.New("type at least 2 letters")
	}
	err = s.read(func(ctx context.Context) error {
		own, args := "", []any{like(text)}
		if owner != "" {
			own = " and owner = :2"
			args = append(args, owner)
		}
		const cols = `owner, table_name, column_name, data_type, data_length, char_length, data_precision, data_scale`
		rows, err := s.rows(ctx, fmt.Sprintf(`select * from (select %s from all_tab_columns where column_name like :1 escape '\'%s and table_name not like 'BIN$%%' order by column_name, owner, table_name) where rownum <= %d`, cols, own, maxFound), args...)
		if err != nil {
			return err
		}
		notes, err := s.rows(ctx, fmt.Sprintf(`select owner, table_name, column_name, comments from all_col_comments where upper(comments) like :1 escape '\'%s and table_name not like 'BIN$%%' and rownum <= 200`, own), args...)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, r := range rows {
			seen[strings.Join(r[:3], "\x00")] = true
		}
		comment := map[string]string{}
		for _, r := range notes { // found only by its comment
			k := strings.Join(r[:3], "\x00")
			comment[k] = r[3]
			if !seen[k] && len(rows) < maxFound {
				more, err := s.rows(ctx, "select "+cols+" from all_tab_columns where owner = :1 and table_name = :2 and column_name = :3", r[0], r[1], r[2])
				if err != nil {
					return err
				}
				rows = append(rows, more...)
			}
		}
		views := map[string]bool{}
		q, a := "select owner, view_name from all_views", []any{}
		if owner != "" {
			q, a = q+" where owner = :1", []any{owner}
		}
		vs, err := s.rows(ctx, q, a...)
		for _, r := range vs {
			views[r[0]+"."+r[1]] = true
		}
		for _, r := range rows {
			kind := "TABLE"
			if views[r[0]+"."+r[1]] {
				kind = "VIEW"
			}
			out = append(out, FoundColumn{r[0], r[1], kind, r[2], typeOf(r[3], r[4], r[5], r[6], r[7]), comment[strings.Join(r[:3], "\x00")]})
		}
		return err
	})
	return out, err
}

func typeOf(t, length, chars, prec, scale string) string {
	num := func(s string) *int64 {
		var n int64
		if _, err := fmt.Sscan(s, &n); err != nil {
			return nil
		}
		return &n
	}
	at := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	return typeText(t, at(num(length)), at(num(chars)), num(prec), num(scale))
}

// Resolve finds the object behind a name in the editor, like "t", "s.t" or a synonym.
func (s *Session) Resolve(name string) (out *Object, err error) {
	var parts []string
	for _, t := range code(scan(name)) {
		if t.kind == tWord {
			parts = append(parts, strings.Trim(t.up, `"`))
		}
	}
	if len(parts) == 0 || len(parts) > 3 {
		return nil, errors.New("put the cursor on a name")
	}
	err = s.read(func(ctx context.Context) error {
		find := func(owner, name string) error {
			rows, err := s.rows(ctx, `select owner, object_type, object_name from all_objects where owner = :1 and object_name = :2 and object_type in ('TABLE', 'VIEW', 'MATERIALIZED VIEW', 'SEQUENCE', 'PROCEDURE', 'FUNCTION', 'PACKAGE', 'TYPE', 'TRIGGER', 'INDEX')
				order by case object_type when 'MATERIALIZED VIEW' then 0 when 'TABLE' then 1 else 2 end`, owner, name)
			if err != nil || len(rows) > 0 {
				if len(rows) > 0 {
					out = &Object{Owner: rows[0][0], Kind: rows[0][1], Name: rows[0][2]}
				}
				return err
			}
			rows, err = s.rows(ctx, `select o.owner, o.object_type, o.object_name from all_synonyms y join all_objects o on o.owner = y.table_owner and o.object_name = y.table_name
				where y.synonym_name = :1 and y.owner in (:2, 'PUBLIC') and o.object_type not like '%BODY' order by case y.owner when 'PUBLIC' then 1 else 0 end`, name, owner)
			if len(rows) > 0 {
				out = &Object{Owner: rows[0][0], Kind: rows[0][1], Name: rows[0][2]}
			}
			return err
		}
		if err := find(s.schema, parts[0]); err != nil || out != nil && len(parts) == 1 {
			return err
		}
		if len(parts) > 1 { // schema.table, or table.column where the first part was found above
			first := out
			out = nil
			if err := find(parts[0], parts[1]); err != nil || out != nil {
				return err
			}
			out = first
		}
		return nil
	})
	if err == nil && out == nil {
		err = fmt.Errorf("no table, view or other object named %s was found", name)
	}
	return out, err
}

var notNull = regexp.MustCompile(`^"[^"]+" IS NOT NULL$`)
var consKinds = map[string]string{"P": "Primary key", "U": "Unique", "R": "Foreign key", "C": "Check", "V": "View check", "O": "View read only"}

// consTable is the table and the columns of a constraint.
type consTable struct{ table, columns string }

// consColumns reads the columns of constraints by name. Joining this view to
// all_constraints takes seconds on old servers, two plain reads do not.
func (s *Session) consColumns(ctx context.Context, owner string, names []string) (map[string]consTable, error) {
	out := map[string]consTable{}
	for len(names) > 0 {
		n := min(len(names), 200)
		args, marks := []any{owner}, []string{}
		for i, v := range names[:n] {
			args = append(args, v)
			marks = append(marks, fmt.Sprintf(":%d", i+2))
		}
		names = names[n:]
		rows, err := s.rows(ctx, "select constraint_name, table_name, column_name from all_cons_columns where owner = :1 and constraint_name in ("+strings.Join(marks, ", ")+") order by constraint_name, position", args...)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			c := out[r[0]]
			if c.columns != "" {
				c.columns += ", "
			}
			c.table, c.columns = r[1], c.columns+r[2]
			out[r[0]] = c
		}
	}
	return out, nil
}

// Detail reads one section about an object.
func (s *Session) Detail(owner, kind, name, section string) (out *Section, err error) {
	out = &Section{Columns: []string{}, Rows: [][]string{}}
	err = s.read(func(ctx context.Context) error {
		list := func(cols string, q string, args ...any) error {
			out.Columns = strings.Split(cols, "|")
			var err error
			out.Rows, err = s.rows(ctx, q, args...)
			return err
		}
		switch section {
		case "columns":
			return s.columnList(ctx, out, owner, name)
		case "constraints":
			rows, err := s.rows(ctx, `select constraint_name, constraint_type, search_condition, r_owner, r_constraint_name, delete_rule, status, validated
				from all_constraints where owner = :1 and table_name = :2 order by decode(constraint_type, 'P', 1, 'U', 2, 'R', 3, 4), constraint_name`, owner, name)
			if err != nil {
				return err
			}
			byOwner := map[string][]string{}
			for _, r := range rows {
				byOwner[owner] = append(byOwner[owner], r[0])
			}
			own, err := s.consColumns(ctx, owner, byOwner[owner])
			if err != nil {
				return err
			}
			byOwner = map[string][]string{}
			for _, r := range rows {
				if r[1] == "R" && !slices.Contains(byOwner[r[3]], r[4]) {
					byOwner[r[3]] = append(byOwner[r[3]], r[4])
				}
			}
			far := map[string]map[string]consTable{}
			for o, names := range byOwner {
				if far[o], err = s.consColumns(ctx, o, names); err != nil {
					return err
				}
			}
			out.Columns = []string{"Name", "Type", "Columns", "Rule", "State"}
			out.Links = []*Object{}
			for _, r := range rows {
				t, rule, state := consKinds[r[1]], r[2], strings.ToLower(r[6])
				if t == "" {
					t = r[1]
				}
				var link *Object
				if r[1] == "R" {
					rule = "refers to a table you cannot see"
					if to := far[r[3]][r[4]]; to.table != "" {
						rule = r[3] + "." + to.table + " (" + to.columns + ")"
						link = &Object{Owner: r[3], Kind: "TABLE", Name: to.table}
					}
					if r[5] != "" && r[5] != "NO ACTION" {
						rule += ", on delete " + strings.ToLower(r[5])
					}
				} else if notNull.MatchString(r[2]) {
					t, rule = "Not null", ""
				}
				if r[7] != "VALIDATED" {
					state += ", old rows not checked"
				}
				out.Rows = append(out.Rows, []string{r[0], t, own[r[0]].columns, rule, state})
				out.Links = append(out.Links, link)
			}
			return err
		case "referenced":
			keys, err := s.rows(ctx, `select constraint_name from all_constraints where owner = :1 and table_name = :2 and constraint_type in ('P', 'U')`, owner, name)
			if err != nil {
				return err
			}
			names := []string{}
			for _, k := range keys {
				names = append(names, k[0])
			}
			own, err := s.consColumns(ctx, owner, names)
			if err != nil {
				return err
			}
			out.Columns = []string{"Table", "Its columns", "Point to", "Foreign key", "On delete", "State"}
			out.Links = []*Object{}
			for _, k := range keys {
				rows, err := s.rows(ctx, `select c.owner, c.table_name, c.constraint_name, c.delete_rule, c.status
					from all_constraints c where c.constraint_type = 'R' and c.r_owner = :1 and c.r_constraint_name = :2 order by c.owner, c.table_name`, owner, k[0])
				if err != nil {
					return err
				}
				byOwner := map[string][]string{}
				for _, r := range rows {
					byOwner[r[0]] = append(byOwner[r[0]], r[2])
				}
				far := map[string]map[string]consTable{}
				for o, names := range byOwner {
					if far[o], err = s.consColumns(ctx, o, names); err != nil {
						return err
					}
				}
				for _, r := range rows {
					out.Rows = append(out.Rows, []string{r[0] + "." + r[1], far[r[0]][r[2]].columns, own[k[0]].columns, r[2], strings.ToLower(r[3]), strings.ToLower(r[4])})
					out.Links = append(out.Links, &Object{Owner: r[0], Kind: "TABLE", Name: r[1]})
				}
			}
			return err
		case "indexes":
			return s.indexList(ctx, out, owner, name, kind == "INDEX")
		case "partitions":
			return s.partitionList(ctx, out, owner, name)
		case "triggers":
			err := list("Name|When|Event|State|Condition", `select trigger_name, lower(trigger_type), lower(triggering_event), lower(status), when_clause from all_triggers where table_owner = :1 and table_name = :2 order by trigger_name`, owner, name)
			for _, r := range out.Rows {
				out.Links = append(out.Links, &Object{Owner: owner, Kind: "TRIGGER", Name: r[0]})
			}
			return err
		case "grants":
			return list("User|Right|Can pass it on|Granted by", `select grantee, lower(privilege), lower(grantable), grantor from all_tab_privs where table_schema = :1 and table_name = :2 order by grantee, privilege`, owner, name)
		case "used":
			err := list("Object|Type", `select distinct owner || '.' || name, type, owner, name from all_dependencies where referenced_owner = :1 and referenced_name = :2 and not (owner = referenced_owner and name = referenced_name) order by 1, 2`, owner, name)
			for i, r := range out.Rows {
				out.Links = append(out.Links, &Object{Owner: r[2], Kind: r[1], Name: r[3]})
				out.Rows[i] = r[:2]
			}
			return err
		case "about":
			return s.about(ctx, out, owner, kind, name)
		case "source":
			rows, err := s.rows(ctx, `select text from all_source where owner = :1 and type = :2 and name = :3 order by line`, owner, kind, name)
			var sb strings.Builder
			for _, r := range rows {
				sb.WriteString(r[0])
			}
			if err == nil && sb.Len() == 0 {
				return errors.New("the source is not visible to this user")
			}
			out.Text = "create or replace " + strings.TrimRight(sb.String(), " \r\n\t") + "\n/\n"
			return err
		case "ddl":
			return s.ddl(ctx, out, owner, kind, name)
		}
		return errors.New("unknown section")
	})
	return out, err
}

func (s *Session) columnList(ctx context.Context, out *Section, owner, name string) error {
	keys := map[string][]string{}
	rows, err := s.rows(ctx, `select distinct k.column_name, c.constraint_type from all_constraints c join all_cons_columns k on k.owner = c.owner and k.constraint_name = c.constraint_name and k.table_name = c.table_name
		where c.owner = :1 and c.table_name = :2 and c.constraint_type in ('P', 'U', 'R') order by 2`, owner, name)
	if err != nil {
		return err
	}
	for _, r := range rows {
		keys[r[0]] = append(keys[r[0]], map[string]string{"P": "PK", "U": "unique", "R": "FK"}[r[1]])
	}
	parts, err := s.rows(ctx, `select column_name from all_part_key_columns where owner = :1 and name = :2 and object_type = 'TABLE'`, owner, name)
	if err != nil {
		return err
	}
	for _, r := range parts {
		keys[r[0]] = append(keys[r[0]], "partition")
	}
	rows, err = s.rows(ctx, `select c.column_id, c.column_name, c.data_type, c.data_length, c.char_length, c.data_precision, c.data_scale, c.char_used, c.nullable, c.data_default, c.virtual_column, c.num_distinct, c.num_nulls, m.comments
		from all_tab_cols c left join all_col_comments m on m.owner = c.owner and m.table_name = c.table_name and m.column_name = c.column_name
		where c.owner = :1 and c.table_name = :2 and c.hidden_column = 'NO' order by c.column_id`, owner, name)
	out.Columns = []string{"#", "Name", "Type", "Key", "Null", "Default", "Different values", "Nulls", "Comment"}
	for _, r := range rows {
		t := typeOf(r[2], r[3], r[4], r[5], r[6])
		if r[7] == "C" && strings.HasPrefix(t, "VARCHAR2(") {
			t = strings.TrimSuffix(t, ")") + " CHAR)"
		}
		null, def := "yes", strings.TrimSpace(r[9])
		if r[8] == "N" {
			null = "no"
		}
		if r[10] == "YES" {
			def = "computed: " + def
		}
		out.Rows = append(out.Rows, []string{r[0], r[1], t, strings.Join(keys[r[1]], ", "), null, def, r[11], r[12], r[13]})
	}
	return err
}

func (s *Session) indexList(ctx context.Context, out *Section, owner, name string, one bool) error {
	where := `i.table_owner = :1 and i.table_name = :2`
	if one {
		where = `i.owner = :1 and i.index_name = :2`
	}
	rows, err := s.rows(ctx, `select i.owner, i.index_name, i.uniqueness, i.index_type, i.status, i.visibility, p.locality, i.tablespace_name, i.table_owner, i.table_name, i.num_rows, i.last_analyzed
		from all_indexes i left join all_part_indexes p on p.owner = i.owner and p.index_name = i.index_name where `+where+` and i.index_type <> 'LOB' order by i.uniqueness desc, i.index_name`, owner, name)
	if err != nil {
		return err
	}
	cols, err := s.rows(ctx, `select i.index_owner, i.index_name, i.column_position, i.column_name, i.descend from all_ind_columns i where `+strings.Replace(where, "i.owner", "i.index_owner", 1)+` order by i.index_owner, i.index_name, i.column_position`, owner, name)
	if err != nil {
		return err
	}
	exprs, err := s.rows(ctx, `select i.index_owner, i.index_name, i.column_position, i.column_expression from all_ind_expressions i where `+strings.Replace(where, "i.owner", "i.index_owner", 1), owner, name)
	if err != nil {
		return err
	}
	ex, names := map[string]string{}, map[string][]string{}
	for _, r := range exprs {
		ex[strings.Join(r[:3], "\x00")] = r[3]
	}
	for _, r := range cols {
		c := r[3]
		if e := ex[strings.Join(r[:3], "\x00")]; e != "" {
			c = e
		}
		if r[4] == "DESC" {
			c += " desc"
		}
		k := r[0] + "\x00" + r[1]
		names[k] = append(names[k], c)
	}
	out.Columns = []string{"Name", "Columns", "Unique", "Type", "State", "Partitions", "Tablespace"}
	for _, r := range rows {
		unique, state := "", strings.ToLower(r[4])
		if r[2] == "UNIQUE" {
			unique = "yes"
		}
		if r[4] == "N/A" {
			state = "see partitions"
		}
		if r[5] == "INVISIBLE" {
			state += ", invisible"
		}
		n := r[1]
		if r[0] != owner {
			n = r[0] + "." + n
		}
		out.Rows = append(out.Rows, []string{n, strings.Join(names[r[0]+"\x00"+r[1]], ", "), unique, strings.ToLower(r[3]), state, strings.ToLower(r[6]), r[7]})
		if one {
			out.Links = append(out.Links, &Object{Owner: r[8], Kind: "TABLE", Name: r[9]})
			out.Note = "On " + r[8] + "." + r[9]
		}
	}
	return nil
}

func (s *Session) partitionList(ctx context.Context, out *Section, owner, name string) error {
	head, err := s.rows(ctx, `select partitioning_type, subpartitioning_type, interval from all_part_tables where owner = :1 and table_name = :2`, owner, name)
	if err != nil {
		return err
	}
	out.Columns = []string{"#", "Name", "Up to or values", "Rows", "Subpartitions", "Tablespace", "Compressed", "Statistics from"}
	if len(head) == 0 {
		out.Note = "This table is not partitioned."
		return nil
	}
	keys := func(view string) (string, error) {
		r, err := s.rows(ctx, `select column_name from `+view+` where owner = :1 and name = :2 and object_type = 'TABLE' order by column_position`, owner, name)
		var n []string
		for _, k := range r {
			n = append(n, k[0])
		}
		return strings.Join(n, ", "), err
	}
	by, err := keys("all_part_key_columns")
	if err != nil {
		return err
	}
	out.Rows, err = s.rows(ctx, `select partition_position, partition_name, high_value, num_rows, subpartition_count, tablespace_name, lower(compression), last_analyzed from all_tab_partitions where table_owner = :1 and table_name = :2 order by partition_position`, owner, name)
	if err != nil {
		return err
	}
	out.Note = fmt.Sprintf("%s by %s, %d partitions", head[0][0], by, len(out.Rows))
	if head[0][2] != "" {
		out.Note += ". New ones are made by themselves: " + head[0][2]
	}
	if head[0][1] != "NONE" && head[0][1] != "" {
		sub, err := keys("all_subpart_key_columns")
		if err != nil {
			return err
		}
		out.Note += ". Subpartitions: " + head[0][1] + " by " + sub
	}
	for _, r := range out.Rows {
		if m := toDate.FindStringSubmatch(r[2]); m != nil && strings.TrimSpace(r[2]) == m[0] {
			r[2] = strings.TrimSuffix(strings.TrimSpace(m[1]), " 00:00:00")
		}
	}
	return nil
}

var toDate = regexp.MustCompile(`(?:TO_DATE\('|TIMESTAMP')\s*([^']+)'(?:, '[^']*', '[^']*'\))?`)

func (s *Session) about(ctx context.Context, out *Section, owner, kind, name string) error {
	out.Columns = []string{"Property", "Value"}
	add := func(labels string, q string, args ...any) error {
		rows, err := s.rows(ctx, q, args...)
		if err != nil || len(rows) == 0 {
			return err
		}
		for i, l := range strings.Split(labels, "|") {
			if v := rows[0][i]; v != "" {
				out.Rows = append(out.Rows, []string{l, v})
			}
		}
		return nil
	}
	var err error
	switch kind {
	case "SEQUENCE":
		err = add("Next value on disk|Step|Smallest|Largest|Starts again at the end|Cached values|Kept in order|Used so far", `select last_number, increment_by, min_value, max_value, decode(cycle_flag, 'Y', 'yes', 'no'), cache_size, decode(order_flag, 'Y', 'yes', 'no'),
			case when increment_by > 0 and max_value > min_value then to_char(round((last_number - min_value) / (max_value - min_value) * 100, 4), 'FM990.0999') || ' %' end from all_sequences where sequence_owner = :1 and sequence_name = :2`, owner, name)
		out.Note = "With a cache, the next value can be lower than the one on disk. Looking here does not use up a value."
	case "SYNONYM":
		err = add("Points to|Database link", `select table_owner || '.' || table_name, db_link from all_synonyms where owner = :1 and synonym_name = :2`, owner, name)
	case "TABLE", "MATERIALIZED VIEW":
		err = add("Rows, from statistics|Statistics from|Average row, bytes|Tablespace|Partitioned|Compressed|Temporary|Comment", `select t.num_rows, t.last_analyzed, t.avg_row_len, t.tablespace_name, lower(t.partitioned), lower(t.compression), decode(t.temporary, 'Y', 'yes', 'no'), c.comments
			from all_tables t left join all_tab_comments c on c.owner = t.owner and c.table_name = t.table_name where t.owner = :1 and t.table_name = :2`, owner, name)
		if err == nil { // sizes are only visible to the owner and to DBAs
			for _, q := range []string{`dba_segments where owner = :1`, `user_segments where user = :1`} {
				var mb sql.NullString
				e := s.tx.QueryRowContext(ctx, `select to_char(sum(bytes) / 1048576, 'FM999,999,990.00') || ' MB' from `+q+` and segment_name = :2`, owner, name).Scan(&mb)
				if lost(e) {
					return e
				}
				if e == nil && mb.String != "" && mb.String != " MB" {
					out.Rows = append(out.Rows, []string{"Size without indexes and LOBs", mb.String})
					break
				}
			}
		}
	}
	if err != nil {
		return err
	}
	return add("Created|Last DDL|State", `select created, last_ddl_time, lower(status) from all_objects where owner = :1 and object_type = :2 and object_name = :3 and rownum = 1`, owner, kind, name)
}

func (s *Session) ddl(ctx context.Context, out *Section, owner, kind, name string) error {
	_, err := s.tx.ExecContext(ctx, `begin
		dbms_metadata.set_transform_param(dbms_metadata.session_transform, 'SQLTERMINATOR', true);
		dbms_metadata.set_transform_param(dbms_metadata.session_transform, 'PRETTY', true);
		dbms_metadata.set_transform_param(dbms_metadata.session_transform, 'STORAGE', false); end;`)
	if err != nil {
		return err
	}
	t := map[string]string{"PACKAGE": "PACKAGE_SPEC", "TYPE": "TYPE_SPEC"}[kind]
	if t == "" {
		t = strings.ReplaceAll(kind, " ", "_")
	}
	var text sql.NullString
	if err := s.tx.QueryRowContext(ctx, `select dbms_metadata.get_ddl(:1, :2, :3) from dual`, t, name, owner).Scan(&text); err != nil {
		if strings.Contains(err.Error(), "ORA-31603") {
			return errors.New("this user may not read the DDL of " + owner + "." + name)
		}
		return err
	}
	out.Text = strings.TrimSpace(text.String) + "\n"
	if kind != "TABLE" && kind != "VIEW" && kind != "MATERIALIZED VIEW" {
		return nil
	}
	// Indexes and comments belong to a table but are not part of its own DDL.
	for _, dep := range []string{"INDEX", "COMMENT"} {
		if dep == "INDEX" && kind == "VIEW" {
			continue
		}
		var more sql.NullString
		if err := s.tx.QueryRowContext(ctx, `select dbms_metadata.get_dependent_ddl(:1, :2, :3) from dual`, dep, name, owner).Scan(&more); err == nil && more.String != "" {
			out.Text += "\n" + strings.TrimSpace(more.String) + "\n"
		} else if lost(err) {
			return err
		}
	}
	return nil
}
