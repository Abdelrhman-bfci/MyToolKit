import type { ToolId } from './tools'
import type { ExportDoc } from './export'
import type { AlertReport, BodyMatch } from './api'
import { api, onAI, type Comparison, type Conn, type DbObject, type LogFlow, type LogsView, type Project, type Proposal, type SolveTree, type TraceStep } from './api'

export interface Tab { key: string; kind: 'request' | 'mock' | 'project' | 'sql' | 'obj' | 'tools' | 'logs'; live?: boolean; obj?: DbObject; find?: string; view?: string; pid: string; id: string; title: string; dirty: boolean; goto?: { op: string; resp?: string } }
export interface Dialog { kind: 'project' | 'import' | 'wsdl' | 'mock' | 'action' | 'tomock' | 'conn' | 'sqldev'; pid?: string; iid?: string; mid?: string; data?: any }

export const app = $state({
  projects: [] as Project[], tabs: [] as Tab[], active: '', dialog: null as Dialog | null,
  conns: [] as Conn[], side: 'soap' as 'soap' | 'db',
  login: null as { cid: string; message: string; answer: (v: { password: string; remember: boolean } | null) => void } | null,
  question: null as { title: string; text: string; yes: string; answer: (v: boolean) => void } | null,
  finding: false, theme: '' as '' | 'light' | 'dark',
  toast: null as { text: string; bad: boolean } | null, ready: false,
})
/** Small choices of the window, kept on this PC. */
export function kept<T>(k: string, d: T): T { try { const v = localStorage.getItem(k); return v === null ? d : JSON.parse(v) } catch { return d } }
export const keep = (k: string, v: unknown) => localStorage.setItem(k, JSON.stringify(v))
export function setTheme(t: '' | 'light' | 'dark') { app.theme = t; keep('theme', t); if (t) document.documentElement.dataset.theme = t; else delete document.documentElement.dataset.theme }
export interface Saved { name: string; sql: string }
export const saved = () => kept<Saved[]>('saved', [])
/** The colour of a connection says which environment it is. */
export const ENVS: Record<string, string> = { blue: 'Local', amber: 'Test', red: 'Production' }
export const envOf = (c?: Conn) => ENVS[c?.color ?? ''] ?? ''
/** Object lists that were read already, by connection. The search over everything uses them. */
export const lists = new Map<string, DbObject[]>()
/** Save functions of the open tabs, by tab key. */
export const savers = new Map<string, () => Promise<void>>()
/** Run functions of the SQL sheets, and what they ask before closing with open changes. */
export const runners = new Map<string, { run: (whole: boolean) => unknown; end: (commit: boolean) => unknown; put: (sql: string, go: boolean) => boolean; current?: () => Promise<string>; selected?: () => string; replace?: (old: string, text: string) => boolean }>()
export const closers = new Map<string, () => Promise<boolean>>()

/** What is in the small tools. It is kept until the program closes, and never written to disk. */
export const tools = $state({ id: 'format' as ToolId, text: '', other: '', small: false, back: false, safe: false, plus: true, column: '', quotes: true, once: true, zone: 'Africa/Cairo', tidy: true, spaces: false, from: '', picked: '' })
/** Opens the tools, with the text that is selected in the open sheet. */
export function openTool(id?: ToolId) {
  const s = runners.get(app.active)?.selected?.() ?? ''
  if (id) tools.id = id
  if (s.trim()) { tools.text = tools.picked = s; tools.from = app.active; if (id === 'list') tools.column = '' }
  else if (app.active !== 'tools') tools.from = ''
  open('tools', '', '')
}

/** The open log selection. It stays while another tab is shown. */
export const logs = $state({
  view: null as LogsView | null, scope: 'thread' as 'thread' | 'trace' | 'span', selected: 0, bodyMatches: [] as BodyMatch[], bodyQuery: '', alerts: null as AlertReport | null,
  query: '', state: 'all', sort: 'latest', dashboard: false, issues: false, busy: false,
  compare: -1, compareB: -1, compareOpen: false, picking: '' as '' | 'A' | 'B', changedOnly: false,
  valuesOnly: true, comparison: null as Comparison | null, plain: '', formatted: false,
  pane: 'graph' as 'graph' | 'events' | 'details' | 'timeline', steps: null as TraceStep[] | null,
  bookmarks: [] as string[], starred: false, page: 0,
  raw: '', payload: '', panel: '' as '' | 'raw' | 'body',
  records: 'calls' as 'calls' | 'issues' | 'events' | 'comparison',
  history: false, interval: -1, exporting: null as ExportDoc | null,
})
/** Opens log files and shows them in their own tab. */
export async function openLogs() {
  const v = await attempt(() => api.OpenLogs())
  if (!v) return
  logs.view = v
  logs.selected = 0
  logs.dashboard = false
  logs.issues = false
  logs.panel = ''
  logs.scope = 'thread'
  open('logs', '', '')
  loadAlerts()
}
/** Reads a selection from the history again. */
export async function openRecentLogs(id: string) {
  const v = await attempt(() => api.OpenRecentLog(id))
  if (!v) return
  logs.view = v
  logs.selected = 0
  logs.dashboard = false
  logs.issues = false
  logs.panel = ''
  open('logs', '', '')
  loadAlerts()
}
/** Opens the export drawer on a document that is ready to save or copy. */
export function openExport(doc: ExportDoc | null) { logs.exporting = doc }

/** Opens the recent logs drawer, the way Flowline keeps them. */
export function openHistory() { logs.history = true }
export function closeHistory() { logs.history = false }
/** Shows one flow the dashboard pointed at. */
export function showFlow(index: number) {
  logs.dashboard = false
  logs.issues = false
  logs.selected = index
  logs.panel = ''
  logs.records = 'calls'
  if (logs.pane === 'details') { logs.steps = null; loadSteps() }
}
/** Follows the classes that handled the selected request. */
export async function loadSteps() {
  if (logs.pane !== 'details') return
  const scope = logs.scope === 'thread' ? '' : logs.scope
  const steps = await attempt(() => api.LogSteps(logs.selected, scope, ''))
  logs.steps = steps ?? null
}
/** The mark of a flow in this session. It survives filtering and paging. */
export const markOf = (scope: string, id: string) => scope + '\u0000' + id
/** Bookmarks one flow, or takes the mark away. */
export function toggleBookmark(scope: string, id: string) {
  const mark = markOf(scope, id)
  const at = logs.bookmarks.indexOf(mark)
  if (at >= 0) logs.bookmarks.splice(at, 1)
  else logs.bookmarks.push(mark)
}
export const isMarked = (scope: string, id: string) => logs.bookmarks.includes(markOf(scope, id))

/** Switches the detail between events, the class steps and the timeline. */
export function showPane(pane: 'graph' | 'events' | 'details' | 'timeline') {
  logs.pane = logs.pane === pane && pane !== 'graph' ? 'events' : pane
  if (logs.pane === 'details') { logs.steps = null; loadSteps() }
}
export const showGraph = () => showPane('graph')
export const showDetails = () => showPane('details')
export const showTimeline = () => showPane('timeline')

/** Indents the XML documents in the open raw log, or puts it back. */
export async function formatRaw() {
  if (logs.panel !== 'raw') return
  if (logs.formatted) { logs.raw = logs.plain; logs.formatted = false; return }
  logs.plain = logs.raw
  const text = await attempt(() => api.FormatLogXML(logs.raw))
  if (text === undefined) return
  logs.raw = text
  logs.formatted = true
}
/** Indents the open body as XML or JSON, or puts it back. */
export async function formatBody() {
  if (logs.panel !== 'body') return
  if (logs.formatted) { logs.payload = logs.plain; logs.formatted = false; return }
  logs.plain = logs.payload
  const text = (await attempt(() => api.FormatXML(logs.payload))) ?? (await attempt(() => api.FormatJSON(logs.payload)))
  if (text === undefined) { say('This body is neither XML nor JSON', true); return }
  logs.payload = text
  logs.formatted = true
}

/** Marks the selected flow as side A, or clears the comparison. */
export function markCompare() {
  logs.compare = logs.compare === logs.selected ? -1 : logs.selected
  logs.comparison = null
  if (logs.compare >= 0) loadComparison()
}
/** The flows the open tab is listing, in the order the panels show them. */
export function logList(): LogFlow[] {
  const v = logs.view
  if (!v) return []
  return logs.scope === 'trace' ? v.traces : logs.scope === 'span' ? v.spans : v.flows
}
/** Reads the differences between the two sides of the comparison. */
export async function loadComparison(a = logs.compare, b = logs.compareB) {
  if (a < 0 || b < 0 || a === b) { logs.comparison = null; return }
  const scope = logs.scope === 'thread' ? '' : logs.scope
  const result = await attempt(() => api.LogCompare(a, b, scope, logs.valuesOnly))
  logs.comparison = result ?? null
}
/** Opens the comparison with this flow as A and the flow after it as B. */
export async function openCompare(index = logs.selected) {
  const rows = logList()
  if (!rows.length) return
  const other = rows.findIndex((_, i) => i !== index)
  logs.compare = index
  logs.compareB = logs.compareB >= 0 && logs.compareB !== index ? logs.compareB : other >= 0 ? other : index
  logs.compareOpen = true
  logs.picking = ''
  logs.valuesOnly = true
  logs.changedOnly = false
  await loadComparison()
}
export function closeCompare() {
  logs.compareOpen = false
  logs.picking = ''
}
/** Points one side of the comparison at another flow. */
export async function setCompareSide(side: 'A' | 'B', index: number) {
  if (side === 'A') logs.compare = index
  else logs.compareB = index
  logs.picking = ''
  await loadComparison()
}
export async function swapCompare() {
  const a = logs.compare
  logs.compare = logs.compareB
  logs.compareB = a
  await loadComparison()
}

/** Compares the open logs with the baseline stored for them. */
export async function loadAlerts() {
  if (!logs.view) { logs.alerts = null; return }
  const report = await attempt(() => api.LogAlerts())
  logs.alerts = report ?? null
}

/** Makes what the logs show now the baseline alerts are judged against. */
export async function acceptBaseline() {
  const report = await attempt(() => api.LogAcceptBaseline())
  if (!report) return
  logs.alerts = report
  say('Baseline saved. Alerts start from this log as it is now.')
}

/** Forgets the stored baseline, so the next open sets a new one. */
export async function resetAlerts() {
  const done = await attempt(() => api.LogResetAlerts())
  if (done === undefined) return
  await loadAlerts()
  say('Baseline cleared.')
}

/** Searches inside every request and response body, not only the flow fields. */
let bodySearch: ReturnType<typeof setTimeout> | null = null
export function searchBodies() {
  if (bodySearch) clearTimeout(bodySearch)
  const query = logs.query.trim()
  if (!query || !logs.view) { logs.bodyMatches = []; logs.bodyQuery = ''; return }
  const scope = logs.scope === 'thread' ? '' : logs.scope
  bodySearch = setTimeout(async () => {
    try {
      const found = await api.LogSearchBodies(query, scope)
      if (logs.query.trim() !== query) return
      logs.bodyMatches = found
      logs.bodyQuery = query
    } catch {
      logs.bodyMatches = []
    }
  }, 220)
}

/** Opens the body a payload match was found in, on the flow that carried it. */
export async function showBodyMatch(hit: BodyMatch) {
  logs.selected = hit.index
  logs.panel = ''
  await showRaw('body', '', hit.payload)
}

/** Shows the raw lines or the body of the selected flow. */
export async function showRaw(which: 'raw' | 'body', source = '', id = -1) {
  if (!logs.view) return
  const list = logs.scope === 'trace' ? logs.view.traces : logs.scope === 'span' ? logs.view.spans : logs.view.flows
  const flow = list[logs.selected]
  if (!flow) return
  if (which === 'raw') {
    const text = await attempt(() => api.LogRaw(logs.selected, logs.scope === 'thread' ? '' : logs.scope, source || flow.logRanges?.[0]?.source || logs.view!.files[0]))
    if (text === undefined) return
    logs.raw = text
    logs.panel = 'raw'
    logs.formatted = false
    return
  }
  const body = await attempt(() => api.LogPayload(id))
  if (body === undefined) return
  logs.payload = body
  logs.panel = 'body'
  logs.formatted = false
}

/** The question about the open flow. Nothing is kept after the app closes. */
export const logChat = $state({
  open: false, text: '', summary: '', busy: false, asked: false,
  turns: [] as { q: string; a: string }[],
})
/** The chat id of a flow: a conversation per request, for this session. */
export const logChatId = () => 'log:' + logs.scope + ':' + (logs.view ? (logs.scope === 'trace' ? logs.view.traces : logs.scope === 'span' ? logs.view.spans : logs.view.flows)[logs.selected]?.id ?? '' : '')
/** Opens the question panel and reads the summary the window will send. */
export async function openLogChat() {
  logChat.open = !logChat.open
  if (!logChat.open || logChat.asked) return
  const scope = logs.scope === 'thread' ? '' : logs.scope
  const summary = await attempt(() => api.LogSummary(logs.selected, scope))
  if (summary === undefined) return
  logChat.summary = summary
  logChat.asked = true
}
/** Sends the question, and the answer is filled in as it is written. */
export async function askLog() {
  const text = logChat.text.trim()
  if (!text || logChat.busy) return
  const id = logChatId()
  const turn = { q: text, a: '' }
  logChat.turns = [...logChat.turns, turn]
  logChat.text = ''
  logChat.busy = true
  const stop = onAI((e) => { if (e.chat === id) turn.a = e.text })
  try {
    const answer = await api.AskLog(id, text, logChat.summary)
    turn.a = answer.text
    if (answer.stopped) turn.a += '\n\n[stopped]'
  } catch (e: any) {
    turn.a = String(e?.message ?? e)
  } finally {
    stop()
    logChat.busy = false
  }
}
/** Stops the answer being written. */
export async function stopLogChat() { await attempt(() => api.StopAI(logChatId())) }
/** Forgets the conversation with Cursor and clears the panel. */
export async function clearLogChat() {
  await attempt(() => api.CloseAIChat(logChatId()))
  logChat.turns = []
  logChat.text = ''
}

/** A fix proposed over source files, waiting for approval. */
export const solve = $state({
  open: false, tree: null as SolveTree | null, chosen: [] as string[], busy: false,
  proposal: null as Proposal | null, branch: '', message: '', commit: '', error: '',
  context: '', issue: '',
})
/** Opens the fix drawer for one issue, with the summary as the starting context. */
export async function openSolve(issue: string) {
  solve.open = true
  solve.issue = issue
  solve.error = ''
  if (solve.context) return
  const scope = logs.scope === 'thread' ? '' : logs.scope
  const summary = await attempt(() => api.LogSummary(logs.selected, scope))
  solve.context = summary ?? ''
}
/** Asks for the project folder and lists what a fix may read. */
export async function solveChoose() {
  const tree = await attempt(() => api.SolveChoose())
  if (!tree) return
  solve.tree = tree
  solve.chosen = tree.files.slice(0, 40).map((f) => f.path)
  solve.proposal = null
  solve.commit = ''
  solve.error = ''
  solve.branch = 'fix/log-issue'
  solve.message = 'Fix the issue seen in the log'
}
export function solveToggle(path: string) {
  const at = solve.chosen.indexOf(path)
  if (at >= 0) solve.chosen.splice(at, 1)
  else solve.chosen.push(path)
  solve.proposal = null
}
export const solveAll = (on: boolean) => { solve.chosen = on && solve.tree ? solve.tree.files.map((f) => f.path) : []; solve.proposal = null }
/** Asks Cursor for a change over the chosen files. */
export async function solvePropose() {
  if (!solve.tree || !solve.chosen.length || solve.busy) return
  solve.busy = true
  solve.error = ''
  solve.proposal = null
  try {
    const scope = logs.scope === 'thread' ? '' : logs.scope
    const evidence = solve.context.trim() || (await api.LogSummary(logs.selected, scope))
    solve.proposal = await api.SolvePropose(solve.tree.dir, solve.chosen, evidence)
  } catch (e: any) {
    solve.error = String(e?.message ?? e)
  } finally {
    solve.busy = false
  }
}
/** Commits the approved change on a new branch, locally. */
export async function solveApply() {
  if (!solve.tree || !solve.proposal || solve.busy) return
  solve.busy = true
  solve.error = ''
  try {
    solve.commit = await api.SolveApply(solve.tree.dir, solve.proposal.diff, solve.message, solve.branch)
    solve.proposal = null
  } catch (e: any) {
    solve.error = String(e?.message ?? e)
  } finally {
    solve.busy = false
  }
}

export const ask = (title: string, text: string, yes: string) => new Promise<boolean>((answer) => (app.question = { title, text, yes, answer }))
export async function refreshConns() {
  const l = await attempt(() => api.Connections())
  if (l) app.conns = l
  for (const t of app.tabs) if (t.kind === 'sql') t.title = nameOf(t) ?? t.title
}
/** Logs in for a sheet or for the object browser. Asks for the password when it is needed. */
export async function login(key: string, cid: string): Promise<boolean> {
  let r = await api.OpenSheet(key, cid, '', false)
  while (r.needPassword) {
    while (app.login) await new Promise((f) => setTimeout(f, 100)) // one question at a time
    const again = await api.OpenSheet(key, cid, '', false) // perhaps answered meanwhile for another sheet
    if (!again.needPassword) return true
    const a = await new Promise<{ password: string; remember: boolean } | null>((answer) => (app.login = { cid, message: again.message, answer }))
    app.login = null
    if (!a) return false
    r = await api.OpenSheet(key, cid, a.password, a.remember)
  }
  return true
}
/** Runs a call of the object browser, and connects first when needed. */
export async function browse<T>(cid: string, f: (key: string) => Promise<T>): Promise<T | undefined> {
  const key = 'browse:' + cid
  for (let k = 0; ; k++) {
    if (!(await login(key, cid))) return undefined
    try { return await f(key) } catch (e: any) { if (k || !/connection (was lost|is closed)|not connected/.test(String(e?.message ?? e))) throw e } // once more after a lost connection
  }
}
export function openObject(cid: string, o: DbObject, find = '', view = '') {
  const id = [cid, o.owner, o.kind, o.name].join('|')
  if (!app.tabs.some((t) => t.key === 'obj' + id)) app.tabs.push({ key: 'obj' + id, kind: 'obj', pid: cid, id, title: o.name, dirty: false, obj: o, find, view })
  else Object.assign(app.tabs.find((t) => t.key === 'obj' + id)!, { find, view })
  app.active = 'obj' + id
}
/** Puts SQL in the last used sheet of a connection, or opens one, and may run it. */
export async function toSheet(cid: string, sql: string, go: boolean) {
  const t = app.tabs.find((t) => t.key === app.active && t.kind === 'sql' && t.pid === cid) ?? app.tabs.find((t) => t.kind === 'sql' && t.pid === cid)
  if (t) app.active = t.key; else open('sql', cid, cid + '#1')
  const key = app.active
  for (let k = 0; k < 200; k++) { if (runners.get(key)?.put(sql, go)) return; await new Promise((f) => setTimeout(f, 30)) }
  say('The sheet is busy. Stop its query or open a new sheet.', true)
}
/** Names that need quotes keep them. */
export const ident = (n: string) => (/^[A-Z][A-Z0-9_$#]*$/.test(n) ? n.toLowerCase() : '"' + n + '"')
// One save after another for each sheet, and opening waits for the last one, so
// a sheet that is closed and opened again never shows older text.
const writes = new Map<string, Promise<void>>()
export function saveSheet(cid: string, n: number, text: string): Promise<void> {
  const k = cid + '#' + n
  const p = (writes.get(k) ?? Promise.resolve()).catch(() => {}).then(() => api.SaveSheet(cid, n, text))
  writes.set(k, p)
  return p
}
export async function readSheet(cid: string, n: number) {
  await writes.get(cid + '#' + n)?.catch(() => {})
  return api.GetSheet(cid, n)
}
/** Opens the first sheet of a connection that is not open yet. */
export function newSheet(cid: string) {
  for (let n = 1; n < 100; n++) if (!app.tabs.some((t) => t.key === 'sql' + cid + '#' + n)) { open('sql', cid, cid + '#' + n); return }
}

let timer = 0
export function say(text: string, bad = false) {
  app.toast = { text, bad }
  clearTimeout(timer)
  timer = window.setTimeout(() => (app.toast = null), bad ? 9000 : 2500)
}
/** Runs an action and shows its error. Gives undefined when it failed. */
export async function attempt<T>(f: () => Promise<T>): Promise<T | undefined> {
  try { return await f() } catch (e: any) { say(String(e?.message ?? e), true) }
}
export async function refresh() {
  const s = await attempt(() => api.State())
  if (!s) return
  app.projects = s.projects
  for (const t of app.tabs) {
    const n = nameOf(t)
    if (n) t.title = n
  }
  if (!app.ready && s.problems.length) say(s.problems.join('\n'), true)
  app.ready = true
}
const nameOf = (t: Tab) => {
  if (t.kind === 'tools') return 'Tools'
  if (t.kind === 'logs') return 'Logs'
  if (t.kind === 'sql') { const n = t.id.split('#')[1], c = app.conns.find((c) => c.id === t.pid)?.name; return c && n !== '1' ? `${c} ${n}` : c }
  const p = app.projects.find((p) => p.id === t.pid)
  if (t.kind === 'obj') return t.obj?.name
  if (t.kind === 'project') return p?.name
  if (t.kind === 'mock') return p?.mocks.find((m) => m.id === t.id)?.name
  return p?.interfaces.flatMap((i) => i.requests).find((r) => r.id === t.id)?.name
}
export function open(kind: Tab['kind'], pid: string, id: string, goto?: Tab['goto']) {
  const key = kind + id
  let t = app.tabs.find((t) => t.key === key)
  if (!t) {
    app.tabs.push({ key, kind, pid, id, title: '', dirty: false })
    t = app.tabs[app.tabs.length - 1]
    t.title = nameOf(t) ?? ''
  }
  if (goto) t.goto = goto
  app.active = key
}
export async function close(key: string, force = false) {
  let i = app.tabs.findIndex((t) => t.key === key)
  if (i < 0) return
  const own = closers.get(key)
  if (!force && app.tabs[i].dirty && own) { if (!(await own())) return }
  else if (!force && app.tabs[i].dirty && !(await attempt(() => api.Confirm('Unsaved changes', `Close "${app.tabs[i].title}" and lose its changes?`)))) return
  i = app.tabs.findIndex((t) => t.key === key) // others may have closed meanwhile
  if (i < 0) return
  const gone = app.tabs[i]
  app.tabs.splice(i, 1)
  savers.delete(key)
  const cid = gone.pid
  if ((gone.kind === 'sql' || gone.kind === 'obj') && !app.tabs.some((t) => t.pid === cid)) api.CloseSheet('browse:' + cid)
  if (app.active === key) app.active = app.tabs[Math.min(i, app.tabs.length - 1)]?.key ?? ''
}
export const closeProjectTabs = (pid: string) => { for (const t of app.tabs.filter((t) => t.pid === pid)) close(t.key, true) }
