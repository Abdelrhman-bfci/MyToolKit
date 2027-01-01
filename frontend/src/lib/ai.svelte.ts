import { api, onAI, type Question } from './api'
import { app, browse, lists, login, say } from './state.svelte'

export interface Block { code: boolean; lang: string; text: string }
export interface Turn { question: string; with: string; sent: string; text: string; state: string; error: string; stopped: boolean; firstMs: number; ms: number; began: number; checks: Record<number, string[]> }

/** The AI panel. A conversation belongs to one connection. */
export const ai = $state({
  open: false, settings: false, hasKey: false, model: '',
  chat: '', cid: '', turns: [] as Turn[], busy: false,
  text: '', sql: '', error: '', added: [] as string[], dropped: [] as string[], inSql: [] as string[],
})
let n = 0
const freshId = () => `${Date.now()}-${++n}`
ai.chat = freshId()

onAI((e) => {
  const t = ai.turns.at(-1)
  if (e.chat === ai.chat && t && ai.busy) { t.text = e.text; t.state = e.state }
})
export const isLive = (cid: string) => app.conns.find((c) => c.id === cid)?.color === 'red'
/** The connection of the tab that is open now. */
export const connHere = () => { const p = app.tabs.find((t) => t.key === app.active)?.pid; return app.conns.some((c) => c.id === p) ? p! : '' }

export async function loadSettings() { const s = await api.AISettings(); ai.hasKey = s.hasKey; ai.model = s.model }

export function newQuestion(cid = connHere()) {
  if (ai.turns.length) api.CloseAIChat(ai.chat)
  Object.assign(ai, { chat: freshId(), cid, turns: [], busy: false, text: '', sql: '', error: '', added: [], dropped: [], inSql: [] })
}
export async function attach(sql: string) {
  ai.sql = sql
  ai.inSql = sql ? await api.SQLTables(sql) : []
}
/** Opens the panel with something to ask about. Nothing is sent before the user presses Ask. */
export async function askAbout(a: { cid: string; sql?: string; error?: string; text?: string }) {
  if (ai.busy) { ai.open = true; say('Wait for the answer, or stop it first', true); return }
  if (ai.cid !== a.cid || !ai.turns.length) newQuestion(a.cid)
  ai.open = true
  ai.error = a.error ?? ''
  if (a.text) ai.text = a.text
  ai.added = []; ai.dropped = []
  await attach(a.sql ?? '')
}

const COMMON = new Set('TABLE TABLES COLUMN COLUMNS SELECT WHERE FROM WITH THAT THIS HAVE WRITE QUERY SHOW LAST FIND EACH MORE THAN WHICH DATE TIME NAME TYPE CODE DATA LIST INTO ORDER GROUP'.split(' '))
const plain = (s: string) => /^[A-Z][A-Z0-9_$#]*$/.test(s) ? s : '"' + s + '"'
const one = (w: string) => w.replace(/IES$/, 'Y').replace(/S$/, '')
export const tableNames = (cid: string) => (lists.get(cid) ?? []).filter((o) => /TABLE|VIEW/.test(o.kind)).map((o) => plain(o.name))
/** Tables whose name fits words of the question. */
export function suggest(cid: string, text: string): string[] {
  const words = (text.toUpperCase().match(/[A-Z][A-Z0-9_$#]{2,}/g) ?? []).filter((w) => !COMMON.has(w))
  if (!words.length) return []
  const set = new Set(words), short = new Set(words.filter((w) => w.length > 3).map(one))
  return tableNames(cid)
    .map((name) => { const p = name.split('_'), hit = p.filter((x) => x.length > 3 && short.has(one(x))).length; return { name, score: set.has(name) ? 9 : hit / p.length + hit / 10 } })
    .filter((x) => x.score > 0.4).sort((a, b) => b.score - a.score || a.name.length - b.name.length).slice(0, 4).map((x) => x.name)
}

export function question(tables: string[]): Question {
  return { chat: ai.chat, conn: ai.cid, text: ai.text, sql: ai.sql, error: ai.error, tables: $state.snapshot(tables) }
}
/** Table descriptions are read with the session of the object browser. */
export async function ready(q: Question) {
  if (q.tables.length && !(await login('browse:' + q.conn, q.conn))) throw new Error('Connect first, or take the tables off this question')
}

export async function send(q: Question) {
  if (ai.busy || !q.text.trim()) return
  const chat = ai.chat
  ai.busy = true
  ai.turns.push({ question: q.text, with: [q.sql && 'the SQL', q.error && 'the error', ...q.tables].filter(Boolean).join(', '), sent: '', text: '', state: 'starting', error: '', stopped: false, firstMs: 0, ms: 0, began: Date.now(), checks: {} })
  const t = ai.turns[ai.turns.length - 1]
  try {
    await ready(q)
    const keep = { text: ai.text, sql: ai.sql, error: ai.error }
    Object.assign(ai, { text: '', sql: '', error: '', added: [], dropped: [], inSql: [] })
    try {
      const a = await api.AskAI(q)
      Object.assign(t, { text: a.text || t.text, sent: a.sent, firstMs: a.firstMs, ms: a.ms, stopped: a.stopped })
    } catch (e) {
      if (ai.chat === chat && !ai.text) { Object.assign(ai, { text: keep.text, error: keep.error }); attach(keep.sql) } // so it can be asked again
      throw e
    }
  } catch (e: any) { t.error = String(e?.message ?? e) }
  t.state = ''
  if (ai.chat !== chat) return
  ai.busy = false
  if (!t.error && !t.stopped && q.conn) check(t, q.conn)
}
/** Looks in the database whether the tables and columns of the answer exist. */
async function check(t: Turn, cid: string) {
  const b = blocks(t.text)
  for (let i = 0; i < b.length; i++) if (b[i].code && isSql(b[i])) try {
    if (!(await api.SQLTables(b[i].text)).length) continue
    const r = await browse(cid, (k) => api.CheckNames(k, b[i].text))
    if (r) t.checks[i] = r
  } catch { t.checks[i] = ['The names could not be checked'] }
}

/** Asks AI for the condition of one table. The answer is only text; the user decides whether to use it. */
export async function condition(chat: string, cid: string, table: string, words: string): Promise<string> {
  try {
    const q: Question = { chat, conn: cid, sql: '', error: '', tables: [table], text: `Write only the condition that comes after WHERE in a query on ${table}, in one sql block, without the word WHERE and without a semicolon. It must show these rows: ${words}` }
    await ready(q)
    const a = await api.AskAI(q)
    if (a.stopped) return ''
    const b = blocks(a.text).find((b) => b.code)
    if (!b || /^\s*(select|with)\b/i.test(b.text)) throw new Error('AI gave no condition for this. Say it in other words')
    return b.text.replace(/^\s*where\b/i, '').replace(/;\s*$/, '').replace(/--.*$/gm, '').replace(/\s*\n\s*/g, ' ').trim()
  } finally { api.CloseAIChat(chat) }
}

export const isSql = (b: Block) => /^(sql|plsql|oracle)$/i.test(b.lang) || (!b.lang && /^\s*(select|with|insert|update|delete|merge|create|alter|begin|declare)\b/i.test(b.text))
/** Splits an answer into text and code. Code that is still being written counts as code. */
export function blocks(s: string): Block[] {
  const out: Block[] = []
  let code = false, lang = '', lines: string[] = []
  const end = () => { const text = lines.join('\n'); if (text.trim()) out.push({ code, lang, text: code ? text : text.trim() }); lines = [] }
  for (const l of s.split('\n')) {
    const f = l.match(/^\s*```\s*([\w+-]*)\s*$/)
    if (f && (code ? !f[1] : true)) { end(); code = !code; lang = code ? f[1] : '' } else lines.push(l)
  }
  end()
  return out
}
/** Bold, code and headings of a text block. Everything else stays as it was written. */
export function inline(s: string): { kind: 'b' | 'code' | ''; text: string }[] {
  return s.replace(/^#{1,6}\s+(.+)$/gm, '**$1**').replace(/^(\s*)[*-]\s+/gm, '$1• ').split(/(\*\*[^*\n]+\*\*|`[^`\n]+`)/).filter(Boolean)
    .map((t) => /^\*\*.+\*\*$/.test(t) ? { kind: 'b', text: t.slice(2, -2).replaceAll('`', '') } : /^`.+`$/.test(t) ? { kind: 'code', text: t.slice(1, -1) } : { kind: '', text: t })
}
