import test from 'node:test'
import assert from 'node:assert/strict'
import { complete, isSql, plan, understand, write } from './smart.ts'
const cols = [['ID', 'NUMBER'], ['FULL_NAME', 'VARCHAR2(120)'], ['EMAIL', 'NCHAR'], ['STATUS', 'VARCHAR2(10)'], ['AMOUNT', 'NUMBER'], ['CREATED_AT', 'DATE'], ['UPDATED_AT', 'TimeStampDTY'], ['EXTRACTED_DATA', 'CLOB'], ['PHOTO', 'BLOB']].map(([name, type]) => ({ name, type }))
const rows = [['1', 'Mona Samir', 'm@x.eg', 'ACTIVE', '5', null, null, 'x', null], ['2', 'Hany Adel', null, 'WAITING', '7', null, null, 'y', null], ['3', 'Ali', null, 'ACTIVE', '7', null, null, 'y', null]]
const w = (s: string) => understand(s, cols, rows)?.where ?? null

test('words become conditions', () => {
  assert.equal(w('status active'), "status = 'ACTIVE'")
  assert.equal(w('status = waiting'), "status = 'WAITING'")
  assert.equal(w('waiting'), "status = 'WAITING'")
  assert.equal(w('status closed'), "upper(status) = 'CLOSED'")
  assert.equal(w('status is not active'), "status <> 'ACTIVE'")
  assert.equal(w('name contains mona samir'), "upper(full_name) like '%MONA SAMIR%'")
  assert.equal(w("full name starts with o"), "upper(full_name) like 'O%'")
  assert.equal(w('amount more than 100 and status active'), "amount > 100 and status = 'ACTIVE'")
  assert.equal(w('amount between 5 and 10 or id = 3'), 'amount >= 5 and amount <= 10 or id = 3')
  assert.equal(w('status in active, waiting'), "status in ('ACTIVE', 'WAITING')")
  assert.equal(w('id in 1, 2, 3 and status active'), "id in (1, 2, 3) and status = 'ACTIVE'")
  assert.equal(w('without email'), 'email is null')
  assert.equal(w('show rows with email'), 'email is not null')
  assert.equal(w('data contains front'), "upper(extracted_data) like '%FRONT%'")
})
test('dates', () => {
  assert.equal(w('created today'), 'created_at >= trunc(sysdate) and created_at < trunc(sysdate) + 1')
  assert.equal(w('status active created last 7 days'), "status = 'ACTIVE' and created_at >= trunc(sysdate) - 7")
  assert.equal(w('last 2 hours'), 'created_at >= sysdate - 2/24')
  assert.equal(w('updated last month'), "updated_at >= add_months(trunc(sysdate, 'mm'), -1) and updated_at < trunc(sysdate, 'mm')")
  assert.equal(w('created after 2026-12-01'), "created_at >= date '2026-12-01' + 1")
  assert.equal(w('created on 1/12/2026'), "created_at >= date '2026-12-01' and created_at < date '2026-12-01' + 1")
  assert.equal(w('created after 2026-02-31'), null)
})
test('order', () => {
  assert.deepEqual(understand('newest first', cols), { where: '', sort: { name: 'CREATED_AT', down: true } })
  assert.deepEqual(understand('status active sort by amount desc', cols, rows), { where: "status = 'ACTIVE'", sort: { name: 'AMOUNT', down: true } })
  assert.deepEqual(understand('last 10', cols), { where: '', limit: 10, sort: { name: 'CREATED_AT', down: true } })
})
test('a value alone is searched everywhere, and quotes are safe', () => {
  assert.match(w('ahmed')!, /^\(upper\(full_name\) like '%AHMED%' or /)
  assert.match(w('10482')!, /^\(id = 10482 or upper\(full_name\) like/)
  assert.equal(understand("name o'neil", cols)!.where, "upper(full_name) = 'O''NEIL'")
  assert.equal(w('name "Ali or Mona"'), "upper(full_name) = 'ALI OR MONA'")
})
test('a search in every column has a short text', () => {
  assert.equal(understand('ahmed', cols, rows)!.say, '"ahmed" in any column')
  assert.equal(understand('ahmed and status active', cols, rows)!.say, '"ahmed" in any column and status = \'ACTIVE\'')
  assert.equal(understand('status active', cols, rows)!.say, undefined)
})
test('what is not understood is not guessed', () => {
  for (const s of ['customers that never paid their last bill', 'amount more than many', 'amount', 'photo x', 'status active or', 'status in', 'sort by nothing', 'created maybe', 'amount between 5']) assert.equal(w(s), null, s)
})
test('SQL stays SQL', () => {
  for (const s of ["status = 'A'", 'id in (1,2)', 'email is null', 'created_at > sysdate - 1', 'id = :id', 'amount > id * 2']) assert.ok(isSql(s), s)
  for (const s of ['status active', 'amount > 5', 'last 7 days', 'created after 2026-12-01']) assert.ok(!isSql(s), s)
})
const h = (s: string) => complete(s, cols, rows).map((x) => x.text)
test('completes columns, operators and values', () => {
  assert.equal(h('').length, 9)
  assert.deepEqual(h('na'), ['full_name'])
  assert.equal(h('sta')[0], 'status')
  assert.equal(h('status ')[0], '=')
  assert.deepEqual(h('status = '), ['ACTIVE', 'WAITING'])
  assert.deepEqual(h('status = w'), ['WAITING'])
  assert.deepEqual(h('full_name = mo'), ['"Mona Samir"'])
  assert.deepEqual(h('status = ACTIVE '), ['and', 'or'])
  assert.equal(h('status = ACTIVE and am')[0], 'amount')
  assert.equal(h('created_at ')[1], 'last 7 days')
  assert.equal(complete('status = w', cols, rows)[0].from, 9)
  assert.equal(w('full_name = "Mona Samir"'), "full_name = 'Mona Samir'")
})
test('sentences about a table become a query', () => {
  const ts = ['CUSTOMERS', 'CUSTOMER_DOCUMENTS', 'DOCUMENTS_OCR', 'PAYMENTS'].map((name) => ({ name }))
  const q = (s: string) => { const p = plan(s, ts); return p && p.table.name + ': ' + write(p, p.table.name.toLowerCase(), cols) }
  assert.equal(q('customers'), 'CUSTOMERS: select *\nfrom customers')
  assert.equal(q('show customers created today'), 'CUSTOMERS: select *\nfrom customers\nwhere created_at >= trunc(sysdate) and created_at < trunc(sysdate) + 1')
  assert.equal(q('how many payments by status last 7 days'), 'PAYMENTS: select status, count(*) as total\nfrom payments\nwhere created_at >= trunc(sysdate) - 7\ngroup by status\norder by total desc')
  assert.equal(q('customer documents without email')?.split('\n')[1], 'from customer_documents')
  assert.equal(q('last 10 customers'), 'CUSTOMERS: select *\nfrom (\n  select *\n  from customers\n  order by created_at desc nulls last\n)\nwhere rownum <= 10')
  assert.equal(q('top 5 payments where amount > 3 or id = 1'), 'PAYMENTS: select *\nfrom payments\nwhere (amount > 3 or id = 1)\n  and rownum <= 5')
  assert.equal(q('customers with their unpaid contracts'), 'CUSTOMERS: null')
  assert.equal(q('what is the weather'), null)
})
