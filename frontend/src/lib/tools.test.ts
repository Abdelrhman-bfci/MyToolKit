import test from 'node:test'
import assert from 'node:assert/strict'
import * as t from './tools.ts'
const eq = assert.deepEqual

test('format', () => {
  eq(t.tidy('{"a":12345678901234567890,"b":[1,2]}', true), '{"a":12345678901234567890,"b":[1,2]}')
  eq(t.tidy('{ "a" : "x  y" }', true), '{"a":"x  y"}')
  eq(t.tidy('<a>\n  <b> x </b>\n  <c/>\n</a>', true), '<a><b> x </b><c/></a>')
  eq(t.tidy('<a><b>1</b></a>', false), '<a>\n   <b>1</b>\n</a>')
  eq(t.tidy('<a>hi <b>x</b>\n <i>y</i></a>', true), '<a>hi <b>x</b>\n <i>y</i></a>')
  assert.throws(() => t.tidy('{"a":1,}', false), /not valid JSON/)
  assert.throws(() => t.tidy('hello', false), /not JSON or XML/)
  assert.match(t.tidy('{"a":${x}}', false), /\$\{x\}/)
})
test('base64', () => {
  const s = 'كريم +/? 😀'
  eq(t.asText(t.bytes64(t.encode64(s))), s); eq(t.asText(t.bytes64(t.encode64(s, true))), s)
  eq(t.asText(t.bytes64('data:text/plain;base64,SGk=')), 'Hi'); eq(t.asText(t.bytes64('SG\n k')), 'Hi')
  eq(t.asText(new Uint8Array([0x89, 0x50, 0, 1])), null)
  assert.throws(() => t.bytes64('SG!k'), /contains "!"/); assert.throws(() => t.bytes64('SGkab'), /not complete/)
})
test('time', () => {
  const C = t.ZONE, r = (s: string, z = C) => t.readTime(s, z).ms
  eq(r('1798750800'), 1798750800000); eq(r('1798750800123'), 1798750800123)
  eq(t.wall(1798750800000, 'UTC'), '2026-12-31 21:00:00'); eq(t.wall(1798750800000, C), '2026-12-31 23:00:00')
  eq(r('2026-12-31 23:00'), 1798750800000); eq(r('31/12/2026 23:00:00'), 1798750800000); eq(r('2026-12-31T21:00:00Z'), 1798750800000); eq(r('2026-12-31 21:00', 'UTC'), 1798750800000)
  eq(r('2026-12-31T23:00:00.250+02:00'), 1798750800250); eq(r('20261231 23:00'), 1798750800000); eq(r('20261231'), Date.UTC(2026, 11, 30, 22))
  eq(t.zoneName(r('2026-07-01 12:00'), C), 'UTC+03:00'); eq(r('2026-07-01 12:00'), Date.UTC(2026, 6, 1, 9))
  eq(t.wall(-1, 'UTC'), '1969-12-31 23:59:59.999')
  assert.throws(() => r('2026-02-30'), /no such date/); assert.throws(() => r('soon'), /Unix time/)
  assert.throws(() => r('2026-04-24 00:30'), /skipped/); assert.match(t.readTime('2026-10-29 23:30', C).read, /twice/)
  eq(t.ago(0, 90061000), '1 day ago')
})
test('jwt', () => {
  const tok = [{ alg: 'HS256' }, { sub: 'منى', exp: 100, iat: 50 }].map((x) => t.encode64(JSON.stringify(x), true)).join('.') + '.sig'
  const j = t.readJwt('Bearer ' + tok, 100000)
  eq(j.expired, true); eq(j.times.map((x) => x.name), ['Issued', 'Expires']); assert.match(j.payload, /منى/)
  eq(t.readJwt(tok, 99999).expired, false)
  assert.throws(() => t.readJwt('a.b', 0), /first part/); assert.throws(() => t.readJwt('a.b.c.d.e', 0), /encrypted/)
})
test('list', () => {
  const o = { column: '', text: true, once: true }
  eq(t.toIn(" a \r\nb\n\na\nO'Neil", o), { sql: "in ('a', 'b', 'O''Neil')", count: 3, dropped: 1 })
  eq(t.toIn("'a', 'b'", o).sql, "in ('a', 'b')"); eq(t.toIn("'a',\n'b',", o).sql, "in ('a', 'b')")
  eq(t.toIn('Mona Samir\nHany, Adel', o).sql, "in ('Mona Samir', 'Hany, Adel')")
  eq(t.toIn('007\n8', { ...o, text: false, column: 'id' }).sql, 'id in (007, 8)')
  assert.throws(() => t.toIn('1\nx', { ...o, text: false }), /"x" is not a number/)
  const big = t.toIn(Array.from({ length: 2001 }, (_, i) => i).join('\n'), { ...o, column: 'id' })
  eq(big.sql.match(/id in \(/g)!.length, 3); eq(big.count, 2001); assert.match(big.sql, /^\(id in/)
})
test('url', () => {
  eq(t.urlEncode("a b&c='ع"), 'a%20b%26c%3D%27%D8%B9'); eq(t.urlDecode('a+b%20c', true), 'a b c'); eq(t.urlDecode('a+b', false), 'a+b')
  assert.throws(() => t.urlDecode('100%', true), /valid code/)
})
test('compare', () => {
  const show = (a: string, b: string, w = false) => t.compare(a, b, w).map((l) => ({ same: ' ', out: '-', in: '+' })[l.kind] + l.text).join('|')
  eq(show('a\nb\nc', 'a\nx\nc'), ' a|-b|+x| c'); eq(show('', 'a'), '+a'); eq(show('a\n', 'a'), ' a'); eq(show('a', ''), '-a'); eq(show('', ''), '')
  eq(show('a  b', ' a b', true), '  a b'); eq(show('a\r\nb', 'a\nb'), ' a| b')
  // Random texts: each side must come back whole, with the fewest changes.
  let seed = 7
  const rnd = (n: number) => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) % n
  for (let k = 0; k < 400; k++) {
    const A = Array.from({ length: rnd(12) }, () => 'abc'[rnd(3)]), B = Array.from({ length: rnd(12) }, () => 'abc'[rnd(3)])
    const l = t.compare(A.join('\n'), B.join('\n'), false)
    eq(l.filter((x) => x.kind !== 'in').map((x) => x.text), A); eq(l.filter((x) => x.kind !== 'out').map((x) => x.text), B)
    for (const x of l) { if (x.a) eq(A[x.a - 1], x.text); if (x.b) eq(B[x.b - 1], x.text) }
    const L = Array.from({ length: A.length + 1 }, () => new Array(B.length + 1).fill(0))
    for (let i = 1; i <= A.length; i++) for (let j = 1; j <= B.length; j++) L[i][j] = A[i - 1] === B[j - 1] ? L[i - 1][j - 1] + 1 : Math.max(L[i - 1][j], L[i][j - 1])
    eq(l.filter((x) => x.kind === 'same').length, L[A.length][B.length])
  }
  const big = (p: string) => Array.from({ length: 20000 }, (_, i) => p + i).join('\n'), b = Date.now()
  eq(t.compare(big('a'), big('b'), false).length, 40000)
  assert.ok(Date.now() - b < 3000, `too slow: ${Date.now() - b} ms`)
})
test('detect', () => {
  for (const [s, w] of [['eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc', 'jwt'], ['{"a":1}', 'format'], ['<a/>', 'format'], ['1798750800', 'time'], ['2026-12-31', 'time'], ['a%20b', 'url'], ['SGVsbG8gd29ybGQh', 'base64'], ['100\n200\n300', 'list'], ['hello there', ''], ['', ''], ['01005550123', '']]) eq(t.detect(s), w, s)
})
