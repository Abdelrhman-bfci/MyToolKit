import { api, type Comparison, type LogFlow, type LogsView } from './api'
import { dateTime, sideLabel, sideValue, stateName, took } from './logfmt'

// One document model, rendered twice: as plain text for a ticket or a chat,
// and as a single self-contained HTML file for attaching. Nothing here reads
// anything the window does not already have, except payload bodies, which are
// asked for by id and capped so a large message cannot bloat the file.

export interface ExportDoc {
  title: string
  subtitle: string
  text: string
  html: string
  name: string
  /** The same document as JSON, for the PDF writer: title, subtitle, sections, footer. */
  pdf: string
  /** The file name the PDF save offers. */
  pdfName: string
}

type Section =
  | { kind: 'facts'; heading: string; facts: [string, string][] }
  | { kind: 'table'; heading: string; columns: string[]; rows: string[][] }
  | { kind: 'list'; heading: string; items: string[] }
  | { kind: 'code'; heading: string; note?: string; code: string }

interface Doc {
  title: string
  subtitle: string
  sections: Section[]
}

const LIMIT = 20000

/** Reads one payload body, cut to a length a ticket can carry. */
async function body(id?: number): Promise<string> {
  if (!id) return ''
  try {
    const text = await api.LogPayload(id)
    return text.length > LIMIT ? text.slice(0, LIMIT) + '\n… cut at ' + LIMIT.toLocaleString() + ' characters' : text
  } catch {
    return ''
  }
}

const esc = (value: string) => value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

function text(doc: Doc): string {
  const out: string[] = [doc.title, doc.subtitle, '']
  for (const section of doc.sections) {
    out.push(section.heading, '-'.repeat(Math.min(72, section.heading.length + 8)))
    if (section.kind === 'facts') {
      const width = Math.max(...section.facts.map(([key]) => key.length))
      for (const [key, value] of section.facts) out.push('  ' + key.padEnd(width) + '  ' + value)
    } else if (section.kind === 'list') {
      for (const item of section.items) out.push('  · ' + item)
      if (!section.items.length) out.push('  (none)')
    } else if (section.kind === 'code') {
      if (section.note) out.push('  ' + section.note)
      out.push(section.code.trimEnd())
    } else {
      const widths = section.columns.map((column, i) => Math.max(column.length, ...section.rows.map((row) => (row[i] ?? '').length)))
      const line = (row: string[]) => '  ' + row.map((cell, i) => (cell ?? '').padEnd(widths[i])).join('  ').trimEnd()
      out.push(line(section.columns))
      out.push('  ' + widths.map((w) => '-'.repeat(w)).join('  '))
      for (const row of section.rows) out.push(line(row))
      if (!section.rows.length) out.push('  (none)')
    }
    out.push('')
  }
  return out.join('\n').trimEnd() + '\n'
}

const CSS = `
:root { color-scheme: light }
body { margin: 0; padding: 40px; background: #f6f7fb; color: #1b2030;
  font: 14px/1.6 -apple-system, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; }
main { max-width: 980px; margin: 0 auto; background: #fff; border: 1px solid #e3e6ef;
  border-radius: 13px; box-shadow: 0 2px 10px #1018300f; padding: 28px 32px 32px; }
h1 { margin: 0 0 4px; font-size: 22px; letter-spacing: -.03em; }
.sub { margin: 0 0 22px; color: #6b7280; font-size: 13px; }
h2 { margin: 26px 0 8px; font-size: 14px; letter-spacing: -.01em; color: #4a5165;
  border-bottom: 1px solid #eceef5; padding-bottom: 6px; }
dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 18px; margin: 0; font-size: 13px; }
dt { color: #6b7280; } dd { margin: 0; }
table { border-collapse: collapse; width: 100%; font-size: 12.5px; }
th, td { text-align: left; padding: 6px 10px; border-bottom: 1px solid #eceef5; white-space: nowrap; }
th { color: #6b7280; font-weight: 550; background: #f8f9fc; }
td { color: #3a4053; }
ul { margin: 0; padding-left: 18px; font-size: 13px; }
pre { margin: 0; padding: 12px 14px; background: #f8f9fc; border: 1px solid #eceef5; border-radius: 9px;
  font: 12px/1.65 ui-monospace, "Cascadia Mono", Menlo, Consolas, monospace; overflow-x: auto; white-space: pre-wrap; }
.note { margin: 0 0 6px; color: #6b7280; font-size: 12px; }
footer { margin-top: 26px; color: #9aa1b1; font-size: 11.5px; }
`

function html(doc: Doc): string {
  const parts: string[] = []
  for (const section of doc.sections) {
    parts.push('<h2>' + esc(section.heading) + '</h2>')
    if (section.kind === 'facts') {
      parts.push('<dl>' + section.facts.map(([key, value]) => '<dt>' + esc(key) + '</dt><dd>' + esc(value) + '</dd>').join('') + '</dl>')
    } else if (section.kind === 'list') {
      parts.push(section.items.length ? '<ul>' + section.items.map((item) => '<li>' + esc(item) + '</li>').join('') + '</ul>' : '<p class="note">None.</p>')
    } else if (section.kind === 'code') {
      if (section.note) parts.push('<p class="note">' + esc(section.note) + '</p>')
      parts.push('<pre>' + esc(section.code) + '</pre>')
    } else {
      parts.push(
        '<table><thead><tr>' + section.columns.map((column) => '<th>' + esc(column) + '</th>').join('') + '</tr></thead><tbody>' +
          section.rows.map((row) => '<tr>' + row.map((cell) => '<td>' + esc(cell ?? '') + '</td>').join('') + '</tr>').join('') +
          '</tbody></table>',
      )
    }
  }
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>${esc(doc.title)}</title><style>${CSS}</style></head>
<body><main><h1>${esc(doc.title)}</h1><p class="sub">${esc(doc.subtitle)}</p>
${parts.join('\n')}
<footer>Exported from the log explorer on ${esc(new Date().toLocaleString())}. The payloads are the lines the log carried, nothing else was added.</footer>
</main></body></html>`
}

const slug = (value: string) => value.replace(/[^\w.-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60) || 'export'

function pack(doc: Doc, name: string): ExportDoc {
  const footer = 'Exported from the log explorer on ' + new Date().toLocaleString() + '.'
  return {
    title: doc.title,
    subtitle: doc.subtitle,
    text: text(doc),
    html: html(doc),
    name,
    pdf: JSON.stringify({ title: doc.title, subtitle: doc.subtitle, sections: doc.sections, footer }),
    pdfName: name.replace(/\.html$/, '.pdf'),
  }
}

/** One flow: what was called, what failed, and the bodies that show why. */
export async function flowDoc(flow: LogFlow, files: string[]): Promise<ExportDoc> {
  const sections: Section[] = []
  const facts: [string, string][] = [
    ['Request', flow.code || flow.id],
    ['Id', flow.id],
    ['State', stateName(flow) + (flow.status ? ' · ' + flow.status : '')],
    ['Duration', took(flow.duration)],
  ]
  if (flow.thread) facts.push(['Thread', flow.thread])
  if (flow.entryCode) facts.push(['Entry code', flow.entryCode])
  if (flow.traceId) facts.push(['Trace', flow.traceId])
  facts.push(['Files', files.join(', ')])
  sections.push({ kind: 'facts', heading: 'Flow', facts })

  const calls = flow.integrations ?? []
  sections.push({
    kind: 'table',
    heading: 'Calls (' + calls.length + ')',
    columns: ['Call', 'Request', 'Time', 'Status'],
    rows: calls.map((call) => [call.caller + ' → ' + call.service, call.request || '', took(call.duration), call.status || '—']),
  })

  const issues = flow.issues ?? []
  sections.push({
    kind: 'table',
    heading: 'Issues (' + issues.length + ')',
    columns: ['Issue', 'Message', 'Request', 'Status'],
    rows: issues.map((issue) => [issue.code || 'Exception', issue.statusMessage || '', issue.request || '', issue.status || '—']),
  })

  const events = flow.events ?? []
  sections.push({
    kind: 'table',
    heading: 'Events (' + events.length + ')',
    columns: ['Time', 'Kind', 'Code', 'Request', 'Format'],
    rows: events.map((event) => [dateTime(event.time), event.kind, event.code || '', event.request || '', event.payload?.format || '']),
  })

  // The bodies that explain a failure: the entry call and every call that did
  // not answer 200. Everything else would bury the file in payloads.
  const failing = calls.filter((call) => call.status && call.status !== '200')
  const chosen = calls.filter((call, i) => i === 0 || failing.includes(call))
  for (const call of chosen) {
    for (const message of call.messages ?? []) {
      const text = await body(message.payload?.id)
      if (!text.trim()) continue
      sections.push({
        kind: 'code',
        heading: (message.kind === 'response' ? 'Response' : 'Request') + ' · ' + call.caller + ' → ' + call.service + ' · ' + (message.code || message.request || ''),
        note: dateTime(message.time) + (message.payload?.format ? ' · ' + message.payload.format : ''),
        code: text,
      })
    }
  }

  const title = (flow.code || flow.id) + ' · ' + flow.id
  const subtitle = [stateName(flow), flow.status, took(flow.duration), files.join(', ')].filter(Boolean).join(' · ')
  return pack({ title, subtitle, sections }, 'flow-' + slug(flow.code || flow.id) + '-' + slug(flow.id) + '.html')
}

/** One comparison: what changed between two flows. */
export async function compareDoc(a: LogFlow, b: LogFlow, comparison: Comparison, valuesOnly: boolean): Promise<ExportDoc> {
  const sections: Section[] = [
    {
      kind: 'facts',
      heading: 'Compared',
      facts: [
        ['A', (a.code || a.id) + ' · ' + a.id + ' · ' + stateName(a) + ' · ' + took(a.duration)],
        ['B', (b.code || b.id) + ' · ' + b.id + ' · ' + stateName(b) + ' · ' + took(b.duration)],
        ['Mode', valuesOnly ? 'Values and logic, ignoring ids and timings' : 'Everything, including ids and timings'],
      ],
    },
  ]
  const show = (heading: string, rows: { a?: any; b?: any; change: string }[]) => {
    const changed = rows.filter((row) => row.change.toLowerCase() !== 'same')
    sections.push({
      kind: 'table',
      heading: heading + ' (' + changed.length + ' of ' + rows.length + ' changed)',
      columns: ['Change', 'Row', 'A', 'B'],
      rows: changed.map((row) => [row.change, sideLabel(row.a) || sideLabel(row.b), sideValue(row.a) || '—', row.b ? sideValue(row.b) || '—' : '—']),
    })
  }
  show('Calls', comparison.calls ?? [])
  show('Events', comparison.events ?? [])
  show('Configuration', comparison.settings ?? [])
  show('Issues', comparison.issues ?? [])
  const title = (a.code || a.id) + ' vs ' + (b.code || b.id)
  return pack({ title, subtitle: a.id + ' · ' + b.id, sections }, 'compare-' + slug(a.id) + '-vs-' + slug(b.id) + '.html')
}

/** The dashboard: the numbers a reviewer asks for, without the charts. */
export function dashboardDoc(view: LogsView): ExportDoc {
  const totals = (view.metrics?.totals ?? {}) as Record<string, any>
  const rows = view.metrics?.rows ?? []
  const sections: Section[] = [
    {
      kind: 'facts',
      heading: 'Summary',
      facts: [
        ['Measured requests', (totals.measured ?? 0).toLocaleString() + (totals.unmeasured ? ' · ' + totals.unmeasured + ' missing timings' : '')],
        ['Request codes', (totals.groups ?? rows.length).toLocaleString()],
        ['Average', took(totals.average)],
        ['Median', took(totals.median)],
        ['P95', took(totals.p95)],
        ['Peak', took(totals.peak)],
        ['Non-200', (totals.errors ?? 0).toLocaleString() + ' of ' + (totals.known ?? 0).toLocaleString() + ' known statuses'],
        ['Files', view.files.join(', ')],
      ],
    },
    {
      kind: 'table',
      heading: 'Request breakdown',
      columns: ['Request code', 'Measured', 'Average', 'Median', 'P95', 'Peak', 'Non-200'],
      rows: rows.map((row) => [row.label, String(row.samples), took(row.average), took(row.median), took(row.p95), took(row.slowest), String(row.errors)]),
    },
  ]
  const worst = [...rows].sort((x, y) => (y.p95 ?? 0) - (x.p95 ?? 0)).slice(0, 3)
  if (worst.length) {
    sections.push({
      kind: 'list',
      heading: 'Slowest by P95',
      items: worst.map((row) => row.label + ' · P95 ' + took(row.p95) + ' · ' + row.samples + ' measured · ' + row.errors + ' non-200'),
    })
  }
  const date = new Date().toISOString().slice(0, 10)
  return pack({ title: 'Request performance', subtitle: view.files.join(', ') + ' · exported ' + date, sections }, 'dashboard-' + date + '.html')
}

/** Base64 of the UTF-8 bytes, the shape SaveBytes expects. */
export function toBase64(value: string): string {
  const bytes = new TextEncoder().encode(value)
  let binary = ''
  for (let i = 0; i < bytes.length; i += 8192) binary += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return btoa(binary)
}
