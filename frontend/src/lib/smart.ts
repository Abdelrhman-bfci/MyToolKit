// Turns plain words into SQL without AI, and completes a condition while it is
// typed. When some words are not understood it says so and never guesses SQL.
export interface Col { name: string; type: string }
export interface Sort { name: string; down: boolean }
/** say is a short text for a condition that is too long to read. */
export interface Found { where: string; say?: string; sort?: Sort; limit?: number }
export interface Hint { text: string; note: string; from: number }
type Rows = (string | null)[][]

const id = (n: string) => (/^[A-Z][A-Z0-9_$#]*$/.test(n) ? n.toLowerCase() : '"' + n + '"')
const quote = (s: string) => "'" + s.replaceAll("'", "''") + "'"
export const sortOf = (t: string): 'date' | 'num' | 'clob' | 'other' | 'text' =>
  /DATE|TIME/i.test(t) ? 'date' : /CLOB/i.test(t) ? 'clob' : /BLOB|RAW|BFILE|XML|LONG|OBJECT|INTERVAL/i.test(t) ? 'other' : /NUM|FLOAT|INT|DOUBLE|DECIMAL/i.test(t) ? 'num' : 'text'
const isNum = (s: string) => /^-?\d+(\.\d+)?$/.test(s)
const one = (w: string) => w.toUpperCase().replace(/IES$/, 'Y').replace(/(SS|X|CH|SH)ES$/, '$1').replace(/([^SU])S$/, '$1')
const parts = (n: string) => n.toUpperCase().split(/[_\s$#]+/).filter(Boolean)

/** Words, with quoted text and signs as words of their own. */
function split(s: string): string[] {
  return s.match(/"[^"]*"|<=|>=|<>|!=|[=<>,]|[^\s,=<>!"]+/g) ?? []
}
const bare = (w: string) => w.replace(/^"(.*)"$/, '$1')

/** The longest run of words at i that names one of the things. Exact names win, then the name with the fewest other parts. */
function match<T extends { name: string }>(w: string[], i: number, l: T[], most = 4): { it: T; n: number; exact: boolean } | null {
  for (let n = Math.min(most, w.length - i); n > 0; n--) {
    const ws = w.slice(i, i + n).map((x) => one(bare(x)))
    if (ws.some((x) => !/^[\p{L}\d_$#]+$/u.test(x))) continue
    const joined = ws.join('').replaceAll('_', '')
    const exact = l.find((c) => c.name.toUpperCase() === bare(w[i]).toUpperCase() && n === 1) ?? l.find((c) => parts(c.name).map(one).join('') === joined)
    if (exact) return { it: exact, n, exact: true }
    if (ws.some((x) => x.length < 3)) continue
    const some = l.map((c) => ({ c, p: parts(c.name).map(one) })).filter(({ p }) => ws.every((x) => p.includes(x))).sort((a, b) => a.p.length - b.p.length)
    if (some.length) return { it: some[0].c, n, exact: false }
  }
  return null
}

const DATE = /^\d{4}-\d{1,2}-\d{1,2}$/
const day = (s: string) => {
  const m = s.match(/^(\d{4})-(\d{1,2})-(\d{1,2})$/) ?? s.match(/^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})$/)?.map((x, i, a) => (i ? a[4 - i] : x))
  if (!m) return ''
  const d = [m[1], m[2].padStart(2, '0'), m[3].padStart(2, '0')].join('-'), t = new Date(d + 'T00:00:00Z')
  return DATE.test(d) && !isNaN(+t) && t.toISOString().startsWith(d) ? `date '${d}'` : ''
}
/** A time such as "last 7 days" at i, as a condition on column c. */
function period(w: string[], i: number): { n: number; sql: (c: string) => string } | null {
  const a = w[i]?.toLowerCase(), b = w[i + 1]?.toLowerCase() ?? '', c = w[i + 2]?.toLowerCase() ?? ''
  const between = (x: string, y: string) => (k: string) => `${k} >= ${x} and ${k} < ${y}`
  if (a === 'today') return { n: 1, sql: between('trunc(sysdate)', 'trunc(sysdate) + 1') }
  if (a === 'yesterday') return { n: 1, sql: between('trunc(sysdate) - 1', 'trunc(sysdate)') }
  const unit = { week: "'iw'", month: "'mm'", year: "'yyyy'" }[b]
  if (unit && (a === 'this' || a === 'last')) {
    const t = `trunc(sysdate, ${unit})`, step = (n: number) => b === 'week' ? `${t} ${n < 0 ? '-' : '+'} 7` : `add_months(${t}, ${n * (b === 'year' ? 12 : 1)})`
    return { n: 2, sql: a === 'this' ? between(t, step(1)) : between(step(-1), t) }
  }
  const near = a === 'last' || a === 'past'
  if (near && /^\d{1,4}$/.test(b)) {
    const u = c.replace(/s$/, ''), n = Number(b)
    const from = { minute: `sysdate - ${n}/1440`, hour: `sysdate - ${n}/24`, day: `trunc(sysdate) - ${n}`, week: `trunc(sysdate) - ${n * 7}`, month: `add_months(trunc(sysdate), -${n})`, year: `add_months(trunc(sysdate), -${n * 12})` }[u]
    return from ? { n: 3, sql: (k) => `${k} >= ${from}` } : null
  }
  if (near && b === 'hour') return { n: 2, sql: (k) => `${k} >= sysdate - 1/24` }
  return null
}

// Longer phrases stand before the shorter ones they begin with.
const OPS: [string, string][] = [
  ['is not empty', 'full'], ['is not null', 'full'], ['not empty', 'full'], ['not null', 'full'], ['is empty', 'empty'], ['is null', 'empty'], ['is missing', 'empty'], ['empty', 'empty'], ['null', 'empty'], ['missing', 'empty'],
  ['does not contain', 'lacks'], ['not contains', 'lacks'], ['not like', 'lacks'], ['starts with', 'starts'], ['begins with', 'starts'], ['ends with', 'ends'], ['contains', 'has'], ['containing', 'has'], ['includes', 'has'], ['like', 'has'],
  ['is more than', '>'], ['is greater than', '>'], ['more than', '>'], ['greater than', '>'], ['bigger than', '>'], ['is less than', '<'], ['less than', '<'], ['smaller than', '<'], ['at least', '>='], ['at most', '<='],
  ['is between', 'between'], ['between', 'between'], ['is not', '<>'], ['is one of', 'in'], ['one of', 'in'], ['in', 'in'], ['not', '<>'], ['is', '='], ['equals', '='], ['equal to', '='],
  ['over', '>'], ['above', '>'], ['under', '<'], ['below', '<'], ['after', 'after'], ['since', '>='], ['before', '<'], ['on', '='], ['!=', '<>'], ['<>', '<>'], ['>=', '>='], ['<=', '<='], ['=', '='], ['>', '>'], ['<', '<'],
]
function operator(w: string[], i: number) {
  for (const [t, op] of OPS) { const p = t.split(' '); if (p.every((x, k) => w[i + k]?.toLowerCase() === x)) return { op, n: p.length } }
  return null
}
const FILL = new Set('show find get give list display me all the a an rows row records record entries with where whose which who that have has having only are were was from and please'.split(' '))
const STOP = new Set(['and', 'or', ',', 'sort', 'sorted', 'order', 'ordered', 'newest', 'latest', 'oldest'])

/** Text that is SQL already is left alone. */
export const isSql = (s: string) => /'[^']*'|[():]|\|\||\bis\s+(not\s+)?null\b|\b(sysdate|systimestamp|rownum|exists)\b|[=<>]\s*[\w.$#"]+\s*[-+*/]/i.test(s)

/** The value as it is written in the loaded rows, or as it was typed. */
function asStored(v: string, c: Col, cols: Col[], rows: Rows): string | null {
  const k = cols.indexOf(c), low = v.toLowerCase()
  for (const r of rows) if (r[k]?.toLowerCase() === low) return r[k]
  return null
}

/** Understands words such as "status active and created last 7 days". Gives null when a word has no meaning here. */
export function understand(text: string, cols: Col[], rows: Rows = [], loose = true): Found | null {
  const w = split(text.trim()), out: Found = { where: '' }
  let sql = '', said = '', join = '', i = 0
  const low = (k: number) => w[k]?.toLowerCase() ?? ''
  const dates = cols.filter((c) => sortOf(c.type) === 'date')
  const made = dates.find((c) => /CREAT|INSERT|ADDED/i.test(c.name)) ?? dates[0]
  const add = (s: string, short = s) => { const j = sql ? ` ${join || 'and'} ` : ''; sql += j + s; said += j + short; join = '' }
  const text_ = (c: Col, op: string, v: string): string | null => {
    const k = id(c.name), t = sortOf(c.type), not = op === '<>' || op === 'lacks'
    if (t === 'other') return null
    if (/^(has|lacks|starts|ends)$/.test(op)) {
      if (t === 'date') return null
      const typed = v.includes('%'), p = typed ? v : (op === 'starts' ? '' : '%') + v + (op === 'ends' ? '' : '%')
      return `${t === 'num' ? k : `upper(${k})`}${not ? ' not' : ''} like ${quote(t === 'num' ? p : p.toUpperCase())}`
    }
    if (t === 'date') {
      const d = day(v)
      if (!d) return null
      if (op === '=') return `${k} >= ${d} and ${k} < ${d} + 1`
      if (op === '<>') return `(${k} < ${d} or ${k} >= ${d} + 1)`
      if (op === '>' || op === 'after') return `${k} >= ${d} + 1`
      return op === '<=' ? `${k} < ${d} + 1` : `${k} ${op} ${d}`
    }
    if (t === 'clob' || op === 'after') return null
    if (t === 'num') return isNum(v) ? `${k} ${op} ${v}` : null
    if (op !== '=' && !not) return `${k} ${op} ${quote(v)}`
    const s = asStored(v, c, cols, rows)
    return s !== null || !/\p{L}/u.test(v) ? `${k} ${op} ${quote(s ?? v)}` : `upper(${k}) ${op} ${quote(v.toUpperCase())}`
  }
  // A new part begins where a column is named, so "and" may be left out.
  const begins = (k: number) => {
    if (STOP.has(low(k))) return true
    if (/^".*"$/.test(w[k])) return false
    if ((low(k) === 'without' || low(k) === 'no') && match(w, k + 1, cols)) return true
    const m = match(w, k, cols)
    return !!m && (!!operator(w, k + m.n) || !!period(w, k + m.n) || (m.exact && k + m.n < w.length))
  }
  const value = (): string => { const v: string[] = []; while (i < w.length && !(v.length ? begins(i) : STOP.has(low(i)))) v.push(bare(w[i++])); return v.join(' ') }
  const order = (): boolean | null => {
    if (/^(newest|latest|oldest)$/.test(low(i))) { if (!made) return null; out.sort = { name: made.name, down: low(i) !== 'oldest' }; i++; if (low(i) === 'first') i++; if (/^\d{1,5}$/.test(low(i))) out.limit = Number(w[i++]); return true }
    if (/^(last|first|top)$/.test(low(i)) && /^\d{1,5}$/.test(low(i + 1)) && !period(w, i)) { out.limit = Number(w[i + 1]); if (low(i) !== 'top') { if (!made) return null; out.sort ??= { name: made.name, down: low(i) === 'last' } } i += 2; return true }
    if (!/^(sort|sorted|order|ordered)$/.test(low(i))) return false
    i++; if (low(i) === 'by') i++
    const m = match(w, i, cols)
    if (!m) return null
    i += m.n; out.sort = { name: m.it.name, down: /^(desc|descending|down)$/.test(low(i)) }
    if (/^(asc|ascending|up|desc|descending|down)$/.test(low(i))) i++
    return true
  }

  while (i < w.length) {
    const o = order()
    if (o === null) return null
    if (o) continue
    if (low(i) === 'and' || low(i) === ',') { i++; join ||= 'and'; continue }
    if (low(i) === 'or') { if (!sql) return null; i++; join = 'or'; continue }
    if (low(i) === 'without' || low(i) === 'no') {
      const m = match(w, i + 1, cols)
      if (!m) return null
      add(`${id(m.it.name)} is null`); i += 1 + m.n; continue
    }
    const quoted = /^".*"$/.test(w[i]), m = quoted ? null : match(w, i, cols)
    if (m) {
      const c = m.it, k = id(c.name), with_ = low(i - 1) === 'with' || low(i - 1) === 'has' || low(i - 1) === 'have'
      const gap = /^(in|on|since|the|is|=)$/.test(low(i + m.n)) ? 1 : 0, p = period(w, i + m.n + gap)
      if (sortOf(c.type) === 'date' && p) { i += m.n + gap + p.n; add(p.sql(k)); continue }
      const op = operator(w, i + m.n)
      if (op) {
        i += m.n + op.n
        if (op.op === 'empty' || op.op === 'full') { add(`${k} is ${op.op === 'full' ? 'not ' : ''}null`); continue }
        if (op.op === 'between') {
          const a = bare(w[i] ?? ''), b = bare(w[i + 2] ?? '')
          if (low(i + 1) !== 'and' || !b) return null
          const x = text_(c, '>=', a), y = text_(c, '<=', b)
          if (!x || !y) return null
          add(`${x} and ${y}`); i += 3; continue
        }
        if (op.op === 'in') {
          const v: string[] = []
          for (;;) {
            if (i >= w.length || STOP.has(low(i))) return null
            v.push(bare(w[i++]))
            if ((low(i) === ',' || low(i) === 'or') && i + 1 < w.length && !begins(i + 1)) { i++; if (low(i) === 'or') i++ } else break
          }
          const t = sortOf(c.type)
          if ((t !== 'num' && t !== 'text') || (t === 'num' && !v.every(isNum))) return null
          add(`${k} in (${v.map((x) => (t === 'num' ? x : quote(asStored(x, c, cols, rows) ?? x))).join(', ')})`); continue
        }
        const v = value(), s = v ? text_(c, op.op, v) : null
        if (!s) return null
        add(s); continue
      }
      if (i + m.n >= w.length || STOP.has(low(i + m.n))) {
        // Only a name: "with email" asks for rows that have one.
        if (with_) { i += m.n; add(`${k} is not null`); continue }
        return null
      }
      const keep = i
      i += m.n
      const v = value(), s = v ? text_(c, '=', v) : null
      if (s) { add(s); continue }
      i = keep
      return null
    }
    const p = period(w, i)
    if (p) { if (!made) return null; add(p.sql(id(made.name))); i += p.n; continue }
    if (!quoted && FILL.has(low(i))) { i++; continue }
    if (operator(w, i)) return null
    // A value without its column: the loaded rows may say where it belongs, or else every column is searched.
    const v = value()
    if (!v || v.split(' ').length > 3 || (!loose && !quoted && !/\d/.test(v))) return null
    const known = cols.filter((c) => sortOf(c.type) === 'text' && asStored(v, c, cols, rows) !== null)
    if (known.length === 1) { add(`${id(known[0].name)} = ${quote(asStored(v, known[0], cols, rows)!)}`); continue }
    const any = cols.filter((c) => sortOf(c.type) === 'text' || (sortOf(c.type) === 'num' && isNum(v))).slice(0, 40)
    if (!any.length) return null
    add(`(${any.map((c) => (sortOf(c.type) === 'num' ? `${id(c.name)} = ${v}` : `upper(${id(c.name)}) like ${quote('%' + v.toUpperCase() + '%')}`)).join(' or ')})`, `"${v}" in any column`)
  }
  if (join === 'or') return null
  out.where = sql
  if (said !== sql) out.say = said
  return sql || out.sort || out.limit ? out : null
}

/** What fits at the end of the typed text: a column, then an operator, then a value from the loaded rows. */
export function complete(text: string, cols: Col[], rows: Rows = []): Hint[] {
  const m = text.match(/(?:'[^']*|"[^"]*|[^\s,()=<>!]*)$/)!, word = m[0], from = m.index!, before = split(text.slice(0, from))
  const typed = word.replace(/^['"]/, '').toLowerCase()
  if ((text.slice(0, from).match(/'/g)?.length ?? 0) % 2) return []
  const hint = (text: string, note: string): Hint => ({ text, note, from })
  const fits = (s: string) => s.toLowerCase().startsWith(typed)
  // Go back to the last column in this part of the condition.
  let at = -1, c: Col | undefined, n = 0
  for (let k = before.length - 1; k >= 0 && !/^(and|or)$/i.test(before[k]); k--) { const f = cols.find((c) => c.name.toUpperCase() === bare(before[k]).toUpperCase()); if (f) { at = k; c = f; n = 1; break } }
  const after = at < 0 ? [] : before.slice(at + n), kind = c ? sortOf(c.type) : 'text'
  const names = () => cols.filter((c) => typed && (fits(c.name) || parts(c.name).some((p) => fits(p)) || c.name.toLowerCase().includes(typed)))
    .sort((a, b) => Number(fits(b.name)) - Number(fits(a.name)) || a.name.length - b.name.length).map((c) => hint(id(c.name), c.type.toLowerCase()))
  if (!c) return (typed ? names() : before.length && !/^(and|or)$/i.test(before.at(-1)!) ? [] : cols.map((c) => hint(id(c.name), c.type.toLowerCase()))).slice(0, 60)
  if (!after.length) {
    const ops: [string, string][] = kind === 'date' ? [['today', ''], ['last 7 days', ''], ['this month', ''], ['after', 'a date'], ['before', 'a date'], ['between', 'two dates'], ['is null', 'empty'], ['is not null', 'has a date']]
      : kind === 'num' ? [['=', ''], ['>', ''], ['<', ''], ['between', 'two numbers'], ['in', 'some values'], ['is null', 'empty'], ['is not null', 'has a value']]
      : kind === 'text' ? [['=', ''], ['contains', ''], ['starts with', ''], ['<>', 'is not'], ['in', 'some values'], ['is null', 'empty'], ['is not null', 'has a value']]
      : kind === 'clob' ? [['contains', ''], ['is null', 'empty'], ['is not null', 'has text']] : [['is null', 'empty'], ['is not null', 'has a value']]
    return ops.filter(([o]) => fits(o)).map(([o, note]) => hint(o, note))
  }
  const op = operator(before, at + n), rest = op ? after.slice(op.n) : after
  if (op && /^(empty|full)$/.test(op.op)) return ['and', 'or'].filter(fits).map((t) => hint(t, ''))
  if (op && (!rest.length || (op.op === 'in' && rest.at(-1) === ',')) && !/^(has|lacks|starts|ends|between)$/.test(op.op) && (kind === 'text' || kind === 'num')) {
    const k = cols.indexOf(c), count = new Map<string, number>()
    for (const r of rows) { const v = r[k]; if (v !== null && v !== undefined && v.length && v.length <= 60 && !/[\n'"]/.test(v) && v.toLowerCase().includes(typed)) count.set(v, (count.get(v) ?? 0) + 1) }
    // Quotes make it SQL, and then words such as "last 7 days" are not read any more. A list has no quotes for the same reason.
    return [...count].sort((a, b) => Number(fits(b[0])) - Number(fits(a[0])) || b[1] - a[1]).slice(0, 30).map(([v, n]) => hint(kind === 'num' ? v : /[\s,=<>!()]/.test(v) ? '"' + v + '"' : v, n > 1 ? `${n} loaded rows` : '1 loaded row'))
  }
  if (op && kind === 'date' && !rest.length) return [new Date().toLocaleDateString('en-CA')].filter(fits).map((d) => hint(d, 'today'))
  return rest.length && typed ? ['and', 'or'].filter(fits).map((t) => hint(t, '')).concat(typed.length > 1 ? names() : []) : ['and', 'or'].filter((t) => rest.length > 0 && fits(t)).map((t) => hint(t, ''))
}

export interface Plan<T> { table: T; rest: string; count: boolean; by: string }
/** Finds the table that a sentence is about, such as "count customers by status created today". */
export function plan<T extends { name: string }>(text: string, tables: T[]): Plan<T> | null {
  let w = split(text.trim()), count = false
  const s = w.map((x) => x.toLowerCase())
  if (s[0] === 'how' && s[1] === 'many') { count = true; w = w.slice(2) } else if (s[0] === 'count') { count = true; w = w.slice(s[1] === 'of' ? 2 : 1) } else if (s[0] === 'number' && s[1] === 'of') { count = true; w = w.slice(2) }
  let best: { it: T; n: number; exact: boolean; at: number } | null = null
  for (let i = 0; i < w.length; i++) {
    if (FILL.has(w[i].toLowerCase()) || /^".*"$/.test(w[i]) || (w[i].length < 4 && !tables.some((t) => t.name.toUpperCase() === w[i].toUpperCase()))) continue
    const m = match(w, i, tables)
    if (m && (!best || (m.exact && !best.exact) || (m.exact === best.exact && m.n > best.n))) best = { ...m, at: i }
  }
  if (!best) return null
  let rest = [...w.slice(0, best.at), ...w.slice(best.at + best.n)], by = ''
  const k = rest.findIndex((x, i) => /^(by|per)$/i.test(x) && !/^(sort|sorted|order|ordered)$/i.test(rest[i - 1] ?? ''))
  if (count && k >= 0 && rest[k + 1]) { by = rest[k + 1]; rest = [...rest.slice(0, k), ...rest.slice(k + 2)] }
  return { table: best.it, rest: rest.join(' '), count, by }
}
/** Writes the query of a plan. Gives null when some words were not understood. */
export function write(p: Plan<unknown>, full: string, cols: Col[]): string | null {
  const only = split(p.rest).filter((x) => !FILL.has(x.toLowerCase())), f = only.length ? understand(p.rest, cols, [], false) : { where: '' } as Found
  if (!f) return null
  const where = f.where ? `\nwhere ${f.where}` : ''
  if (p.count) {
    if (f.sort || f.limit) return null
    if (!p.by) return `select count(*)\nfrom ${full}${where}`
    const g = match([p.by], 0, cols)
    if (!g) return null
    const k = id(g.it.name)
    return `select ${k}, count(*) as total\nfrom ${full}${where}\ngroup by ${k}\norder by total desc`
  }
  const q = `select *\nfrom ${full}${where}${f.sort ? `\norder by ${id(f.sort.name)}${f.sort.down ? ' desc nulls last' : ''}` : ''}`
  // Rows are numbered before they are sorted, so the sorted query goes inside. This also works on Oracle 11g.
  return !f.limit ? q : f.sort ? `select *\nfrom (\n  ${q.replaceAll('\n', '\n  ')}\n)\nwhere rownum <= ${f.limit}` : f.where ? `select *\nfrom ${full}\nwhere (${f.where})\n  and rownum <= ${f.limit}` : `${q}\nwhere rownum <= ${f.limit}`
}
