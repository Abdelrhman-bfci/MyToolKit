<script lang="ts">
  // Flowline reports issues one flow at a time. This view gathers the same
  // evidence across every flow and groups it by type, so a reviewer can see
  // that one code fired forty times in twelve flows without opening twelve
  // flows. The table is Flowline's own: panel, panel-head, breakdown table.
  import Icon from './Icon.svelte'
  import { api } from '../lib/api'
  import type { IssueGroup, IssueReport } from '../lib/api'
  import { logs, showFlow } from '../lib/state.svelte'
  import { clock, dateTime, took } from '../lib/logfmt'

  let report = $state<IssueReport | null>(null)
  let failed = $state('')
  let term = $state('')
  let open = $state<string | null>(null)

  const scope = $derived(logs.scope === 'thread' ? '' : logs.scope)
  const view = $derived(logs.view)

  $effect(() => {
    // Reload whenever the open logs or the scope change.
    const v = view
    const s = scope
    if (!v) { report = null; return }
    let live = true
    api.LogIssues(s).then(
      (r) => { if (live) { report = r; failed = '' } },
      (e) => { if (live) failed = String(e?.message ?? e) },
    )
    return () => { live = false }
  })

  const groups = $derived(report?.groups ?? [])
  const matches = $derived.by(() => {
    const q = term.trim().toLowerCase()
    if (!q) return groups
    return groups.filter((g) => name(g).toLowerCase().includes(q) || (g.message ?? '').toLowerCase().includes(q))
  })
  const biggest = $derived(Math.max(1, ...groups.map((g) => g.flows)))

  /** How the flow screen would name this issue: code, status and the service that raised it. */
  function name(g: IssueGroup) {
    return [g.code, g.status, g.service].filter(Boolean).join(' · ') || g.kind || 'Issue'
  }
  const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`
  const openFlow = (index: number) => showFlow(index)
</script>

<div id="issues-view">
  <div class="dash-head">
    <div class="grow">
      <h1>Issues</h1>
      <p class="dash-note">Every issue in the open logs, grouped by type across all flows</p>
    </div>
    <button class="text-btn" onclick={() => (logs.issues = false)}><Icon name="ArrowLeft" />Back to flows</button>
  </div>

  {#if failed}
    <div class="empty"><Icon name="TriangleAlert" size={26} /><strong>Could not group the issues</strong><p>{failed}</p></div>
  {:else if !report}
    <div class="empty"><strong>Reading the issues…</strong></div>
  {:else if !groups.length}
    <div class="empty">
      <Icon name="CircleCheck" size={26} />
      <strong>No issues in these logs</strong>
      <p>{count(report.scanned, 'flow', 'flows')} read, none raised a warning, error or non-200 response.</p>
    </div>
  {:else}
    <div class="stat-row">
      <div class="stat panel rose">
        <div class="row"><span class="stat-label">Issues</span><div class="spacer"></div><div class="tile"><Icon name="TriangleAlert" /></div></div>
        <strong class="stat-value">{report.total}</strong>
        <span class="stat-sub">{count(groups.length, 'type', 'types')}</span>
      </div>
      <div class="stat panel violet">
        <div class="row"><span class="stat-label">Flows touched</span><div class="spacer"></div><div class="tile"><Icon name="Waypoints" /></div></div>
        <strong class="stat-value">{report.flows}</strong>
        <span class="stat-sub">of {report.scanned} read</span>
      </div>
      <div class="stat panel blue">
        <div class="row"><span class="stat-label">Most frequent</span><div class="spacer"></div><div class="tile"><Icon name="Repeat" /></div></div>
        <strong class="stat-value">{groups[0].count}</strong>
        <span class="stat-sub cut">{name(groups[0])}</span>
      </div>
      <div class="stat panel teal">
        <div class="row"><span class="stat-label">Widest spread</span><div class="spacer"></div><div class="tile"><Icon name="Network" /></div></div>
        <strong class="stat-value">{biggest}</strong>
        <span class="stat-sub">{biggest === 1 ? 'flow' : 'flows'}</span>
      </div>
    </div>

    <section class="panel dash-table">
      <header class="panel-head">
        <Icon name="ListFilter" />
        <h2>By issue type</h2>
        <span class="count">{matches.length}</span>
        <span class="spacer"></span>
        <label class="search-box"><Icon name="Search" size={15} /><input type="search" placeholder="Find an issue" aria-label="Find an issue" bind:value={term} /></label>
      </header>
      <div class="breakdown">
        {#if !matches.length}
          <div class="empty"><Icon name="SearchX" size={26} /><strong>No matching issues</strong><p>Change the search.</p></div>
        {:else}
          <table>
            <thead>
              <tr><th>Issue</th><th>Occurrences</th><th>Flows</th><th>First seen</th><th>Last seen</th><th>Spread</th></tr>
            </thead>
            <tbody>
              {#each matches as g (g.key)}
                <tr class="clickable" onclick={() => (open = open === g.key ? null : g.key)}>
                  <td>
                    <button class="link" onclick={(e) => { e.stopPropagation(); open = open === g.key ? null : g.key }}>{name(g)}</button>
                    {#if g.message}<span class="soft issue-message cut">{g.message}</span>{/if}
                  </td>
                  <td>{g.count}</td>
                  <td>{g.flows}</td>
                  <td class="soft">{g.first ? dateTime(g.first) : '—'}</td>
                  <td class="soft">{g.last ? dateTime(g.last) : '—'}</td>
                  <td>
                    <div class="row">
                      <div class="dash-track issue-track"><span class="dash-bar" style="width: {(100 * g.flows) / biggest}%"></span></div>
                      <Icon name={open === g.key ? 'ChevronDown' : 'ChevronRight'} size={14} />
                    </div>
                  </td>
                </tr>
                {#if open === g.key}
                  <tr class="issue-hits"><td colspan="6">
                    <div class="issue-list">
                      {#each g.hits as hit (hit.index + ':' + (hit.line ?? 0))}
                        <button class="issue-hit" onclick={() => openFlow(hit.index)}>
                          <span class="issue-hit-code">{hit.code || hit.id}</span>
                          <span class="soft mono cut">{hit.id}</span>
                          <span class="soft">{hit.start ? clock(hit.start) : '—'}</span>
                          <Icon name="ChevronRight" size={13} />
                        </button>
                      {/each}
                      {#if g.count > g.hits.length}
                        <span class="soft issue-more">Showing the newest {g.hits.length} of {g.count}.</span>
                      {/if}
                    </div>
                  </td></tr>
                {/if}
              {/each}
            </tbody>
          </table>
        {/if}
      </div>
      <div class="dash-foot"><Icon name="Info" size={15} />Grouped by kind, code, status and the service that raised it. Open a type to see the flows it touched; select a flow to read it.</div>
    </section>
  {/if}
</div>
