<script lang="ts">
  import { api, copyText, type Section } from '../lib/api'
  import { app, browse, ident, openObject, say, toSheet, type Tab } from '../lib/state.svelte'
  import Editor from './Editor.svelte'
  import DataView from './DataView.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  let { tab }: { tab: Tab } = $props()
  const o = tab.obj!, cid = tab.pid
  const table = /TABLE|VIEW/.test(o.kind)
  const code = /PROCEDURE|FUNCTION|PACKAGE|TRIGGER|TYPE/.test(o.kind)
  const VIEWS: [string, string][] = o.kind === 'VIEW' ? [['columns', 'Columns'], ['data', 'Data'], ['ddl', 'DDL'], ['used', 'Used by'], ['triggers', 'Triggers'], ['grants', 'Grants'], ['about', 'About']]
    : table ? [['columns', 'Columns'], ['data', 'Data'], ['constraints', 'Constraints'], ['indexes', 'Indexes'], ['partitions', 'Partitions'], ['referenced', 'Referenced by'], ['ddl', 'DDL'], ['triggers', 'Triggers'], ['used', 'Used by'], ['grants', 'Grants'], ['about', 'About']]
    : o.kind === 'INDEX' ? [['indexes', 'Index'], ['ddl', 'DDL'], ['about', 'About']]
    : code ? [['source', 'Source'], ['used', 'Used by'], ['ddl', 'DDL'], ['grants', 'Grants'], ['about', 'About']]
    : [['about', 'About'], ['ddl', 'DDL'], ['used', 'Used by'], ['grants', 'Grants']]
  const SHOWN = table && o.kind !== 'VIEW' ? 7 : VIEWS.length // the others are under More
  let rows_ = $state(tab.view === 'data') // the rows stay loaded once they were opened
  let view = $state(VIEWS[0][0]), q = $state(''), busy = $state(false), problem = $state('')
  let got = $state.raw<Record<string, Section>>({}), chosen = $state<string[]>([]), sort = $state<[number, number]>([-1, 1])
  const c = $derived(app.conns.find((c) => c.id === cid))
  const sec = $derived(got[view])
  const full = (c && c.user.toUpperCase() === o.owner ? '' : ident(o.owner) + '.') + ident(o.name)

  async function load(v: string, again = false) {
    if (view !== v) sort = [-1, 1]
    view = v; problem = ''
    if (v === 'data') { rows_ = true; return }
    if (got[v] && !again) return
    busy = true
    try { const s = await browse(cid, (k) => api.DBDetail(k, o.owner, o.kind, o.name, v)); if (s) got = { ...got, [v]: s }; else if (view === v) problem = 'Not connected' } catch (e: any) { if (view === v) problem = String(e?.message ?? e) }
    busy = false
  }
  if (tab.view !== 'data') load(view)
  $effect(() => { if (tab.view) { const v = tab.view; tab.view = ''; load(v) } })
  $effect(() => { if (tab.find) { q = tab.find; tab.find = ''; if (table) load('columns') } })
  const words = $derived(q.toLowerCase().split(/\s+/).filter(Boolean))
  const rows = $derived.by(() => {
    if (!sec) return []
    const r = sec.rows.map((cells, i) => ({ cells, link: sec.links?.[i] ?? null })).filter(({ cells }) => { const t = cells.join(' ').toLowerCase(); return words.every((w) => t.includes(w)) })
    const [k, d] = sort
    return k < 0 ? r : r.sort((a, b) => d * a.cells[k].localeCompare(b.cells[k], 'en', { numeric: true }))
  })
  const names = $derived((got.columns?.rows ?? []).map((r) => r[1]))
  const pick = $derived(names.filter((n) => chosen.includes(n)))
  const list = () => (pick.length ? pick : names).map(ident)
  async function need() { if (!got.columns) await load('columns'); return names.length > 0 }
  async function write(what: string) {
    if (!(await need())) return
    const l = list()
    const sql: Record<string, string> = {
      select: `select ${l.join(', ')}\nfrom ${full}`,
      insert: `insert into ${full} (${l.join(', ')})\nvalues (${l.map((n) => ':' + n.replace(/[^\p{L}\d_$#]/gu, '_')).join(', ')})`,
      update: `update ${full}\nset ${l.map((n) => `${n} = :${n.replace(/[^\p{L}\d_$#]/gu, '_')}`).join(',\n    ')}\nwhere `,
    }
    if (what === 'copy') { await copyText(l.join(', ')); say('Column names copied') } else toSheet(cid, sql[what], false)
  }
  const copyRows = async () => { await copyText([sec.columns, ...rows.map((r) => r.cells)].map((r) => r.map((v) => (/[\t\n"]/.test(v) ? '"' + v.replaceAll('"', '""') + '"' : v)).join('\t')).join('\r\n')); say('Copied') }
</script>

<div class="obj pane">
  {#if view !== 'data'}
  <header>
    <div class="grow"><h1 class="cut">{o.name}<button class="bare icon" title="Copy name" aria-label="Copy name" onclick={async () => { await copyText(full); say('Name copied') }}><Icon name="copy" /></button></h1><span class="soft">{o.kind.toLowerCase()} in {o.owner}, {c?.name}{#if o.comment}. {o.comment}{/if}</span></div>
    {#if table}<Menu label="Write SQL" text="Write SQL" items={[{ name: 'SELECT', go: () => write('select') }, { name: 'INSERT', go: () => write('insert') }, { name: 'UPDATE', go: () => write('update') }, { name: 'Copy column names', go: () => write('copy') }]} />
    {:else if o.kind === 'SEQUENCE'}<button onclick={async () => { await copyText(full + '.nextval'); say('Copied') }}>Copy .nextval</button>{/if}
    <Menu label="More" items={[...(table ? [{ name: 'Count rows', go: () => toSheet(cid, `select count(*) from ${full}`, true) }, { name: 'Open in a sheet', go: () => toSheet(cid, `select * from ${full}`, false) }] : []), { name: 'Read again', go: () => { got = {}; load(view, true) } }]} />
    {#if table}<button class="main" onclick={() => load('data')}><Icon name="table" />Show data</button>{/if}
  </header>
  {/if}
  <div class="views">{#each VIEWS as [k, n], i}{#if i < SHOWN || view === k}<button class="v" class:on={view === k} onclick={() => load(k)}>{n} {#if got[k]?.rows.length && k !== 'about'}<span class="soft">{got[k].rows.length}</span>{/if}</button>{/if}{/each}{#if VIEWS.length > SHOWN}<Menu label="More sections" text="More" items={VIEWS.slice(SHOWN).map(([k, n]) => ({ name: n, go: () => load(k) }))} />{/if}<span class="grow"></span>
    {#if view !== 'data' && sec && sec.text === undefined}{#if rows.length}<button class="bare icon" title="Copy this list" aria-label="Copy this list" onclick={copyRows}><Icon name="copy" /></button>{/if}<input type="search" aria-label="Filter" placeholder={view === 'columns' ? 'Find a column' : 'Filter this list'} bind:value={q} />{/if}</div>
  {#if rows_}<div class="pane data" hidden={view !== 'data'}><DataView {tab} {full} /></div>{/if}
  {#if view !== 'data'}
  {#if sec?.text}<div class="row tools"><span class="grow"></span><button class="bare" onclick={async () => { await copyText(sec.text!); say('Copied') }}>Copy</button><button class="bare" onclick={() => toSheet(cid, sec.text!, false)}>Put in a sheet</button></div>{/if}
  {#if problem}<div class="pad"><p class="bad" role="alert">{problem}</p><button onclick={() => load(view, true)}>Try again</button></div>
  {:else if !sec}<p class="soft pad">{busy ? 'Reading…' : ''}</p>
  {:else if sec.text}{#key view}<Editor value={sec.text} lang="sql" readonly label={view} />{/key}
  {:else}
    {#if sec.note}<p class="pad note">{sec.note}</p>{/if}
    {#if sec.rows.length}
      <div class="scroll"><table><thead><tr>{#if view === 'columns'}<th class="tick"></th>{/if}{#each sec.columns as h, i}<th aria-sort={sort[0] === i ? (sort[1] > 0 ? 'ascending' : 'descending') : 'none'}><button onclick={() => (sort = sort[0] === i ? (sort[1] > 0 ? [i, -1] : [-1, 1]) : [i, 1])}>{h}{sort[0] === i ? (sort[1] > 0 ? ' ▴' : ' ▾') : ''}</button></th>{/each}</tr></thead>
        <tbody>{#each rows as r}<tr>{#if view === 'columns'}<td class="tick"><input type="checkbox" aria-label="Choose {r.cells[1]}" value={r.cells[1]} bind:group={chosen} /></td>{/if}{#each r.cells as v, i}<td class:name={sec.columns[i] === 'Name'}>{#if r.link && ((view === 'constraints' && i === 3) || (view !== 'constraints' && i === 0))}<button class="link" onclick={() => openObject(cid, r.link!)}>{v}</button>{:else}{v}{/if}</td>{/each}</tr>{:else}<tr><td colspan="20" class="soft">Nothing matches the filter.</td></tr>{/each}</tbody></table></div>
    {:else if !sec.note}<p class="soft pad">There is nothing here.</p>{/if}
  {/if}
  {#if view === 'columns' && pick.length}<div class="row tools chosen"><b>{pick.length} column{pick.length > 1 ? 's' : ''} chosen</b><span class="grow"></span><button class="bare" onclick={() => (chosen = [])}>Clear</button><button class="bare" onclick={() => write('copy')}><Icon name="copy" />Copy names</button><button onclick={() => write('select')}>Write SELECT</button></div>{/if}
  {/if}
</div>

<style>
  .obj { flex: 1; } .data { flex: 1; } .data[hidden] { display: none; } header { display: flex; align-items: center; gap: 6px; padding: 10px 14px 8px; } h1 { margin: 0; display: flex; align-items: center; gap: 4px; font: 600 19px/1.25 var(--sign); user-select: text; }
  .tools { padding: 5px 12px; border-bottom: 1px solid var(--line); } .chosen { border: 0; border-top: 1px solid var(--line); } .pad { margin: 0; padding: 8px 14px; } .note { overflow-wrap: anywhere; }
  table { border-collapse: collapse; min-width: 100%; background: var(--raise); user-select: text; } th { position: sticky; top: 0; background: var(--paper); text-align: left; padding: 0; z-index: 1; box-shadow: inset 0 -1px var(--line); } th button { border: 0; background: none; font-weight: 600; color: var(--soft); width: 100%; justify-content: flex-start; border-radius: 0; padding: 6px 12px; }
  td { border-bottom: 1px solid var(--thin); padding: 5px 12px; vertical-align: top; max-width: 420px; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; } td.name { font-weight: 600; } .tick { width: 30px; } tr:hover td { background: var(--hover); } .link { white-space: normal; text-align: left; }
</style>
