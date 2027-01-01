<script lang="ts">
  import type { CompareRow, LogFlow } from '../lib/api'
  import { api } from '../lib/api'
  import { closeCompare, loadComparison, logList, logs, setCompareSide, swapCompare, showRaw } from '../lib/state.svelte'
  import { diffLines, splitLines, type DiffRow } from '../lib/logdiff'
  import { clock, dateTime, shortService, stateName, stateTone, threadLabel, took } from '../lib/logfmt'
  import Icon from './Icon.svelte'

  let tab = $state<'calls' | 'events' | 'settings' | 'issues' | 'original'>('calls')
  let query = $state('')

  const rows = $derived(logList())
  const a = $derived<LogFlow | undefined>(rows[logs.compare])
  const b = $derived<LogFlow | undefined>(rows[logs.compareB])
  const groups: Record<string, CompareRow[]> = $derived({
    calls: logs.comparison?.calls ?? [],
    events: logs.comparison?.events ?? [],
    settings: logs.comparison?.settings ?? [],
    issues: logs.comparison?.issues ?? [],
  })
  const counts = $derived({
    calls: groups.calls.filter((r) => r.change !== 'Same').length,
    events: groups.events.filter((r) => r.change !== 'Same').length,
    settings: groups.settings.filter((r) => r.change !== 'Same').length,
    issues: groups.issues.filter((r) => r.change !== 'Same').length,
  })
  const total = $derived(counts.calls + counts.events + counts.settings + counts.issues)
  const shown = $derived((groups[tab] ?? []).filter((r) => !logs.changedOnly || r.change !== 'Same'))
  const delta = $derived(a && b && a.duration != null && b.duration != null ? (b.duration ?? 0) - (a.duration ?? 0) : null)
  let rowsA = $state<DiffRow[]>([])
  let originalState = $state<'idle' | 'reading' | 'ready' | 'failed'>('idle')
  let cursor = $state(-1)

  let pick = $state<{ A?: string; B?: string }>({})
  const sourceOf = (f?: LogFlow, side?: 'A' | 'B') =>
    (side && pick[side]) || f?.logRanges?.[0]?.source || logs.view?.files?.[0] || ''
  const sourcesOf = (f?: LogFlow) => f?.logRanges?.map((r) => r.source) ?? []
  const chooseSource = (side: 'A' | 'B', source: string) => {
    pick = { ...pick, [side]: source }
    void readOriginal()
  }
  const changedRows = $derived(rowsA.map((r, i) => ({ r, i })).filter(({ r }) => r.different))
  const shownOriginal = $derived(logs.changedOnly ? rowsA.filter((r) => r.different) : rowsA)

  /** Reads both original logs and lines them up, as Flowline's tab does. */
  const readOriginal = async () => {
    if (!a || !b) return
    originalState = 'reading'
    cursor = -1
    try {
      const scope = logs.scope === 'thread' ? '' : logs.scope
      const [left, right] = await Promise.all([
        api.LogRaw(logs.compare, scope, sourceOf(a, 'A')),
        api.LogRaw(logs.compareB, scope, sourceOf(b, 'B')),
      ])
      rowsA = diffLines(splitLines(left ?? ''), splitLines(right ?? ''))
      originalState = 'ready'
    } catch {
      rowsA = []
      originalState = 'failed'
    }
  }

  $effect(() => {
    if (tab === 'original') void readOriginal()
  })

  const jump = (step: number) => {
    const list = changedRows
    if (!list.length) return
    cursor = (cursor + step + list.length) % list.length
    const at = list[cursor].i
    const element = document.querySelectorAll<HTMLElement>('.original-row')[logs.changedOnly ? cursor : at]
    element?.classList.add('current')
    document.querySelectorAll<HTMLElement>('.original-row.current').forEach((el) => { if (el !== element) el.classList.remove('current') })
    element?.scrollIntoView({ block: 'center' })
  }

  const sides = $derived<{ side: 'A' | 'B'; f?: LogFlow }[]>([{ side: 'A', f: a }, { side: 'B', f: b }])
  const candidates = $derived.by(() => {
    const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
    const anchor = logs.picking === 'A' ? logs.compareB : logs.compare
    return rows
      .map((f, i) => ({ f, i }))
      .filter(({ f, i }) => i !== anchor && (!words.length || [f.id, f.code, f.thread, f.status, ...(f.threads ?? [])].filter(Boolean).join(' ').toLowerCase().includes(words[0])))
      .slice(0, 80)
  })

  const label = (side: any) => {
    if (!side) return '—'
    const parts = [side.caller ?? side.kind, side.service ?? side.code ?? side.name]
    return parts.filter(Boolean).join(' · ')
  }
  const value = (side: any) => {
    if (!side) return ''
    const bits = [side.code, side.status, side.duration != null ? took(side.duration) : side.value, side.offset != null ? '+' + took(side.offset) : '']
    return bits.filter((x) => x != null && x !== '').join(' · ')
  }
  const tone = (change: string) => (change === 'Changed' ? '' : change === 'Same' ? 'ok' : 'bad')
  const open = async (f: LogFlow, raw: boolean) => {
    closeCompare()
    logs.selected = rows.indexOf(f)
    if (raw) await showRaw('raw')
  }
  const set = async (side: 'A' | 'B', i: number) => setCompareSide(side, i)
</script>

<div class="compare-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) closeCompare() }}>
  <section class="compare-wrap" role="dialog" aria-modal="true" aria-label="Compare flows">
    <header class="compare-head">
      <span class="tile"><Icon name="switch" /></span>
      <h2>Compare flows</h2>
      <span style="flex:1"></span>
      <button class="text-btn" disabled={!!logs.picking} onclick={() => swapCompare()} title="Swap flows A and B">Swap</button>
      <button class="icon" aria-label="Close the comparison" onclick={() => closeCompare()}><Icon name="close" /></button>
    </header>

    <div class="compare-pair">
      {#each sides as { side, f }, i (side)}
        {#if i === 1}<button class="swap" title="Swap flows A and B" aria-label="Swap flows A and B" onclick={() => swapCompare()}><Icon name="switch" /></button>{/if}
        {#if f}
          <article class="compare-card {logs.picking === side ? 'picking' : ''}">
            <div class="row"><span class="side-tag">{side}</span><button class="compare-name" onclick={() => open(f, false)} title="Open this flow">{f.code || f.id}</button><span class="pill {stateTone(f)}">{stateName(f)}</span><span style="flex:1"></span><strong class="compare-time">{took(f.duration)}</strong><button class="text-btn" onclick={() => (logs.picking = side)}>Change</button></div>
            <div class="row"><Icon name="row" />{threadLabel(f) || 'Unknown thread'}<span>·</span>{dateTime(f.start)}</div>
            <div class="row"><span>Flow</span><code>{f.id}</code><span style="flex:1"></span><button class="text-btn" onclick={() => open(f, true)}>Raw log</button></div>
          </article>
        {:else}
          <article class="compare-card picking"><span class="side-tag">{side}</span><strong>Choose flow {side}</strong></article>
        {/if}
      {/each}
    </div>

    {#if logs.picking}
      <div class="compare-filters">
        <label class="search"><input type="search" placeholder="Search by UID, thread, message, trace or file…" aria-label="Search comparison flows" bind:value={query} /><kbd>/</kbd></label>
        <span class="soft">{candidates.length} available</span>
      </div>
      <div class="compare-options">
        {#each candidates as { f, i } (f.id + i)}
          <button class="compare-option" onclick={() => logs.picking && set(logs.picking as 'A' | 'B', i)}>
            <span class="opt-title"><strong>{f.code || f.id}</strong><span class="soft">{clock(f.start)}</span></span>
            <span class="soft cut">{threadLabel(f) || 'Unknown thread'}</span>
            <span class="soft cut mono">{f.id}</span>
            <span class="pill {stateTone(f)}">{stateName(f)}</span>
            <strong class="num">{took(f.duration)}</strong>
          </button>
        {:else}
          <p class="empty">No other flow matches.</p>
        {/each}
      </div>
    {:else}
      <div class="compare-summary">
        <Icon name="time" />
        <strong>{delta == null ? 'Duration unavailable' : delta === 0 ? 'Same duration' : `B is ${took(Math.abs(delta))} ${delta > 0 ? 'slower' : 'faster'}`}</strong>
        <span class="soft">· {a?.issues?.length ?? 0} → {b?.issues?.length ?? 0} issues</span>
        <span style="flex:1"></span>
        <select aria-label="What counts as a difference" value={logs.valuesOnly ? 'values' : 'all'} onchange={(e) => { logs.valuesOnly = (e.currentTarget as HTMLSelectElement).value === 'values'; loadComparison() }}>
          <option value="values">Values &amp; logic</option>
          <option value="all">All differences</option>
        </select>
        <label class="check"><input type="checkbox" bind:checked={logs.changedOnly} /> Differences only</label>
      </div>

      <div class="tabs compare-tabs" role="tablist">
        {#each [['calls', 'Calls'], ['events', 'Events'], ['settings', 'Configuration'], ['issues', 'Issues'], ['original', 'Original log']] as [id, name] (id)}
          <button role="tab" aria-pressed={tab === id} onclick={() => (tab = id as typeof tab)}>{name}{#if id !== 'original'} <span class="count">{(counts as any)[id]}</span>{:else if originalState === 'ready'} <span class="count">{changedRows.length}</span>{/if}</button>
        {/each}
        <span style="flex:1"></span>
        <span class="soft" style="align-self:center;padding-right:16px">{total} differences</span>
      </div>

      <div class="compare-results">
        {#if tab === 'original'}
          <div class="original-tools">
            <span class="soft">Ignoring timestamps, task IDs and correlation IDs</span>
            <span style="flex:1"></span>
            {#if originalState === 'ready'}
              <strong class="original-count">{changedRows.length} {changedRows.length === 1 ? 'difference' : 'differences'}</strong>
              <button class="icon-btn" title="Previous difference" aria-label="Previous difference" disabled={!changedRows.length} onclick={() => jump(-1)}><Icon name="ChevronUp" /></button>
              <button class="icon-btn" title="Next difference" aria-label="Next difference" disabled={!changedRows.length} onclick={() => jump(1)}><Icon name="ChevronDown" /></button>
            {/if}
          </div>
          <div class="original-files">
            {#each sides as s (s.side)}
              <div class="row">
                <span class="side-tag">{s.side}</span>
                <select
                  aria-label={'Source for flow ' + s.side}
                  value={sourceOf(s.f, s.side)}
                  disabled={sourcesOf(s.f).length <= 1}
                  onchange={(e) => chooseSource(s.side, (e.currentTarget as HTMLSelectElement).value)}>
                  {#each sourcesOf(s.f).length ? sourcesOf(s.f) : [sourceOf(s.f, s.side)] as source}
                    <option value={source}>{source}</option>
                  {/each}
                </select>
              </div>
            {/each}
          </div>
          <div class="original-lines">
            {#if originalState === 'reading'}
              <p class="empty">Reading both logs…</p>
            {:else if originalState === 'failed'}
              <p class="empty">Could not read both logs. Reopen the files and try again.</p>
            {:else if !shownOriginal.length}
              <p class="empty">{logs.changedOnly ? 'The two logs match line for line. Clear Differences only to see them.' : 'No lines were read.'}</p>
            {:else}
              {#each shownOriginal as row, i (i)}
                <div class="original-row{row.different ? ' different' : ''}">
                  {#each [row.a, row.b] as line, side}
                    {#if !line}
                      <span class="original-gap"></span>
                    {:else}
                      <span class="original-cell">
                        <span class="original-number" title={sourceOf(side ? b : a, side ? 'B' : 'A') + ':' + line.line}>{row.a && row.b ? '' : side ? '+ ' : '− '}{line.line}</span>
                        <code>{#if row.marks}{#each row.marks[side] as part}{#if part.changed}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}{:else}{line.text}{/if}</code>
                      </span>
                    {/if}
                  {/each}
                </div>
              {/each}
            {/if}
          </div>
        {:else if logs.comparison}
          <div class="rowline head"><span></span><span>A · {took(a?.duration)}</span><span>B · {took(b?.duration)}</span><span>Change</span><span></span></div>
          {#each shown as row, i (i)}
            <div class="rowline">
              <span class="dot {row.change === 'Changed' ? 'partial' : row.change === 'Same' ? 'success' : 'error'}"></span>
              <span class="service cut">{label(row.a) || '—'}</span>
              <span class="soft cut">{row.b ? label(row.b) : ''}</span>
              <span><span class="status-code {tone(row.change)}">{row.change}</span></span>
              <span class="soft cut mono">{value(row.a)}{row.b ? ` → ${value(row.b)}` : ''}</span>
            </div>
          {:else}
            <p class="empty">{logs.changedOnly ? 'No differences in this view. Clear Differences only to see every row.' : 'Nothing was recorded in this view.'}</p>
          {/each}
        {:else}
          <p class="empty">Reading the differences…</p>
        {/if}
      </div>
    {/if}
  </section>
</div>
