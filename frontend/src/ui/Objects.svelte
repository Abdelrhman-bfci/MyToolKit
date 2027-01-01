<script lang="ts">
  import { api, type DbObject, type FoundColumn } from '../lib/api'
  import { app, browse, lists, openObject } from '../lib/state.svelte'
  import Icon from './Icon.svelte'
  let { cid }: { cid: string } = $props()
  const KINDS: [string, string][] = [['', 'Everything'], ['TABLE', 'Tables'], ['VIEW', 'Views'], ['SEQUENCE', 'Sequences'], ['INDEX', 'Indexes'], ['PACKAGE', 'Packages'], ['PROCEDURE', 'Procedures'], ['FUNCTION', 'Functions'], ['TRIGGER', 'Triggers'], ['SYNONYM', 'Synonyms'], ['MATERIALIZED VIEW', 'Materialized views'], ['TYPE', 'Types'], ['COLUMN', 'Columns']]
  let q = $state(''), kind = $state('TABLE'), by = $derived(kind === 'COLUMN' ? 'columns' : 'names')
  let schema = $state(''), mine = $state(''), schemas = $state<string[]>([]), all = $state(false)
  let list = $state.raw<DbObject[]>([]), cols = $state.raw<FoundColumn[]>([]), cut = $state(false)
  let phase = $state<'busy' | 'ready' | 'off'>('busy'), problem = $state('')
  const store = 'pins:' + cid
  let pins = $state<string[]>(JSON.parse(localStorage.getItem(store) ?? '[]'))
  const id = (o: DbObject) => o.owner + '|' + o.kind + '|' + o.name
  function pin(o: DbObject) { pins = pins.includes(id(o)) ? pins.filter((p) => p !== id(o)) : [...pins, id(o)]; localStorage.setItem(store, JSON.stringify(pins)) }

  let turn = 0
  async function load() {
    const t = ++turn
    problem = ''
    const text = q.trim()
    if (by === 'columns' ? text.length < 2 : all && text.length < 2) { cols = []; if (all) list = []; phase = 'ready'; return }
    phase = 'busy'
    try {
      if (by === 'columns') {
        const r = await browse(cid, (k) => api.DBFindColumns(k, all ? '' : schema, text))
        if (t !== turn) return
        if (!r) { phase = 'off'; return }
        cols = r
      } else {
        const r = await browse(cid, (k) => api.DBObjects(k, all ? '' : schema, all ? text : ''))
        if (t !== turn) return
        if (!r) { phase = 'off'; return }
        list = r.list; cut = r.cut; mine = r.schema
        if (!all && schema === mine) lists.set(cid, r.list)
      }
      phase = 'ready'
    } catch (e: any) { if (t === turn) { problem = String(e?.message ?? e); phase = 'ready' } }
  }
  async function start() {
    phase = 'busy'; problem = ''
    try {
      const s = await browse(cid, (k) => api.DBSchemas(k))
      if (!s) { phase = 'off'; return }
      schemas = s
      if (!schema) { const u = app.conns.find((c) => c.id === cid)?.user.toUpperCase() ?? ''; schema = s.includes(u) ? u : s[0] }
      await load()
    } catch (e: any) { problem = String(e?.message ?? e); phase = 'ready' }
  }
  start()
  let timer = 0
  const typed = () => { clearTimeout(timer); if (by === 'columns' || all) timer = window.setTimeout(load, 400) }

  // Every word must be there, so "user log" finds LOG_OF_USERS.
  const words = $derived(q.toLowerCase().split(/[\s%]+/).filter(Boolean))
  const hit = (o: DbObject) => { const t = (o.name + ' ' + (o.comment ?? '')).toLowerCase(); return words.every((w) => t.includes(w)) }
  const same = (o: DbObject) => !kind || o.kind === kind || o.kind === kind + ' BODY'
  const shown = $derived(list.filter((o) => same(o) && hit(o)).sort((a, b) => Number(pins.includes(id(b))) - Number(pins.includes(id(a)))))
  const iconOf = (k: string) => /TABLE|VIEW/.test(k) ? 'table' : /PROC|FUNC|PACK|TRIG|TYPE/.test(k) ? 'code' : 'list'
  const count = (n: string) => Number(n).toLocaleString('en-US')
  const active = $derived(app.tabs.find((t) => t.key === app.active)?.id)
</script>

<h3 class="cutline"><span class="cut">{app.conns.find((c) => c.id === cid)?.name}</span><button class="bare icon" title="Read the list again" aria-label="Refresh" onclick={load}><Icon name="redo" /></button></h3>
<div class="tools">
  <div class="row"><select class="grow" aria-label="Schema" value={all ? '*' : schema} onchange={(e) => { const v = e.currentTarget.value; all = v === '*'; if (!all) schema = v; load() }}>{#each schemas as s}<option>{s}</option>{/each}<option value="*">All schemas</option></select>
    <select class="grow" aria-label="Kind" bind:value={kind} onchange={(e) => { if (e.currentTarget.value === 'COLUMN' || cols.length || (all && !list.length)) { cols = []; setTimeout(load) } }}>{#each KINDS as [k, n]}<option value={k}>{n}{k === 'COLUMN' ? ' in all tables' : k && !all && list.length ? ` (${list.filter((o) => o.kind === k).length})` : ''}</option>{/each}</select></div>
  <div class="row"><input class="grow" type="search" aria-label="Find objects" placeholder={by === 'columns' ? 'Column name or comment' : 'Name or comment'} bind:value={q} oninput={typed} /></div>
</div>
<div class="scroll list" aria-busy={phase === 'busy'}>
  {#if problem}<p class="bad" role="alert">{problem}</p><button class="try" onclick={start}>Try again</button>
  {:else if phase === 'off'}<p class="soft">Not connected.</p><button class="try" onclick={start}>Connect</button>
  {:else if phase === 'busy' && !(by === 'names' ? list.length : cols.length)}<p class="soft">Reading…</p>
  {:else if by === 'columns'}
    {#each cols as c}<button class="obj" title="{c.owner}.{c.table}.{c.column}{c.comment ? '\n' + c.comment : ''}" onclick={() => openObject(cid, { owner: c.owner, kind: c.kind, name: c.table }, c.column)}><span class="cut grow"><b>{c.column}</b> <span class="soft">{all ? c.owner + '.' : ''}{c.table}</span></span><span class="soft small">{c.type}</span></button>
    {:else}<p class="soft">{q.trim().length < 2 ? 'Type at least 2 letters of a column name.' : 'No column matches.'}</p>{/each}
    {#if cols.length >= 500}<p class="soft">Only the first 500 are shown. Type more letters.</p>{/if}
  {:else}
    {#each shown.slice(0, 400) as o (id(o))}
      <div class="it" class:on={active === cid + '|' + id(o)}>
        <button class="face" title="{o.owner}.{o.name}{o.comment ? '\n' + o.comment : ''}" onclick={() => openObject(cid, o)}><Icon name={iconOf(o.kind)} /><span class="cut" class:bad={o.invalid}>{all && o.owner !== mine ? o.owner + '.' : ''}{o.name}{#if o.invalid} (invalid){/if}</span>{#if !kind}<small>{o.kind.toLowerCase()}</small>{:else if o.rows}<small title="Rows at the last statistics">{count(o.rows)}</small>{/if}</button>
        <span class="acts">{#if /TABLE|VIEW/.test(o.kind)}<button title="Show its rows" onclick={() => openObject(cid, o, '', 'data')}>Data</button>{/if}<button title={pins.includes(id(o)) ? 'Remove from the top' : 'Keep at the top'} onclick={() => pin(o)}>{pins.includes(id(o)) ? 'Unpin' : 'Pin'}</button></span>
        {#if pins.includes(id(o))}<i title="Pinned"></i>{/if}
      </div>
    {:else}<p class="soft">{all && q.trim().length < 2 ? 'Type at least 2 letters to search all schemas.' : 'Nothing matches.'}</p>{/each}
    {#if shown.length > 400 || cut}<p class="soft">{cut ? 'The list is not complete.' : `${shown.length - 400} more.`} Type to narrow it down.</p>{/if}
  {/if}
</div>

<style>
  .try { margin-left: 14px; }
  .tools { display: grid; grid-template-columns: minmax(0, 1fr); gap: 5px; padding: 6px 8px; } .tools .row { gap: 5px; } .list { padding: 0 0 12px; } p { margin: 6px 14px; white-space: pre-wrap; }
  .obj { display: flex; justify-content: flex-start; gap: 8px; width: calc(100% - 12px); margin: 0 6px; border: 0; background: none; text-align: left; border-radius: 3px; padding: 3px 7px; align-items: baseline; } .list > .obj:hover { background: var(--raise); } .small { font-size: 11.5px; font-variant-numeric: tabular-nums; }
  .it > i { position: absolute; left: 0; top: 6px; bottom: 6px; width: 3px; background: var(--act); }
</style>
