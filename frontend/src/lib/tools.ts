// The small tools. Everything here runs on this PC and sends nothing.
import { formatJson, formatXml, langOf } from './format.ts'

export type ToolId = 'format' | 'base64' | 'jwt' | 'time' | 'list' | 'compare' | 'url'
export const TOOLS: { id: ToolId; name: string; words: string; hint: string }[] = [
  { id: 'format', name: 'Format JSON or XML', words: 'pretty minify shrink tidy beautify', hint: 'Paste JSON or XML' },
  { id: 'list', name: 'List to IN', words: 'sql quotes comma lines excel', hint: 'Paste one value on each line, or cells from Excel' },
  { id: 'time', name: 'Date and time', words: 'unix epoch timestamp cairo utc', hint: '1798750800, or 2026-12-31 23:00' },
  { id: 'compare', name: 'Compare two texts', words: 'diff difference', hint: 'First text' },
  { id: 'base64', name: 'Base64', words: 'encode decode file', hint: 'Paste text to encode, or Base64 to decode' },
  { id: 'jwt', name: 'JWT', words: 'token bearer decode expiry claims', hint: 'Paste a token' },
  { id: 'url', name: 'URL encode and decode', words: 'percent query', hint: 'Paste text or a URL' },
]

// ---- format
function checkJson(s: string) {
  if (/\$\{[^}]*\}/.test(s)) return // SoapUI placeholders are kept
  try { JSON.parse(s) } catch (e: any) {
    const at = String(e.message).match(/position (\d+)/)
    const line = at ? s.slice(0, Number(at[1])).split('\n').length : 0
    throw new Error('This is not valid JSON' + (line ? `, see line ${line}` : /end of JSON/.test(e.message) ? ': it ends too early' : ''))
  }
}
export function tidy(src: string, small: boolean): string {
  const s = src.trim(), l = langOf(s)
  if (l === 'xml') return formatXml(s, small)
  if (l !== 'json' && !/^(".*"|-?\d.*|true|false|null)$/s.test(s)) throw new Error('This is not JSON or XML')
  checkJson(s)
  return small ? s.replace(/"(?:[^"\\]|\\.)*"|\$\{[^}]*\}|\s+/g, (m) => (/^\s/.test(m) ? '' : m)) : formatJson(s)
}

// ---- Base64
export const toB64 = (b: Uint8Array) => { let s = ''; for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000)); return btoa(s) }
export const encode64 = (s: string, forUrl = false) => { const r = toB64(new TextEncoder().encode(s)); return forUrl ? r.replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '') : r }
export function bytes64(src: string): Uint8Array {
  const s = src.trim().replace(/^data:[^,]*;base64,/i, '').replace(/\s+/g, '').replaceAll('-', '+').replaceAll('_', '/').replace(/=+$/, '')
  const bad = s.match(/[^A-Za-z0-9+/]/)
  if (bad) throw new Error(`This is not Base64: it contains "${bad[0]}"`)
  if (s.length % 4 === 1) throw new Error('This Base64 is not complete')
  return Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
}
/** Text, or null when the bytes are not text. */
export function asText(b: Uint8Array): string | null {
  try { const t = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(b); return /[\0-\x08\x0e-\x1a\x1c-\x1f]/.test(t) ? null : t } catch { return null }
}

// ---- time
export const ZONE = 'Africa/Cairo'
const two = (n: number, l = 2) => String(n).padStart(l, '0')
const fmt = new Map<string, Intl.DateTimeFormat>()
function parts(ms: number, zone: string) {
  if (!fmt.has(zone)) fmt.set(zone, new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' }))
  const o: Record<string, number> = {}
  for (const p of fmt.get(zone)!.formatToParts(ms)) if (p.type !== 'literal') o[p.type] = Number(p.value)
  return o
}
const whole = (ms: number) => Math.floor(ms / 1000) * 1000
const offset = (ms: number, zone: string) => { const p = parts(ms, zone); return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second) - whole(ms) }
/** 2026-12-31 23:00:00 in a time zone. */
export function wall(ms: number, zone: string): string {
  const d = new Date(whole(ms) + offset(ms, zone)), rest = ((ms % 1000) + 1000) % 1000
  return d.toISOString().slice(0, 19).replace('T', ' ') + (rest ? '.' + two(rest, 3) : '')
}
export const zoneName = (ms: number, zone: string) => { const m = offset(ms, zone) / 60000, a = Math.abs(m); return `UTC${m < 0 ? '-' : '+'}${two(Math.floor(a / 60))}:${two(a % 60)}` }
export interface Moment { ms: number; read: string }
/** Reads a Unix time or a date. A date without a zone can be Cairo time or UTC. */
export function readTime(src: string, zone: string): Moment {
  const s = src.trim().replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 0x660))
  if (/^-?\d{1,17}$/.test(s) && !/^(19|20)\d{6}$/.test(s)) {
    const n = Number(s), len = s.replace('-', '').length
    if (len > 14) return { ms: Math.floor(n / 1000), read: 'Unix time in microseconds' }
    return len > 11 ? { ms: n, read: 'Unix time in milliseconds' } : { ms: n * 1000, read: 'Unix time in seconds' }
  }
  const m = s.match(/^(\d{4})-?(\d\d)-?(\d\d)(?:[T ]+(\d\d?):(\d\d)(?::(\d\d)(?:[.,](\d{1,9}))?)?)?\s*(Z|UTC|[+-]\d\d:?\d\d)?$/i)
    ?? (() => { const d = s.match(/^(\d\d?)[/.-](\d\d?)[/.-](\d{4})(?:[T ]+(\d\d?):(\d\d)(?::(\d\d)(?:[.,](\d{1,9}))?)?)?\s*(Z|UTC|[+-]\d\d:?\d\d)?$/i); return d && [d[0], d[3], two(+d[2]), two(+d[1]), ...d.slice(4)] })()
  if (!m) throw new Error('Write a Unix time such as 1798750800, or a date such as 2026-12-31 23:00')
  const [y, mo, d, h, mi, se] = [m[1], m[2], m[3], m[4] ?? 0, m[5] ?? 0, m[6] ?? 0].map(Number), frac = Number((m[7] ?? '').slice(0, 3).padEnd(3, '0'))
  const utc = Date.UTC(y, mo - 1, d, h, mi, se), back = new Date(utc)
  if (h > 23 || mi > 59 || se > 59 || back.getUTCMonth() !== mo - 1 || back.getUTCDate() !== d) throw new Error('There is no such date or time')
  if (m[8]) { const z = m[8].replace(':', ''), o = /^[+-]/.test(z) ? (z[0] === '-' ? -1 : 1) * (Number(z.slice(1, 3)) * 60 + Number(z.slice(3))) : 0; return { ms: utc - o * 60000 + frac, read: 'Date with its own time zone' } }
  let ms = utc - offset(utc, zone)
  ms = utc - offset(ms, zone)
  if (whole(ms) + offset(ms, zone) !== utc) throw new Error('The clock skipped this time in Cairo when summer time began')
  const twice = [-3600000, 3600000].some((x) => ms + x + offset(ms + x, zone) === utc)
  return { ms: ms + frac, read: (zone === 'UTC' ? 'Date in UTC' : 'Date in Cairo time') + (twice ? '. The clock showed this time twice, when summer time ended' : '') }
}
export function ago(ms: number, now: number): string {
  const s = Math.round(Math.abs(ms - now) / 1000)
  const [n, u] = s < 60 ? [s, 'second'] : s < 3600 ? [Math.floor(s / 60), 'minute'] : s < 86400 ? [Math.floor(s / 3600), 'hour'] : [Math.floor(s / 86400), 'day']
  return `${n.toLocaleString('en-US')} ${u}${n === 1 ? '' : 's'} ${ms > now ? 'from now' : 'ago'}`
}

// ---- JWT
export interface Jwt { header: string; payload: string; times: { name: string; ms: number }[]; expired: boolean | null }
export function readJwt(src: string, now: number): Jwt {
  const p = src.trim().replace(/^(authorization:\s*)?bearer\s+/i, '').replace(/\s+/g, '').split('.')
  if (p.length === 5) throw new Error('This token is encrypted, so its content cannot be shown')
  if (p.length < 2 || p.length > 3) throw new Error('A token has three parts with dots between them')
  const [header, payload] = [p[0], p[1]].map((x, i) => { try { const t = asText(bytes64(x))!; JSON.parse(t); return t } catch { throw new Error(`The ${i ? 'second' : 'first'} part of this token cannot be read`) } })
  const c = JSON.parse(payload) ?? {}
  const times = [['iat', 'Issued'], ['nbf', 'Valid from'], ['exp', 'Expires']].filter(([k]) => typeof c[k] === 'number').map(([k, name]) => ({ name, ms: c[k] * 1000 }))
  return { header: formatJson(header), payload: formatJson(payload), times, expired: typeof c.exp === 'number' ? c.exp * 1000 <= now : null }
}

// ---- list
export function values(src: string): string[] {
  const lines = src.split(/[\r\n\t]+/)
  const cells = lines.filter((l) => l.trim()).length > 1 ? lines : src.split(/[,;\t]/)
  return cells.map((v) => v.trim().replace(/[,;]$/, '').trim().replace(/^(['"])(.*)\1$/, (_, q, t) => t.replaceAll(q + q, q))).filter(Boolean)
}
/** Oracle allows 1,000 values in one IN, so longer lists become several. */
export function toIn(src: string, o: { column: string; text: boolean; once: boolean }): { sql: string; count: number; dropped: number } {
  const all = values(src), v = o.once ? [...new Set(all)] : all
  if (!v.length) return { sql: '', count: 0, dropped: 0 }
  const bad = o.text ? undefined : v.find((x) => !/^[+-]?(\d+(\.\d+)?|\.\d+)$/.test(x))
  if (bad !== undefined) throw new Error(`"${bad.slice(0, 40)}" is not a number. Turn on quotes`)
  const col = o.column.trim(), items = v.map((x) => (o.text ? `'${x.replaceAll("'", "''")}'` : x)), groups: string[] = []
  for (let i = 0; i < items.length; i += 1000) {
    const g = items.slice(i, i + 1000), rows: string[] = []
    for (let k = 0; k < g.length; k += 10) rows.push(g.slice(k, k + 10).join(', '))
    groups.push(`${col || (items.length > 1000 ? 'column_name' : '')} in (${rows.join(',\n  ')})`.trim())
  }
  return { sql: groups.length > 1 ? '(' + groups.join('\nor ') + ')' : groups[0], count: v.length, dropped: all.length - v.length }
}

// ---- URL
export const urlEncode = (s: string) => encodeURIComponent(s).replace(/[!'()*]/g, (c) => '%' + c.charCodeAt(0).toString(16).toUpperCase())
export function urlDecode(s: string, plus: boolean) {
  try { return decodeURIComponent(plus ? s.replaceAll('+', ' ') : s) } catch { throw new Error('This cannot be decoded: a % is not followed by a valid code') }
}

// ---- compare
export interface Line { kind: 'same' | 'out' | 'in'; a: number; b: number; text: string }
/** Line differences (Myers). Texts that differ almost everywhere are shown as one block. */
export function compare(x: string, y: string, spaces: boolean): Line[] {
  const cut = (s: string) => (s === '' ? [] : s.replace(/\r\n?/g, '\n').replace(/\n$/, '').split('\n'))
  const A = cut(x), B = cut(y), key = (s: string) => (spaces ? s.trim().replace(/\s+/g, ' ') : s)
  const ka = A.map(key), kb = B.map(key), out: Line[] = []
  let s = 0, ea = A.length, eb = B.length
  while (s < ea && s < eb && ka[s] === kb[s]) s++
  while (ea > s && eb > s && ka[ea - 1] === kb[eb - 1]) { ea--; eb-- }
  const same = (i: number, j: number): Line => ({ kind: 'same', a: i + 1, b: j + 1, text: B[j] })
  const gone = (i: number): Line => ({ kind: 'out', a: i + 1, b: 0, text: A[i] }), added = (j: number): Line => ({ kind: 'in', a: 0, b: j + 1, text: B[j] })
  for (let i = 0; i < s; i++) out.push(same(i, i))
  const n = ea - s, m = eb - s, MAX = Math.min(n + m, 1500)
  const v = new Int32Array(2 * MAX + 3), seen: Int32Array[] = [], mid = MAX + 1
  let found = -1
  for (let d = 0; d <= MAX && found < 0; d++) {
    seen.push(v.slice(mid - d - 1, mid + d + 2))
    for (let k = -d; k <= d; k += 2) {
      let i = k === -d || (k !== d && v[mid + k - 1] < v[mid + k + 1]) ? v[mid + k + 1] : v[mid + k - 1] + 1
      while (i < n && i - k < m && ka[s + i] === kb[s + i - k]) i++
      v[mid + k] = i
      if (i >= n && i - k >= m) { found = d; break }
    }
  }
  if (found < 0) { for (let i = s; i < ea; i++) out.push(gone(i)); for (let j = s; j < eb; j++) out.push(added(j)) }
  else {
    const back: Line[] = []
    let i = n, j = m
    for (let d = found; d > 0; d--) {
      const w = seen[d], at = (k: number) => w[k + d + 1], k = i - j
      const pk = k === -d || (k !== d && at(k - 1) < at(k + 1)) ? k + 1 : k - 1, pi = at(pk), pj = pi - pk
      while (i > pi && j > pj) back.push(same(s + --i, s + --j))
      if (pk === k + 1) back.push(added(s + --j)); else back.push(gone(s + --i))
    }
    while (i > 0) back.push(same(s + --i, s + --j))
    out.push(...back.reverse())
  }
  for (let i = ea, j = eb; i < A.length; i++, j++) out.push(same(i, j))
  return out
}

/** The tool that fits a text best. */
export function detect(src: string): ToolId | '' {
  const s = src.trim()
  if (!s) return ''
  if (/^(bearer\s+)?eyJ[\w-]+\.[\w-]+\.[\w-]*$/i.test(s)) return 'jwt'
  if (/^</.test(s) || /^[{[]/.test(s)) return 'format'
  if (/^1\d{9}(\d{3})?$/.test(s) || /^\d{4}-\d\d-\d\d([T ]\d\d:\d\d\S*)?$/.test(s)) return 'time'
  if (/%[0-9a-f]{2}/i.test(s) && !/\s/.test(s)) return 'url'
  if (s.length >= 16 && s.length % 4 === 0 && /^[A-Za-z0-9+/]+={0,2}$/.test(s) && /[a-z]/.test(s) && /[A-Z]/.test(s) && /[\d=]/.test(s)) return 'base64'
  const lines = s.split('\n').map((l) => l.trim()).filter(Boolean)
  return lines.length > 1 && lines.every((l) => !/\s/.test(l) && l.length < 60) ? 'list' : ''
}
