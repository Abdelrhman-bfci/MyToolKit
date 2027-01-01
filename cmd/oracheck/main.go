// Command oracheck tests whether the Oracle driver can do what MyToolKit needs.
// It creates nothing and changes nothing: everything runs in one read-only
// transaction, which is rolled back.
package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	ora "github.com/sijms/go-ora/v2"
	"golang.org/x/term"
)

const arabic = "مرحبا بالعالم"

// VARCHAR2 and CLOB can only hold letters of the database character set, so the
// text used for them is chosen after asking for it. NVARCHAR2 always gets Arabic.
var (
	plain    = "é€ü"
	plainSQL = `to_char(unistr('\00E9\20AC\00FC'))`
)

const arabicSQL = `unistr('\0645\0631\062D\0628\0627 \0628\0627\0644\0639\0627\0644\0645')`
const undoSQL = `select max(t.used_urec) from v$transaction t, v$session s where s.taddr = t.addr and s.audsid = userenv('sessionid')`

type check struct {
	name string
	must bool // essential for the program
	run  func(ctx context.Context, tx *sql.Tx) (string, error)
}

var errSkip = errors.New("skipped")

func main() {
	host := flag.String("host", "localhost", "database host")
	port := flag.Int("port", 1521, "listener port")
	sid := flag.String("sid", "orcl", "SID")
	user := flag.String("user", "", "schema to log in with")
	out := flag.String("out", "", "also write the results, without the password, to this file")
	flag.Parse()

	in := bufio.NewReader(os.Stdin)
	if *user == "" {
		fmt.Print("User: ")
		s, _ := in.ReadString('\n')
		*user = strings.TrimSpace(s)
	}
	if u := strings.ToUpper(*user); u == "SYS" || u == "SYSTEM" || u == "" {
		fmt.Println("Use a normal schema, not SYS or SYSTEM.")
		os.Exit(2)
	}
	fmt.Printf("Password for %s (not shown): ", *user)
	var pw string
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		if err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
		pw = string(b)
	} else {
		s, _ := in.ReadString('\n')
		pw = strings.TrimRight(s, "\r\n")
	}
	fmt.Println()

	var w io.Writer = os.Stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
		defer f.Close()
		w = io.MultiWriter(os.Stdout, f)
	}
	say := func(format string, a ...any) {
		s := fmt.Sprintf(format, a...)
		if pw != "" {
			s = strings.ReplaceAll(s, pw, "***")
		}
		fmt.Fprintln(w, s)
	}
	if !runAll(say, *host, *port, *sid, *user, pw) {
		os.Exit(1)
	}
}

func runAll(say func(string, ...any), host string, port int, sid, user, pw string) bool {
	db, err := sql.Open("oracle", ora.BuildUrl(host, port, "", user, pw, map[string]string{"SID": sid}))
	if err != nil {
		say("FAIL  connect: %v", err)
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	t := time.Now()
	if err := db.PingContext(ctx); err != nil {
		say("FAIL  log in by SID: %v", err)
		return false
	}
	say("ok    log in by SID (%d ms)", time.Since(t).Milliseconds())
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		say("FAIL  start transaction: %v", err)
		return false
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SET TRANSACTION READ ONLY"); err != nil {
		say("FAIL  read-only transaction, so nothing else was run: %v", err)
		return false
	}

	good := true
	for _, c := range checks {
		cctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
		t := time.Now()
		detail, err := func() (d string, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("the driver crashed: %v", r)
				}
			}()
			return c.run(cctx, tx)
		}()
		stop()
		ms := time.Since(t).Milliseconds()
		switch {
		case errors.Is(err, errSkip):
			say("skip  %s: %s", c.name, detail)
		case err != nil && c.must:
			good = false
			say("FAIL  %s (%d ms): %v %s", c.name, ms, err, detail)
		case err != nil:
			say("no    %s (%d ms, not essential): %v", c.name, ms, err)
		default:
			say("ok    %s (%d ms) %s", c.name, ms, detail)
		}
	}
	return good
}

func same(what, got, want string) error {
	if got == want {
		return nil
	}
	cut := func(s string) string {
		if len(s) > 80 {
			return fmt.Sprintf("%.80q... (%d bytes)", s, len(s))
		}
		return fmt.Sprintf("%q", s)
	}
	return fmt.Errorf("%s: got %s, expected %s", what, cut(got), cut(want))
}

var checks = []check{
	{"version and character sets", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var v, cs, ncs string
		err := tx.QueryRowContext(ctx, `select (select banner from v$version where rownum = 1),
			(select value from nls_database_parameters where parameter = 'NLS_CHARACTERSET'),
			(select value from nls_database_parameters where parameter = 'NLS_NCHAR_CHARACTERSET') from dual`).Scan(&v, &cs, &ncs)
		if strings.HasPrefix(cs, "AR8") || strings.Contains(cs, "UTF") {
			plain, plainSQL = arabic, "to_char("+arabicSQL+")"
		} else {
			cs += " (cannot hold Arabic)"
		}
		return fmt.Sprintf("%s, %s, %s", v, cs, ncs), err
	}},
	{"numbers keep every digit", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var a, b, c, d string
		if err := tx.QueryRowContext(ctx, `select 12345678901234567890123456789.123456789, -0.1, 100, 0.000012 from dual`).Scan(&a, &b, &c, &d); err != nil {
			return "", err
		}
		return "", errors.Join(same("large", a, "12345678901234567890123456789.123456789"), same("negative", b, "-0.1"), same("hundred", c, "100"), same("small", d, "0.000012"))
	}},
	{"dates, timestamps and null", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var d, ts, tz time.Time
		var n sql.NullString
		if err := tx.QueryRowContext(ctx, `select to_date('2024-02-29 13:14:15','yyyy-mm-dd hh24:mi:ss'),
			to_timestamp('2024-02-29 13:14:15.123456','yyyy-mm-dd hh24:mi:ss.ff'),
			to_timestamp_tz('2024-02-29 13:14:15 +03:00','yyyy-mm-dd hh24:mi:ss tzh:tzm'), null from dual`).Scan(&d, &ts, &tz, &n); err != nil {
			return "", err
		}
		err := errors.Join(same("date", d.Format("2006-01-02 15:04:05"), "2024-02-29 13:14:15"),
			same("timestamp", ts.Format("2006-01-02 15:04:05.000000"), "2024-02-29 13:14:15.123456"),
			same("time zone", tz.UTC().Format("2006-01-02 15:04:05"), "2024-02-29 10:14:15"))
		if n.Valid {
			err = errors.Join(err, errors.New("null was not null"))
		}
		return "", err
	}},
	{"column names and types, also when a name repeats", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		r, err := tx.QueryContext(ctx, `select 1 a, 'x' a, sysdate c from dual`)
		if err != nil {
			return "", err
		}
		defer r.Close()
		ts, err := r.ColumnTypes()
		if err != nil {
			return "", err
		}
		var s []string
		for _, c := range ts {
			s = append(s, c.Name()+" "+c.DatabaseTypeName())
		}
		if len(ts) != 3 || ts[0].Name() != "A" || ts[1].Name() != "A" || ts[2].Name() != "C" {
			return "", fmt.Errorf("got %v", s)
		}
		return strings.Join(s, ", "), nil
	}},
	{"text from the database", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var s, n string
		if err := tx.QueryRowContext(ctx, "select "+arabicSQL+", "+plainSQL+" from dual").Scan(&n, &s); err != nil {
			return "", err
		}
		return "NVARCHAR2 " + arabic + ", VARCHAR2 " + plain, errors.Join(same("NVARCHAR2", n, arabic), same("VARCHAR2", s, plain))
	}},
	{"text as bind variables", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var s, n string
		var eq int
		q := "select :1, :2, case when :3 = " + arabicSQL + " and :4 = " + plainSQL + " then 1 else 0 end from dual"
		if err := tx.QueryRowContext(ctx, q, ora.NVarChar(arabic), plain, ora.NVarChar(arabic), plain).Scan(&n, &s, &eq); err != nil {
			return "", err
		}
		err := errors.Join(same("NVARCHAR2", n, arabic), same("VARCHAR2", s, plain))
		if eq != 1 {
			err = errors.Join(err, errors.New("Oracle received different text"))
		}
		return "", err
	}},
	{"100,000 rows, and stopping early", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		q := `select level, rpad('x', 100, 'x') from dual connect by level <= 100000`
		t := time.Now()
		r, err := tx.QueryContext(ctx, q)
		if err != nil {
			return "", err
		}
		defer r.Close()
		var n, sum, first int64
		var s string
		for r.Next() {
			var k int64
			if err := r.Scan(&k, &s); err != nil {
				return "", err
			}
			if n == 0 {
				first = time.Since(t).Milliseconds()
			}
			n++
			sum += k
		}
		if err := r.Err(); err != nil {
			return "", err
		}
		all := time.Since(t).Milliseconds()
		if n != 100000 || sum != 5000050000 {
			return "", fmt.Errorf("got %d rows with sum %d", n, sum)
		}
		r2, err := tx.QueryContext(ctx, q)
		if err != nil {
			return "", err
		}
		for k := 0; k < 50 && r2.Next(); k++ {
		}
		t = time.Now()
		if err := r2.Close(); err != nil {
			return "", err
		}
		var one int
		if err := tx.QueryRowContext(ctx, `select 1 from dual`).Scan(&one); err != nil {
			return "", fmt.Errorf("after stopping early: %w", err)
		}
		return fmt.Sprintf("first row %d ms, all %d ms, stop after 50 rows %d ms", first, all, time.Since(t).Milliseconds()), nil
	}},
	{"CLOB, 1.2 million characters", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var c ora.Clob
		_, err := tx.ExecContext(ctx, "declare c clob; begin dbms_lob.createtemporary(c, true); for i in 1..400 loop dbms_lob.append(c, to_clob(rpad('x', 2997, 'x') || substr("+plainSQL+", 1, 3))); end loop; :1 := c; end;", ora.Out{Dest: &c, Size: 10000000})
		if err != nil {
			return "", err
		}
		return "", same("text", c.String, strings.Repeat(strings.Repeat("x", 2997)+string([]rune(plain)[:3]), 400))
	}},
	{"NCLOB column with Arabic, 13,013 characters", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var c string
		q := "select to_nclob(" + arabicSQL + ")"
		for range 10 {
			q += "||to_nclob(rpad(" + arabicSQL + ", 1300, " + arabicSQL + "))"
		}
		if err := tx.QueryRowContext(ctx, q+" from dual").Scan(&c); err != nil {
			return "", err
		}
		return fmt.Sprint(len([]rune(c)), " characters"), same("NCLOB", c, strings.Repeat(arabic, 1001))
	}},
	{"CLOB and BLOB as columns", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var c string
		var b []byte
		if err := tx.QueryRowContext(ctx, `select to_clob(rpad('a', 4000, 'a')) || to_clob(rpad('b', 4000, 'b')), to_blob(hextoraw('00FF10AB')) from dual`).Scan(&c, &b); err != nil {
			return "", err
		}
		err := same("CLOB", c, strings.Repeat("a", 4000)+strings.Repeat("b", 4000))
		if !bytes.Equal(b, []byte{0, 0xff, 0x10, 0xab}) {
			err = errors.Join(err, fmt.Errorf("BLOB: got % x", b))
		}
		return "", err
	}},
	{"REF CURSOR", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var c ora.RefCursor
		if _, err := tx.ExecContext(ctx, `begin open :1 for select level n, 'row ' || level t from dual connect by level <= 1000; end;`, sql.Out{Dest: &c}); err != nil {
			return "", err
		}
		defer c.Close()
		r, err := ora.WrapRefCursor(ctx, tx, &c)
		if err != nil {
			return "", err
		}
		defer r.Close()
		cols, _ := r.Columns()
		n := 0
		for r.Next() {
			var k int
			var s string
			if err := r.Scan(&k, &s); err != nil {
				return "", err
			}
			n++
			if k != n || s != fmt.Sprint("row ", n) {
				return "", fmt.Errorf("row %d is %d %q", n, k, s)
			}
		}
		if r.Err() != nil || n != 1000 {
			return "", fmt.Errorf("got %d rows: %v", n, r.Err())
		}
		return fmt.Sprint(n, " rows, columns ", cols), nil
	}},
	{"DBMS_OUTPUT, with accents and a long line", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		if _, err := tx.ExecContext(ctx, "begin dbms_output.enable(null); dbms_output.put_line('one'); dbms_output.put_line("+plainSQL+"); dbms_output.put_line(rpad('z', 10000, 'z')); end;"); err != nil {
			return "", err
		}
		var got []string
		for len(got) < 10 {
			var line sql.NullString
			var status int
			if _, err := tx.ExecContext(ctx, `begin dbms_output.get_line(:1, :2); end;`, ora.Out{Dest: &line, Size: 32767}, sql.Out{Dest: &status}); err != nil {
				return "", err
			}
			if status != 0 {
				break
			}
			got = append(got, line.String)
		}
		return fmt.Sprint(len(got), " lines"), same("output", strings.Join(got, "\n"), "one\n"+plain+"\n"+strings.Repeat("z", 10000))
	}},
	{"PL/SQL errors name their line", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		_, run := tx.ExecContext(ctx, "begin\n  null;\n  raise_application_error(-20001, 'boom');\nend;")
		_, comp := tx.ExecContext(ctx, "begin\n  null;\n  mtk_no_such_thing;\nend;")
		if run == nil || !strings.Contains(run.Error(), "ORA-20001") || !strings.Contains(run.Error(), "line 3") {
			return "", fmt.Errorf("run error: %v", run)
		}
		if comp == nil || !strings.Contains(comp.Error(), "PLS-00201") || !strings.Contains(comp.Error(), "line 3") {
			return "", fmt.Errorf("compile error: %v", comp)
		}
		return "", nil
	}},
	{"object list and DDL", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var n int
		if err := tx.QueryRowContext(ctx, `select count(*) from user_objects`).Scan(&n); err != nil {
			return "", err
		}
		var name sql.NullString
		if err := tx.QueryRowContext(ctx, `select min(table_name) from user_tables where temporary = 'N' and nested = 'NO' and iot_type is null and table_name not like '%$%'`).Scan(&name); err != nil {
			return "", err
		}
		if !name.Valid {
			return fmt.Sprintf("%d objects, but no table to describe", n), errSkip
		}
		var ddl string
		if err := tx.QueryRowContext(ctx, `select dbms_metadata.get_ddl('TABLE', :1) from dual`, name.String).Scan(&ddl); err != nil {
			return "", err
		}
		if !strings.Contains(ddl, "CREATE TABLE") {
			return "", errors.New("the DDL has no CREATE TABLE")
		}
		return fmt.Sprintf("%d objects, DDL of one table: %d characters", n, len(ddl)), nil
	}},
	{"sessions and locks (needs DBA rights)", false, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var s, l int
		err := tx.QueryRowContext(ctx, `select (select count(*) from v$session), (select count(*) from v$lock) from dual`).Scan(&s, &l)
		return fmt.Sprintf("%d sessions, %d locks", s, l), err
	}},
	{"Oracle refuses writes, and nothing was changed", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var name, records sql.NullString
		if err := tx.QueryRowContext(ctx, "select min(table_name) from user_tables where temporary = 'N' and nested = 'NO' and iot_type is null and table_name not like '%$%'").Scan(&name); err != nil {
			return "", err
		}
		if name.Valid { // asks to lock no rows at all; read-only must still refuse it
			var x int
			err := tx.QueryRowContext(ctx, `select 1 from "`+name.String+`" where 1 = 0 for update`).Scan(&x)
			if err == nil || !strings.Contains(err.Error(), "ORA-01456") {
				return "", fmt.Errorf("expected ORA-01456, got %v", err)
			}
		}
		// Without a change the session has no transaction, so this gives null.
		// Do not ask for local_transaction_id: that opens one in read-only mode.
		if err := tx.QueryRowContext(ctx, undoSQL).Scan(&records); err != nil {
			if strings.Contains(err.Error(), "ORA-00942") {
				return "writes refused; undo cannot be read without DBA rights", nil
			}
			return "", err
		}
		if records.Valid {
			return "", fmt.Errorf("the session has an open transaction with %s undo records", records.String)
		}
		return "writes refused, no open transaction", nil
	}},
	// Last, because a driver that cancels badly can lose the connection. The
	// query ends by itself after a while, even when cancelling fails.
	{"cancel a running query and keep the session", true, func(ctx context.Context, tx *sql.Tx) (string, error) {
		var before, after, n int64
		if err := tx.QueryRowContext(ctx, `select sys_context('userenv', 'sid') from dual`).Scan(&before); err != nil {
			return "", err
		}
		c, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		t := time.Now()
		err := tx.QueryRowContext(c, `select count(*) from (select level a from dual connect by level <= 20000) x, (select level b from dual connect by level <= 20000) y where mod(a * b, 7) = 3`).Scan(&n)
		took := time.Since(t)
		if err == nil {
			return "", fmt.Errorf("the query was not cancelled, it ended after %d ms", took.Milliseconds())
		}
		if took > 4*time.Second {
			return "", fmt.Errorf("cancelling took %d ms: %v", took.Milliseconds(), err)
		}
		msg := err.Error()
		if err := tx.QueryRowContext(ctx, `select sys_context('userenv', 'sid') from dual`).Scan(&after); err != nil {
			return "", fmt.Errorf("cancelled after %d ms (%s), but then the session was lost: %w", took.Milliseconds(), msg, err)
		}
		if before != after {
			return "", errors.New("the session changed")
		}
		return fmt.Sprintf("stopped after %d ms: %s", took.Milliseconds(), msg), nil
	}},
}
