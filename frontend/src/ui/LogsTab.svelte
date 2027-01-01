<script lang="ts">
  import { flowDoc } from '../lib/export'
  import { api, type BodyMatch, type LogCall, type LogEvent, type LogFlow, type TraceValue } from '../lib/api'
  import { askLog, attempt, clearLogChat, closeCompare, formatRaw, isMarked, loadSteps, logChat, logs, openCompare, openExport, openHistory, openLogChat, openLogs, openRecentLogs, showPane, showRaw, say, solve, solveAll, solveApply, acceptBaseline, openSolve, resetAlerts, searchBodies, solveChoose, solvePropose, solveToggle, stopLogChat, toggleBookmark } from '../lib/state.svelte'
  import { dateTime, stateName, stateTone, took } from '../lib/logfmt'
  import Icon from './Icon.svelte'
  import LogChatDrawer from './LogChatDrawer.svelte'
  import SolveDrawer from './SolveDrawer.svelte'
  import FlowDiagram from './FlowDiagram.svelte'
  import Compare from './Compare.svelte'
  import CallDrawer from './CallDrawer.svelte'
  import Dashboard from './Dashboard.svelte'
import Issues from './Issues.svelte'
  import ExportDrawer from './ExportDrawer.svelte'
  import HistoryDrawer from './HistoryDrawer.svelte'
  import '../logs.css'

  let diagramOpen = $state(false)
  let openCall = $state<LogCall | null>(null)
  let openEvent = $state<LogEvent | null>(null)

  /** Splits a snippet around the searched text so the match reads in place. */
  const highlight = (text: string, query: string) => {
    const q = query.trim()
    if (!q) return [{ text, hit: false }]
    const lower = text.toLowerCase(), needle = q.toLowerCase()
    const parts: { text: string; hit: boolean }[] = []
    let at = 0
    for (let i = lower.indexOf(needle); i >= 0 && parts.length < 8; i = lower.indexOf(needle, at)) {
      if (i > at) parts.push({ text: text.slice(at, i), hit: false })
      parts.push({ text: text.slice(i, i + q.length), hit: true })
      at = i + q.length
    }
    if (at < text.length) parts.push({ text: text.slice(at), hit: false })
    return parts
  }
  const view = $derived(logs.view)
  const list = $derived(logs.scope === 'trace' ? (view?.traces ?? []) : logs.scope === 'span' ? (view?.spans ?? []) : (view?.flows ?? []))
  const flow = $derived(list[logs.selected])
  const grouping = $derived((view?.traces?.length ?? 0) > 0)

  const text = (f: LogFlow) => [f.id, f.code, f.thread, f.status, f.entryCode, f.traceId, ...(f.integrations ?? []).map((c) => [c.service, c.clientUrl, c.request].join(' '))].filter(Boolean).join(' ').toLowerCase()
  const shown = $derived.by(() => {
    const words = logs.query.toLowerCase().split(/\s+/).filter(Boolean)
    let rows = list.filter((f) => {
      if (logs.starred && !isMarked(f.scope ?? '', f.id)) return false
      if (logs.state !== 'all' && f.state !== logs.state) return false
      if (!words.length) return true
      const t = text(f)
      return words.every((w) => t.includes(w))
    })
    const by = (a: LogFlow, b: LogFlow) => (a.start ?? 0) - (b.start ?? 0)
    if (logs.sort === 'latest') rows = rows.sort((a, b) => by(b, a))
    else if (logs.sort === 'oldest') rows = rows.sort(by)
    else if (logs.sort === 'slowest') rows = rows.sort((a, b) => (b.duration ?? -1) - (a.duration ?? -1))
    else rows = rows.sort((a, b) => (a.duration ?? Number.MAX_SAFE_INTEGER) - (b.duration ?? Number.MAX_SAFE_INTEGER))
    return rows
  })

  const pageSize = 50
  const pages = $derived(Math.max(1, Math.ceil(shown.length / pageSize)))
  const visible = $derived(shown.slice(logs.page * pageSize, logs.page * pageSize + pageSize))
  const clock = (ms?: number) => (ms == null ? '—' : new Date(ms).toLocaleTimeString('en-GB'))
  const total = (ms?: number) => {
    if (ms == null) return '—'
    const rounded = Math.round(ms)
    if (rounded < 1000) return rounded + ' ms'
    const s = rounded / 1000
    return (Number.isInteger(s) ? s : Number(s.toFixed(1))) + ' s'
  }
  const stateOf = stateTone
  const copy = async (text: string, what: string) => {
    try { await navigator.clipboard.writeText(text); say(`${what} copied`) } catch { say('The clipboard refused the text', true) }
  }
  const open = async () => {
    await openLogs()
  }
  /** Opens the drawer on the call that logged this event, on that event's tab. */
  const openEventAt = (event: LogEvent) => {
    const call = flow?.integrations.find((c) => c.messages.some((m) => m === event || (m.kind === event.kind && m.code === event.code && m.time === event.time)))
      ?? { messages: [event], caller: event.caller, service: event.service, status: event.status, complete: true }
    openEvent = event
    openCall = call
  }
  /** Selects the flow a body match came from and opens the call that carried it. */
  const openBodyMatch = (hit: BodyMatch) => {
    logs.selected = hit.index
    logs.panel = ''
    const target = (logs.scope === 'trace' ? view?.traces : logs.scope === 'span' ? view?.spans : view?.flows)?.[hit.index]
    const event = target?.events.find((e) => e.payload?.id === hit.payload)
    if (event) openEventAt(event)
  }
  const exportFlow = async () => {
    if (!flow) return
    openExport(await flowDoc(flow, view?.files ?? []))
  }
  const pick = (i: number) => { logs.selected = i; logs.panel = ''; if (logs.pane === 'details') { logs.steps = null; loadSteps() } }
  const failed = (call: LogCall) => call.status != null && call.status !== '' && call.status !== '200'
  const counts = $derived({
    all: list.length,
    error: list.filter((f) => f.state === 'error').length,
    partial: list.filter((f) => f.state === 'partial').length,
    success: list.filter((f) => f.state === 'success').length,
  })
  const slowest = $derived((flow?.integrations ?? []).filter((c) => c.duration != null).sort((a, b) => (b.duration ?? 0) - (a.duration ?? 0))[0] ?? { service: '—', duration: 0 })

</script>

<div class="fl">
  <header class="bar">
    <span class="brand"><span class="mark">F</span>Logs</span>
    <span class="product">Log explorer</span>
    {#if view}
      <button class="text-btn" title={view.files.join('\n')}>{view.files.length === 1 ? view.files[0] : `${view.files.length} files`}</button>
    {/if}
    <span style="flex:1"></span>
    <span class="local">Local analysis</span>
    {#if view}
      <button class="text-btn" aria-pressed={logs.dashboard} title="Response time dashboard" aria-label="Response time dashboard" onclick={() => { logs.dashboard = !logs.dashboard; logs.issues = false }}><Icon name="ChartNoAxesColumn" /><span>Dashboard</span></button>
      <button class="text-btn" aria-pressed={logs.issues} title="Every issue grouped by type" aria-label="Issues" onclick={() => { logs.issues = !logs.issues; logs.dashboard = false }}><Icon name="TriangleAlert" /><span>Issues</span></button>
      <button class="text-btn" title="Recent logs" aria-label="Log history" onclick={openHistory}><Icon name="History" /><span>History</span></button>
    {/if}
    <button class="primary" onclick={open}>Open logs</button>
  </header>

  {#if view && logs.alerts && logs.alerts.alerts.length}
    <div class="alert-bar" role="status">
      <Icon name="TriangleAlert" size={16} />
      <div class="alert-copy">
        <strong>{logs.alerts.alerts.length === 1 ? 'One alert' : `${logs.alerts.alerts.length} alerts`} against the baseline of {logs.alerts.baseline ? dateTime(logs.alerts.baseline.updatedAt) : 'this log'}</strong>
        <span class="alert-list">
          {#each logs.alerts.alerts as alert, i (alert.kind + (alert.code ?? ''))}
            {#if i}<span class="soft">·</span>{/if}
            <span class="alert-item">
              {#if alert.kind === 'status'}
                Non-200 code <code>{alert.code}</code> is new
              {:else}
                {alert.kind === 'average' ? 'Average' : alert.kind === 'p95' ? 'P95' : 'Slowest'} {took(alert.now)} over the {took(alert.was)} baseline
              {/if}
            </span>
          {/each}
        </span>
      </div>
      <span class="alert-limits soft">Limits {took(logs.alerts.thresholds.average)} avg · {took(logs.alerts.thresholds.p95)} P95 · {took(logs.alerts.thresholds.slowest)} slowest</span>
      <button class="text-btn" onclick={acceptBaseline} title="Make this log the new baseline">Set baseline to now</button>
    </div>
  {:else if view && logs.alerts?.first}
    <div class="alert-bar calm" role="status">
      <Icon name="CircleCheck" size={16} />
      <div class="alert-copy">
        <strong>Baseline saved from this log</strong>
        <span class="alert-list">Average {took(logs.alerts.baseline?.average ?? 0)} · P95 {took(logs.alerts.baseline?.p95 ?? 0)} · slowest {took(logs.alerts.baseline?.slowest ?? 0)} · {logs.alerts.baseline?.codes.length ? `non-200 codes ${logs.alerts.baseline?.codes.join(', ')}` : 'no non-200 codes'}</span>
      </div>
      <span class="alert-limits soft">Next open is compared with it</span>
      <button class="text-btn" onclick={resetAlerts} title="Forget the stored baseline">Clear baseline</button>
    </div>
  {/if}

  {#if !view}
    <div class="empty">
      <h1>Open a gateway log</h1>
      <p>Flowline reads JBoss and MCC logs, follows one request through every service it called, and keeps the original lines. Nothing leaves this computer.</p>
      <button class="primary" onclick={open}>Open logs</button>
    </div>
  {:else if logs.dashboard}
    <div class="body dashboard"><Dashboard /></div>
  {:else if logs.issues}
    <div class="body dashboard"><Issues /></div>
  {:else}
    <div class="body">
      <aside class="rail">
        <div class="rail-head">
          <div class="row">
            <h2>Flows</h2><span class="count">{shown.length}{shown.length !== list.length ? ` of ${list.length}` : ''}</span>
            <span style="flex:1"></span>
            <button class="select-btn" aria-pressed={logs.starred} title="Show only marked flows" aria-label="Show only marked flows" onclick={() => { logs.starred = !logs.starred; logs.page = 0 }}><Icon name="star" /></button>
            <label class="select-btn" title={logs.sort === 'latest' ? 'Newest first' : logs.sort === 'oldest' ? 'Oldest first' : logs.sort === 'slowest' ? 'Longest duration' : 'Shortest duration'}>
              <Icon name="row" />
              <select aria-label="Sort flows" bind:value={logs.sort}>
                <option value="latest">Newest first</option>
                <option value="oldest">Oldest first</option>
                <option value="slowest">Longest duration</option>
                <option value="fastest">Shortest duration</option>
              </select>
            </label>
          </div>
          {#if grouping}
            <div class="segments" role="group" aria-label="Group logs by">
              <button aria-pressed={logs.scope === 'thread'} onclick={() => { logs.scope = 'thread'; logs.selected = 0 }}>Thread</button>
              <button aria-pressed={logs.scope === 'trace'} onclick={() => { logs.scope = 'trace'; logs.selected = 0 }}>Trace ID</button>
              <button aria-pressed={logs.scope === 'span'} onclick={() => { logs.scope = 'span'; logs.selected = 0 }}>Span ID</button>
            </div>
          {/if}
          <label class="search"><input type="search" placeholder="Search flows, UID, service, body…" aria-label="Search flows" bind:value={logs.query} oninput={() => { logs.page = 0; searchBodies() }} /><kbd>/</kbd></label>
          <div class="filters">
            {#each [['all', 'All'], ['error', 'Failed'], ['partial', 'Partial'], ['success', 'Complete']] as [id, name] (id)}
              <button aria-pressed={logs.state === id} onclick={() => { logs.state = id; logs.page = 0 }}>{name}<span class="count">{(counts as any)[id] ?? 0}</span></button>
            {/each}
          </div>
        </div>
        {#if logs.query.trim() && logs.bodyMatches.length}
          <div class="body-hits">
            <div class="body-hits-head"><Icon name="FileSearch" size={14} /><strong>{logs.bodyMatches.length}</strong><span class="soft">{logs.bodyMatches.length === 1 ? 'flow' : 'flows'} with the text inside a body</span></div>
            {#each logs.bodyMatches.slice(0, 20) as hit (hit.index + ':' + hit.payload)}
              <button class="body-hit" title="Open this body" onclick={() => openBodyMatch(hit)}>
                <span class="body-hit-top">
                  <span class="pill {hit.where === 'response' ? 'ok' : ''}">{hit.where}</span>
                  <span class="body-hit-code cut">{hit.label || hit.code}</span>
                  <span class="soft mono">line {hit.line}{hit.count > 1 ? ` · ${hit.count} lines` : ''}</span>
                </span>
                <span class="body-hit-text mono">{#each highlight(hit.snippet, logs.bodyQuery) as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}</span>
              </button>
            {/each}
            {#if logs.bodyMatches.length > 20}
              <span class="soft body-hits-more">Showing the newest 20 of {logs.bodyMatches.length}.</span>
            {/if}
          </div>
        {/if}
        <div class="list">
          {#each visible as f, i (f.scope + f.id + i)}
            <div class="flowrow" class:on={list[logs.selected] === f}>
            <button class="flow" aria-current={list[logs.selected] === f} onclick={() => pick(list.indexOf(f))}>
              <span class="state-icon {f.state}"><Icon name={f.state === 'error' ? 'alert' : f.state === 'partial' ? 'half' : 'check'} /></span>
              <span style="min-width:0">
                <span class="code cut">{f.code || f.id}</span>
                <span class="meta"><span class="cut">{f.threads?.length ? `${f.threads.length} threads` : f.thread || '—'}</span>{#if f.entryCode}<span>·</span><span class="cut">{f.entryCode}</span>{/if}<span>·</span><span>{clock(f.start)}</span></span>
              </span>
              <span class="when">{took(f.duration)}</span>
            </button>
            <button class="star" title={isMarked(f.scope ?? '', f.id) ? 'Remove the mark' : 'Mark this flow'} aria-label={isMarked(f.scope ?? '', f.id) ? 'Remove the mark' : 'Mark this flow'} aria-pressed={isMarked(f.scope ?? '', f.id)} onclick={() => toggleBookmark(f.scope ?? '', f.id)}>{isMarked(f.scope ?? '', f.id) ? '★' : '☆'}</button>
            </div>
          {:else}
            <p class="empty">{list.length ? 'No flow matches.' : 'No request was recognized in these files.'}</p>
          {/each}
        </div>
        {#if pages > 1}
          <div class="pager"><button class="text-btn" disabled={logs.page === 0} onclick={() => (logs.page = Math.max(0, logs.page - 1))}>Previous</button><span class="soft">{logs.page + 1} of {pages}</span><button class="text-btn" disabled={logs.page >= pages - 1} onclick={() => (logs.page = Math.min(pages - 1, logs.page + 1))}>Next</button></div>
        {/if}
      </aside>

      <section class="detail">
        {#if (view.notes ?? []).length}
          {#each view.notes as note (note)}<p class="note">{note}</p>{/each}
        {/if}
        {#if flow}
          <div class="head">
            <div class="title">
              <h1>{flow.code || flow.id}</h1>
              <span class="pill {stateOf(flow)}">{stateName(flow)}</span>
              {#if flow.status}<span class="status-code {flow.status === '200' ? 'ok' : 'bad'}">{flow.status}</span>{/if}
            </div>
            <div class="flow-actions">
              <button class="text-btn" title="Export this flow as a page or as text" onclick={exportFlow}><Icon name="FileDown" size={15} />Export</button>
              <button class="compare-trigger" title="Compare two flows" onclick={() => openCompare()}><Icon name="switch" size={15} />Compare</button>
              <button class="chat-trigger" title="Ask Cursor about this flow" aria-pressed={logChat.open} onclick={() => openLogChat()}><Icon name="Sparkles" size={15} />Ask Cursor</button>
              <button class="icon-btn bookmark" aria-pressed={isMarked(logs.scope, flow.id)} title="Bookmark this flow" aria-label="Bookmark this flow" onclick={() => toggleBookmark(logs.scope, flow.id)}><Icon name="Bookmark" /></button>
              <div class="nav-buttons">
                <button class="icon-btn" title="Previous flow" aria-label="Previous flow" disabled={logs.selected <= 0} onclick={() => pick(logs.selected - 1)}><Icon name="ChevronUp" /></button>
                <button class="icon-btn" title="Next flow" aria-label="Next flow" disabled={logs.selected >= list.length - 1} onclick={() => pick(logs.selected + 1)}><Icon name="ChevronDown" /></button>
              </div>
            </div>
            <div class="meta">
              <span>{took(flow.duration)}</span>
              <span class="meta-id"><code>{flow.id}</code><button class="icon-btn" title="Copy the request id" aria-label="Copy the request id" onclick={() => copy(flow.id, 'Id')}><Icon name="Copy" /></button><button class="raw-toggle" role="switch" aria-checked={logs.panel === 'raw'} title={flow.scope ? `Show the original lines for this ${flow.scope}` : 'Show the original log lines for this request'} onclick={() => (logs.panel === 'raw' ? (logs.panel = '') : showRaw('raw'))}><span class="switch-track"></span>Raw log</button></span>
              {#if flow.thread}<span>thread {flow.thread}</span>{/if}
              {#if flow.traceId}<span>trace {flow.traceId.slice(0, 12)}…</span>{/if}
            </div>
          </div>

          {#if logs.panel === 'raw'}
            <section class="card raw-card">
              <header>
                <h2>Original log</h2>
                <span class="count">{flow.id}</span>
                <span style="flex:1"></span>
                <button class="text-btn" aria-pressed={logs.formatted} onclick={() => formatRaw()}>{logs.formatted ? 'Unformatted' : 'Format'}</button>
                <button class="text-btn" onclick={() => copy(logs.raw, 'Log')}>Copy</button>
                <button class="text-btn" onclick={() => (logs.panel = '')}>Return to flow</button>
              </header>
              {#if logs.raw}<pre class="code-pane">{logs.raw}</pre>{:else}<p class="empty">Reading the original lines…</p>{/if}
            </section>
          {:else}
          <section class="card diagram">
            <header>
              <h2>Flow diagram</h2>
              <span style="flex:1"></span>
              <div class="segments" role="tablist">
                <button role="tab" aria-pressed={logs.pane === 'graph'} onclick={() => showPane('graph')}>Graph</button>
                <button role="tab" aria-pressed={logs.pane === 'timeline'} onclick={() => showPane('timeline')}>Timeline</button>
                <button role="tab" aria-pressed={logs.pane === 'details'} onclick={() => showPane('details')}>Flow details</button>
              </div>
              <button class="icon" title="Expand the diagram" aria-label="Expand the diagram" onclick={() => (diagramOpen = true)}><Icon name="expand" /></button>
            </header>
            {#if logs.pane === 'graph'}
              <FlowDiagram {flow} onpick={(call) => (openCall = call)} />
            {:else if logs.pane === 'timeline'}
              {@const start = flow.start ?? 0}
              {@const span = Math.max(flow.duration ?? 0, 1)}
              <div class="timeline">
                {#each flow.integrations as call, i (i)}
                  {@const first = call.messages[0]?.time ?? start}
                  {@const offset = Math.max(0, first - start)}
                  <div class="lane clickable" role="button" tabindex="0" title="Open the request and the response of this call" onclick={() => (openCall = call)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openCall = call } }}>
                    <span class="timing-name"><strong class="cut">{call.service ?? '—'}</strong><span class="soft cut">{call.messages[0]?.code ?? call.caller ?? ''}</span></span>
                    <span class="track"><span class="bar {failed(call) ? 'error' : call.complete ? 'success' : 'partial'}" style="left: {Math.min(99, (offset / span) * 100)}%; width: {Math.min(100, Math.max(0.8, ((call.duration ?? 0) / span) * 100))}%" title="+{took(offset)} · {took(call.duration)}"></span></span>
                    <span class="num">{took(call.duration)}</span>
                  </div>
                {/each}
                {#if (flow.integrations ?? []).length}
                  <div class="slowest"><span>Longest downstream call</span><strong>{slowest.service ?? '—'} · {took(slowest.duration)}</strong></div>
                {/if}
              </div>
            {:else}
              {#if logs.steps}
                {#each logs.steps as step, i (i)}
                  <details class="step" open={i === 0}>
                    <summary><span class="dot {(step.issues?.length ?? 0) ? 'error' : 'success'}"></span><span class="service cut">{step.name || 'unknown class'}</span>{#if step.activity}<span class="pill warn">{step.activity}</span>{/if}<span class="soft cut">{step.methods?.join(', ') ?? ''}</span><span class="num">{step.input.length} in · {step.output.length} out{step.config.length ? ` · ${step.config.length} config` : ''}</span></summary>
                    {#each ([['Input', step.input], ['Output', step.output], ['Config', step.config]] as [string, TraceValue[]][]) as [title, values] (title)}
                      {#if values.length}
                        <div class="group"><h3>{title}</h3>
                          {#each values as value, k (k)}
                            <div class="rowline"><span></span><span class="service cut">{value.name || value.label || title}</span><span class="soft cut mono">{value.raw.slice(0, 90)}</span><span class="num">{value.format ?? ''}</span><span class="pill mono">line {value.line}</span></div>
                          {/each}
                        </div>
                      {/if}
                    {/each}
                    {#if step.issues?.length}<div class="group"><h3>Issues</h3>{#each step.issues as issue, k (k)}<div class="rowline"><span class="dot error"></span><span class="service cut">{issue.code ?? 'Exception'}</span><span class="soft cut">{issue.statusMessage ?? ''}</span><span class="num">{issue.status ?? ''}</span><span></span></div>{/each}</div>{/if}
                  </details>
                {:else}
                  <p class="empty">No class was read for this request.</p>
                {/each}
              {:else}
                <p class="empty">Reading the classes…</p>
              {/if}
            {/if}
          </section>

          {#if diagramOpen}
            <div class="expanded" role="dialog" aria-label="Flow diagram" onclick={(e) => { if (e.target === e.currentTarget) diagramOpen = false }}>
              <section class="card">
                <header><h2>Flow diagram</h2><span style="flex:1"></span><button class="text-btn" onclick={() => (diagramOpen = false)}>Close</button></header>
                <FlowDiagram {flow} onpick={(call) => (openCall = call)} />
              </section>
            </div>
          {/if}



          <section class="card records">
            <div class="tabs" role="tablist">
              <button role="tab" aria-pressed={logs.records === 'calls'} onclick={() => (logs.records = 'calls')}>Calls <span class="count">{(flow.integrations ?? []).length}</span></button>
              <button role="tab" aria-pressed={logs.records === 'issues'} onclick={() => (logs.records = 'issues')}>Issues <span class="count" class:error={(flow.issues ?? []).length}>{(flow.issues ?? []).length}</span></button>
              <button role="tab" aria-pressed={logs.records === 'events'} onclick={() => (logs.records = 'events')}>Events <span class="count">{(flow.events ?? []).length}</span></button>
              <span style="flex:1"></span>
            </div>
            {#if logs.records === 'calls'}
              <div class="rows">
                <div class="rowline head"><span></span><span>Call</span><span>Request</span><span>Time</span><span>Status</span></div>
                {#each flow.integrations as call, i (i)}
                  <div class="rowline clickable" role="button" tabindex="0" title="Open the request and the response of this call" onclick={() => (openCall = call)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openCall = call } }}>
                    <span class="dot {call.complete ? (failed(call) ? 'error' : 'success') : 'partial'}"></span>
                    <span class="service cut">{call.caller ?? '—'} <span class="arrow">→</span> {call.service ?? '—'}</span>
                    <span class="soft cut mono">{call.request ?? 'no request id'}</span>
                    <span class="num">{took(call.duration)}</span>
                    <span class="status-code {call.status == null ? '' : failed(call) ? 'bad' : 'ok'}">{call.status ?? 'no status'}</span>
                  </div>
                {:else}
                  <p class="empty">No call was recorded for this request.</p>
                {/each}
              </div>
            {:else if logs.records === 'issues'}
              <div class="rows">
                <div class="rowline head"><span></span><span>Issue</span><span>Message</span><span>Status</span><span></span></div>
                {#each flow.issues as issue, i (i)}
                  <div class="rowline">
                    <span class="dot error"></span>
                    <span class="service cut">{issue.code ?? 'Exception'}</span>
                    <span class="soft cut">{issue.statusMessage ?? issue.site ?? issue.service ?? ''}{issue.request ? ` · ${issue.request}` : ''}</span>
                    <span>{#if issue.status ?? issue.http}<span class="status-code bad">{issue.status ?? issue.http}</span>{/if}</span>
                    <span><button class="text-btn solve-issue" title="Solve with Cursor" onclick={() => openSolve(issue.code ?? 'Exception')}><Icon name="WandSparkles" size={15} />Solve with Cursor</button></span>
                  </div>
                {:else}
                  <p class="empty">Nothing was logged as an issue in this request.</p>
                {/each}
              </div>
            {:else if logs.records === 'events'}
              <div class="rows">
                <div class="rowline head"><span></span><span>Event</span><span>Detail</span><span>Time</span><span>Payload</span></div>
                {#each flow.events as event, i (i)}
                  <div class="rowline">
                    <span class="dot {event.kind === 'exception' ? 'error' : event.kind === 'response' ? 'success' : 'partial'}"></span>
                    <span class="service cut">{event.kind}{event.code ? ` · ${event.code}` : ''}{event.name ? ` · ${event.name}` : ''}</span>
                    <span class="soft cut mono">{event.request ?? event.thread ?? ''}{event.value ? ` = ${event.value}` : ''}</span>
                    <span class="num">{event.time != null ? clock(event.time) : '—'}</span>
                    {#if event.payload}<button class="text-btn" onclick={() => openEventAt(event)}>{event.payload.format}</button>{:else}<span class="soft">{event.status ?? ''}</span>{/if}
                  </div>
                {/each}
              </div>
            {:else}
              <p class="empty">Nothing was logged in this view.</p>
            {/if}
          </section>
          {/if}
        {:else}
          <div class="empty"><h1>Pick a flow</h1><p>Choose a request on the left to see its calls, issues and original lines.</p></div>
        {/if}

        {#if logs.compareOpen && flow}
          <Compare />
        {/if}
        {#if solve.open}
          <SolveDrawer onclose={() => (solve.open = false)} />
        {/if}
        {#if logChat.open && flow}
          <LogChatDrawer {flow} onclose={() => (logChat.open = false)} />
        {/if}
        {#if openCall && flow}
          <CallDrawer {flow} call={openCall} initial={openEvent ?? undefined} onclose={() => { openCall = null; openEvent = null }} />
        {/if}
      </section>
    </div>
  {/if}

  {#if logs.history}
    <HistoryDrawer />
  {/if}
  {#if logs.exporting}
    <ExportDrawer doc={logs.exporting} onclose={() => openExport(null)} />
  {/if}
</div>

<style>
  select { border: 1px solid var(--fl-line); background: var(--fl-surface); color: inherit; border-radius: 7px; padding: 3px 6px; font: inherit; font-size: 12px; }
  .history { position: relative; }
  .history summary { list-style: none; padding: 5px 9px; border-radius: 7px; color: var(--fl-secondary); font-size: 13px; cursor: pointer; }
  .history summary::-webkit-details-marker { display: none; }
  .history[open] summary { background: var(--fl-hover); }
  .menu { position: absolute; right: 0; top: 34px; z-index: 30; width: 340px; background: var(--fl-surface); border: 1px solid var(--fl-line); border-radius: 10px; box-shadow: 0 8px 28px rgb(10 20 40 / 18%); padding: 6px; display: flex; flex-direction: column; gap: 2px; }
  .entry { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 8px; align-items: center; padding: 5px 6px; border-radius: 7px; }
  .entry:hover { background: var(--fl-hover); }
  .entry .link { color: var(--fl-ink); text-align: left; justify-content: flex-start; font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .entry .soft { color: var(--fl-faint); font-size: 11.5px; }
  .entry .x { color: var(--fl-faint); padding: 0 4px; font-size: 15px; }
  .entry .x:hover { color: var(--fl-red); }
  .menu .clear { color: var(--fl-muted); font-size: 12px; padding: 6px; justify-content: flex-start; }
  .menu p { padding: 8px; }
  .trend { display: flex; align-items: flex-end; gap: 2px; height: 120px; padding: 12px; }
  .trend .col { flex: 1; display: flex; align-items: flex-end; height: 100%; }
  .trend .col span { display: block; width: 100%; background: var(--fl-accent); border-radius: 3px 3px 0 0; min-height: 2px; opacity: .8; }
  .trend .col:hover span { opacity: 1; }
  .chat .summary { padding: 8px 12px; border-bottom: 1px solid var(--fl-divider); }
  .chat .summary summary { cursor: pointer; color: var(--fl-muted); font-size: 12.5px; }
  .chat textarea { width: 100%; border: 1px solid var(--fl-line); border-radius: 8px; padding: 7px 9px; font: inherit; color: inherit; background: var(--fl-surface); resize: vertical; margin-top: 6px; }
  .chat .turns { padding: 10px 12px; display: flex; flex-direction: column; gap: 6px; max-height: 260px; overflow: auto; }
  .chat .q { font-weight: 600; }
  .chat .a { color: var(--fl-secondary); white-space: pre-wrap; }
  .chat .compose { display: flex; gap: 8px; align-items: flex-end; padding: 8px 12px 12px; }
  .chat .compose textarea { flex: 1; margin: 0; }
  .solve .body { padding: 10px 12px; display: flex; flex-direction: column; gap: 8px; align-items: flex-start; }
  .solve .body .primary { width: auto; padding: 0 14px; }
  .solve .files { max-height: 200px; overflow: auto; display: flex; flex-direction: column; gap: 2px; font-family: var(--fl-mono); font-size: 12.5px; }
  .solve .files .pick { display: flex; flex-direction: row; align-items: center; justify-content: flex-start; gap: 7px; cursor: pointer; color: inherit; }
  .solve .row { display: flex; gap: 8px; }
  .solve .diff { padding: 10px 12px; border-top: 1px solid var(--fl-divider); }
  .solve .diff pre { max-height: 300px; overflow: auto; font-family: var(--fl-mono); font-size: 12px; background: var(--fl-sunken); border: 1px solid var(--fl-line); border-radius: 8px; padding: 8px; margin: 6px 0 0; white-space: pre-wrap; }
  .solve .file { font-family: var(--fl-mono); font-size: 12.5px; }
  .solve .field { display: flex; flex-direction: column; align-items: stretch; gap: 4px; font-size: 12.5px; color: var(--fl-muted); }
  .solve .field input { border: 1px solid var(--fl-line); border-radius: 8px; padding: 6px 8px; font: inherit; color: inherit; background: var(--fl-surface); }
  .solve .err { color: var(--fl-danger); padding: 0 12px 10px; }
  .solve .done { color: var(--fl-ok); padding: 0 12px 10px; }
  .flowrow { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; border-radius: 9px; }
  .flowrow:hover { background: var(--fl-hover); }
  .flowrow.on { background: var(--fl-selected); box-shadow: inset 2px 0 var(--fl-accent); }
  .flowrow .flow { border-radius: 9px 0 0 9px; }
  .flowrow .flow:hover, .flowrow .flow[aria-current='true'] { background: none; box-shadow: none; }
  .star { color: var(--fl-faint); font-size: 13px; padding: 4px 8px; }
  .rail-head .select-btn[aria-pressed='true'] { color: var(--fl-accent); background: var(--fl-accent-bg); }
  .star[aria-pressed='true'] { color: var(--fl-amber); }
  .pager { display: flex; align-items: center; justify-content: center; gap: 10px; padding: 8px; border-top: 1px solid var(--fl-divider); }
  .timeline { padding: 8px 10px; display: flex; flex-direction: column; }
  .lane { display: grid; grid-template-columns: 20% minmax(0, 1fr) 85px; gap: 16px; align-items: center; padding: 6px 10px; border-radius: 7px; text-align: right; }
  .lane:hover { background: var(--fl-subtle); }
  .timing-name { display: grid; text-align: left; font-size: 12px; min-width: 0; }
  .timing-name strong { font-weight: 560; }
  .timing-name .soft { font-size: 11.5px; }
  .track { position: relative; height: 18px; background: var(--fl-hover); border-radius: 5px; overflow: hidden; }
  .track .bar { position: absolute; top: 0; bottom: 0; border-radius: 5px; opacity: .8; min-width: 3px; background: var(--fl-accent); }
  .track .bar.success { background: var(--fl-green); } .track .bar.error { background: var(--fl-red); } .track .bar.partial { background: var(--fl-amber); }
  .slowest { display: flex; align-items: center; gap: 8px; padding: 12px 10px 5px; color: var(--fl-muted); font-size: 12px; }
  .slowest strong { color: var(--fl-accent); font-weight: 560; }
  .state-icon { width: 18px; height: 18px; display: grid; place-items: center; margin-top: 1px; color: var(--fl-green); }
  .state-icon svg { width: 18px; height: 18px; fill: var(--fl-green-bg); stroke-width: 2; }
  .state-icon.error { color: var(--fl-red); } .state-icon.error svg { fill: var(--fl-red-bg); }
  .state-icon.partial { color: var(--fl-amber); } .state-icon.partial svg { fill: var(--fl-amber-bg); }
  .step { border-bottom: 1px solid var(--fl-divider); } .step:last-child { border-bottom: 0; }
  .step summary { display: grid; grid-template-columns: 8px minmax(0, 1.3fr) auto minmax(0, 1fr) auto; gap: 10px; align-items: center; padding: 8px 12px; cursor: pointer; font-size: 12.5px; }
  .step summary::-webkit-details-marker { display: none; }
  .step[open] summary { background: var(--fl-subtle); }
  .group h3 { font-size: 11.5px; font-weight: 640; letter-spacing: .04em; text-transform: uppercase; color: var(--fl-faint); padding: 8px 12px 4px; }
  .cut { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .viewer header { padding: 8px 12px; border-bottom: 1px solid var(--fl-line); }
  .viewer header h2 { font-size: 12.5px; }
  .viewer .text-btn { color: var(--fl-muted); padding: 2px 8px; }
</style>
