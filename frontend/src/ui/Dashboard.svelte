<script lang="ts">
  import Icon from './Icon.svelte'
  import { logs, showFlow, openLogs, openExport } from '../lib/state.svelte'
  import { dashboardDoc } from '../lib/export'
  import { clock, dateTime, took } from '../lib/logfmt'
  import type { LogRecord, LogRow } from '../lib/api'

  // Request performance, laid out the way Flowline lays it out: four stat
  // cards, the latency chart beside the slowest requests, then the breakdown
  // table with its own filter, sort and status bars.
  const view = $derived(logs.view)
  const rows = $derived((view?.metrics?.rows ?? []) as LogRow[])
  const totals = $derived((view?.metrics?.totals ?? {}) as Record<string, any>)
  const trend = $derived((view?.metrics?.trend ?? []) as any[])

  let column = $state('average')
  let ascending = $state(false)
  let failuresOnly = $state(false)
  let term = $state('')
  let metric = $state('average')
  let interval = $state(-1)

  const num = (value?: number) => (value ?? 0).toLocaleString()
  const known = () => totals.known ?? 0
  const errors = () => totals.errors ?? 0
  const share = () => (known() ? (100 * errors()) / known() : 0).toLocaleString(undefined, { maximumFractionDigits: 1 }) + '% of known statuses'
  const count = (n: number, one: string, many: string) => n.toLocaleString() + ' ' + (n === 1 ? one : many)

  /** Round the axis up to a readable step so the lines never touch the top. */
  function axisScale(maximum: number) {
    if (!Number.isFinite(maximum) || maximum <= 0) return { maximum: 1, ticks: [0, 1] }
    const rough = maximum / 5
    const magnitude = Math.pow(10, Math.floor(Math.log10(rough)))
    const normalized = rough / magnitude
    const step = Math.max(1, (normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10) * magnitude)
    const top = Math.ceil(maximum / step) * step
    const ticks: number[] = []
    for (let value = 0; value <= top + step / 2; value += step) ticks.push(Math.round(value))
    return { maximum: top, ticks }
  }

  const tick = (value: number) => {
    if (!Number.isFinite(value)) return ''
    if (value === 0) return '0'
    if (value < 1000) return Math.round(value) + ' ms'
    const seconds = value / 1000
    return (Number.isInteger(seconds) ? seconds : Number(seconds.toFixed(1))) + ' s'
  }

  const stamp = (ms: number, step: number) => {
    const date = new Date(ms)
    if (step >= 86400000) return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
    if (step >= 7200000) return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' }) + ' ' + clock(ms).slice(0, 5)
    return clock(ms).slice(0, step < 1000 ? 12 : step < 60000 ? 8 : 5)
  }

  const chart = $derived.by(() => {
    if (!trend.length) return null
    const scale = axisScale(Math.max(...trend.map((b) => Math.max(b.p95 ?? 0, b.average ?? 0))))
    const n = trend.length
    const x = (i: number) => (100 * (i + 0.5)) / n
    const y = (value: number) => 100 - (100 * value) / scale.maximum
    const runs: { i: number; j: number }[] = []
    let start = -1
    trend.forEach((b, i) => {
      if (!b.samples) {
        if (start >= 0) runs.push({ i: start, j: i - 1 })
        start = -1
        return
      }
      if (start < 0) start = i
    })
    if (start >= 0) runs.push({ i: start, j: n - 1 })
    const line = (run: { i: number; j: number }, key: 'average' | 'p95') => {
      let path = ''
      for (let i = run.i; i <= run.j; i++) path += (path ? ' L' : 'M') + x(i) + ' ' + y(trend[i][key] ?? 0)
      return path
    }
    const area = (run: { i: number; j: number }) => line(run, 'average') + ' V100 H' + x(run.i) + ' Z'
    const step = (trend[0].end ?? 0) - (trend[0].start ?? 0)
    const every = Math.max(1, Math.ceil(n / (step >= 7200000 || step < 1000 ? 4 : 6)))
    return { scale, x, y, runs, line, area, step, every, n }
  })

  let tip = $state(-1)

  const matches = $derived.by(() => {
    const q = term.toLowerCase().trim()
    return rows.filter((row) => row.key.includes(q) && (!failuresOnly || row.errors > 0))
  })

  const sorted = $derived.by(() =>
    [...matches].sort((a, b) => {
      const diff = column === 'label' ? a.label.localeCompare(b.label) : ((a as any)[column] ?? 0) - ((b as any)[column] ?? 0)
      return (ascending ? diff : -diff) || b.samples - a.samples
    }),
  )

  const ranked = $derived([...rows].sort((a, b) => ((b as any)[metric] ?? 0) - ((a as any)[metric] ?? 0) || b.samples - a.samples))
  const biggest = $derived(Math.max(...ranked.map((row) => (row as any)[metric] ?? 0), 1))

  const columns: [string, string][] = [
    ['label', 'Request code'],
    ['samples', 'Measured'],
    ['average', 'Average'],
    ['median', 'Median'],
    ['p95', 'P95'],
    ['slowest', 'Peak'],
    ['errors', 'Non-200'],
  ]

  const sortBy = (key: string) => {
    ascending = key === column ? !ascending : key === 'label'
    column = key
  }

  const recordsOf = (row: LogRow) => row.records ?? []
  const flowOf = (row: LogRow) => {
    const records = recordsOf(row)
    if (!records.length) return
    showFlow([...records].sort((a, b) => b.duration - a.duration)[0].index)
  }
  const pick = (record: LogRecord) => {
    interval = -1
    showFlow(record.index)
  }
  const bucket = $derived(interval >= 0 ? trend[interval] : null)
  const bucketRecords = $derived(((bucket?.records ?? []) as LogRecord[]).slice().sort((a, b) => b.duration - a.duration))
</script>

<div id="dashboard-view">
  <div class="dash-head">
    <div class="grow">
      <h1>Request performance</h1>
      <p class="dash-note">Inbound requests · First request to last response on the same request UID</p>
    </div>
    <button class="text-btn" onclick={() => view && openExport(dashboardDoc(view))}><Icon name="FileDown" />Export</button>
    <button class="text-btn" onclick={() => (logs.dashboard = false)}><Icon name="ArrowLeft" />Back to flows</button>
  </div>

  <div class="stat-row">
    <div class="stat panel blue">
      <div class="row"><span class="stat-label">Measured requests</span><div class="spacer"></div><div class="tile"><Icon name="Activity" /></div></div>
      <strong class="stat-value">{num(totals.measured)}</strong>
      <span class="stat-sub">{totals.unmeasured ? count(totals.unmeasured, 'missing timing', 'missing timings') : count(totals.groups ?? 0, 'request code', 'request codes')}</span>
    </div>
    <div class="stat panel violet">
      <div class="row"><span class="stat-label">Average latency</span><div class="spacer"></div><div class="tile"><Icon name="Timer" /></div></div>
      <strong class="stat-value">{took(totals.average)}</strong>
      <span class="stat-sub">Median {took(totals.median)}</span>
    </div>
    <div class="stat panel teal">
      <div class="row"><span class="stat-label">P95 latency</span><div class="spacer"></div><div class="tile"><Icon name="Gauge" /></div></div>
      <strong class="stat-value">{took(totals.p95)}</strong>
      <span class="stat-sub">Peak {took(totals.peak)}</span>
    </div>
    <div class="stat panel {errors() ? 'rose' : 'success'}">
      <div class="row"><span class="stat-label">Non-200 responses</span><div class="spacer"></div><div class="tile"><Icon name="CircleAlert" /></div></div>
      <strong class="stat-value">{known() ? num(errors()) : '—'}</strong>
      <span class="stat-sub">{share()}</span>
    </div>
  </div>

  {#if !rows.length}
    <div class="empty">
      <Icon name="Gauge" size={26} />
      <strong>No requests measured yet</strong>
      <p>Open a log with inbound request and response pairs to chart their latency.</p>
      <button class="primary" onclick={() => openLogs()}><Icon name="FolderOpen" />Open logs</button>
    </div>
  {:else}
    <div class="dash-charts">
      <section class="panel trend-panel">
        <header class="panel-head">
          <Icon name="ChartSpline" />
          <h2>Latency over time</h2>
          <span class="spacer"></span>
          <div class="row trend-legend"><span class="avg">Average</span><span class="p95">P95</span></div>
        </header>
        {#if !chart}
          <div class="empty"><Icon name="Clock" size={26} /><strong>No timestamps</strong><p>A request start time is needed to plot latency.</p></div>
        {:else}
          <div class="trend-body">
            <div class="trend-plot">
              {#each chart.scale.ticks as value (value)}
                <div class="trend-grid" style="bottom: {(100 * value) / chart.scale.maximum}%"><span>{tick(value)}</span></div>
              {/each}
              <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
                <defs>
                  <linearGradient id="latency-fill" x1="0" x2="0" y1="0" y2="1">
                    <stop offset="0" stop-color="var(--accent)" stop-opacity="0.22" />
                    <stop offset="1" stop-color="var(--accent)" stop-opacity="0.01" />
                  </linearGradient>
                </defs>
                {#each chart.runs as run, i (i)}
                  <path d={chart.area(run)} fill="url(#latency-fill)" />
                  <path d={chart.line(run, 'average')} class="average" vector-effect="non-scaling-stroke" fill="none" />
                  <path d={chart.line(run, 'p95')} class="p95" vector-effect="non-scaling-stroke" fill="none" />
                {/each}
              </svg>
              <div class="trend-tip" hidden={tip < 0} style="left: {tip >= 0 ? chart.x(tip) : 0}%; transform: translateX({tip >= 0 && chart.x(tip) > 65 ? '-100%' : tip >= 0 && chart.x(tip) < 35 ? '0' : '-50%'}); top: {tip >= 0 && (trend[tip].average ?? 0) > chart.scale.maximum / 2 ? '55%' : '7%'}">
                {#if tip >= 0}
                  <strong>{stamp(trend[tip].start, chart.step)} – {stamp(trend[tip].end, chart.step)}</strong>
                  <span>{count(trend[tip].samples, 'request', 'requests')}</span>
                  <span>Avg {took(trend[tip].average)} · P95 {took(trend[tip].p95)}</span>
                {/if}
              </div>
              {#each trend as b, i (i)}
                {#if b.samples}
                  <button
                    class="trend-point"
                    style="left: {(100 * i) / trend.length}%; width: {100 / trend.length}%"
                    aria-label="{stamp(b.start, chart.step)} – {stamp(b.end, chart.step)}, {count(b.samples, 'request', 'requests')}, Avg {took(b.average)} · P95 {took(b.p95)}. Inspect requests"
                    onclick={() => (interval = i)}
                    onmouseenter={() => (tip = i)}
                    onmouseleave={() => (tip = -1)}
                    onfocus={() => (tip = i)}
                    onblur={() => (tip = -1)}
                  >
                    <span class="p95" style="top: {chart.y(b.p95 ?? 0)}%"></span>
                    <span class="average" style="top: {chart.y(b.average ?? 0)}%"></span>
                  </button>
                {/if}
              {/each}
            </div>
            <div class="trend-axis">
              {#each trend as b, i (i)}
                {#if i % chart.every === 0}<span style="left: {chart.x(i)}%">{stamp(b.start, chart.step)}</span>{/if}
              {/each}
            </div>
          </div>
          <div class="dash-foot"><Icon name="MousePointerClick" size={15} />Select an interval to inspect individual requests.</div>
        {/if}
      </section>

      <section class="panel dash-panel">
        <header class="panel-head">
          <Icon name="ChartBar" />
          <h2>Slowest requests</h2>
          <span class="spacer"></span>
          <div class="segments">
            <button aria-pressed={metric === 'average'} onclick={() => (metric = 'average')}>Avg</button>
            <button aria-pressed={metric === 'p95'} onclick={() => (metric = 'p95')}>P95</button>
            <button aria-pressed={metric === 'slowest'} onclick={() => (metric = 'slowest')}>Peak</button>
          </div>
        </header>
        <div class="dash-rows">
          {#each ranked as row (row.key)}
            <button
              class="dash-row"
              title="{row.label} · {row.samples} measured · {row.errors} non-200{row.samples < 3 ? ' · Small sample' : ''} · Show matching flows"
              onclick={() => flowOf(row)}
            >
              <div class="dash-name">
                <strong>{row.label}</strong>
                <span class="count" class:few={row.samples < 3}>n={num(row.samples)}</span>
                <span class="spacer"></span>
                <span class="dash-value">{took((row as any)[metric])}</span>
              </div>
              <div class="dash-track"><span class="dash-bar" style="width: {(100 * ((row as any)[metric] ?? 0)) / biggest}%"></span></div>
            </button>
          {/each}
        </div>
      </section>
    </div>

    <section class="panel dash-table">
      <header class="panel-head">
        <Icon name="ListFilter" />
        <h2>Request breakdown</h2>
        <span class="count">{matches.length}</span>
        <span class="spacer"></span>
        <button class="text-btn dash-failed" aria-pressed={failuresOnly} onclick={() => (failuresOnly = !failuresOnly)}><Icon name="CircleAlert" />Non-200 only</button>
        <label class="search-box"><Icon name="Search" size={15} /><input type="search" placeholder="Find a request code" aria-label="Find a request code" bind:value={term} /></label>
      </header>
      <div class="breakdown">
        {#if !matches.length}
          <div class="empty"><Icon name="SearchX" size={26} /><strong>No matching requests</strong><p>Change the search or turn off the non-200 filter.</p></div>
        {:else}
          <table>
            <thead>
              <tr>
                {#each columns as [key, label] (key)}
                  <th aria-sort={key === column ? (ascending ? 'ascending' : 'descending') : undefined}>
                    <button onclick={() => sortBy(key)}>{label}<Icon name={key !== column ? 'ArrowUpDown' : ascending ? 'ArrowUp' : 'ArrowDown'} size={13} /></button>
                  </th>
                {/each}
                <th>Response status</th>
              </tr>
            </thead>
            <tbody>
              {#each sorted as row (row.key)}
                <tr class="clickable" onclick={() => flowOf(row)}>
                  <td><button class="link" onclick={() => flowOf(row)}>{row.label}</button></td>
                  <td>{num(row.samples)}</td>
                  <td>{took(row.average)}</td>
                  <td>{took(row.median)}</td>
                  <td>{took(row.p95)}</td>
                  <td>{took(row.slowest)}</td>
                  <td>{#if row.errors}<span class="status-code error">{row.errors}</span>{:else}{row.known ? '0' : '—'}{/if}</td>
                  <td>
                    <div class="row">
                      <div class="dash-outcomes" role="img" aria-label="{row.known - row.errors} successful · {row.errors} non-200 · {row.samples - row.known} unknown" title="{row.known - row.errors} successful · {row.errors} non-200 · {row.samples - row.known} unknown">
                        {#if row.known - row.errors > 0}<span class="success" style="width: {(100 * (row.known - row.errors)) / row.samples}%"></span>{/if}
                        {#if row.errors > 0}<span class="error" style="width: {(100 * row.errors) / row.samples}%"></span>{/if}
                        {#if row.samples - row.known > 0}<span class="unknown" style="width: {(100 * (row.samples - row.known)) / row.samples}%"></span>{/if}
                      </div>
                      <Icon name="ChevronRight" size={14} />
                    </div>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </div>
      <div class="dash-foot"><Icon name="Info" size={15} />P95 is the 95th percentile. Status bars show 200, non-200 and unknown responses. Select a code to see its measured flows.</div>
    </section>
  {/if}
</div>

{#if bucket}
  <div class="drawer-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) interval = -1 }}>
    <section class="drawer" role="dialog" aria-label="Requests by latency">
      <header class="drawer-head">
        <span class="tile violet"><Icon name="Activity" size={21} /></span>
        <div class="grow">
          <h2>Requests by latency</h2>
          <p class="soft">{dateTime(bucket.start)} · {bucket.samples} measured</p>
        </div>
        <button class="icon-btn" title="Close" aria-label="Close" onclick={() => (interval = -1)}><Icon name="X" /></button>
      </header>
      <div class="drawer-body">
        <table>
          <thead><tr><th>Time</th><th>Request</th><th>Latency</th><th>Status</th></tr></thead>
          <tbody>
            {#each bucketRecords as record, i (i)}
              <tr class="clickable" onclick={() => pick(record)}>
                <td><code>{clock(record.time)}</code></td>
                <td><button class="link" onclick={() => pick(record)}>{record.label}</button></td>
                <td>{took(record.duration)}</td>
                <td>{#if record.status}<span class="status-code {record.status === '200' ? 'success' : 'error'}">{record.status}</span>{:else}<span class="soft">—</span>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  </div>
{/if}
