package oracle

import (
	"fmt"
	"testing"
)

func TestReferences(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{`select * from customers`, `[{CUSTOMERS CUSTOMERS}] []`},
		{`select c.id, d.name from cust.customers c left join documents d on d.cid = c.id where 1 = 1`, `[{CUST.CUSTOMERS C} {DOCUMENTS D}] [{C ID} {D NAME} {D CID} {C ID}]`},
		{`select 1 from a, b x, (select * from inner_t) q, "low" where a.z = 1`, `[{A A} {B X} {"low" "low"} {INNER_T INNER_T}] [{A Z}]`},
		{`with r as (select * from t1), s (n) as (select 1 from dual) select * from r join s on 1 = 1`, `[{T1 T1}] []`},
		{`select extract(year from created), trim(both ' ' from name) from people`, `[{PEOPLE PEOPLE}] []`},
		{`merge into t using src s on (t.id = s.id) when matched then update set t.a = s.a`, `[{T T} {SRC S}] [{T ID} {S ID} {T A} {S A}]`},
		{`update t set a = 1 where b = 2`, `[{T T}] []`},
		{`delete t where a = 1`, `[{T T}] []`},
		{`insert into t (a) values (1)`, `[{T T}] []`},
		{`select id into v from t for update of id`, `[{T T}] []`},
		{`select * from t@far.link, table(f(1)) x, u partition (p1) y`, `[{U Y}] []`},
		{`select pkg.f(1), seq.nextval from dual`, `[] [{SEQ NEXTVAL}]`},
		{`select * from`, `[] []`},
	} {
		a, b := References(c.sql)
		if got := fmt.Sprint(a, b); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
