<script lang="ts">
  // The rows of one table over the whole tab, with a session of its own.
  import { onDestroy, onMount } from 'svelte'
  import { api, type Change, type SqlResult, type Stmt } from '../lib/api'
  import { app, ask, closers, ident, login, runners, say, type Tab } from '../lib/state.svelte'
  import { took } from '../lib/format'
  import { understand, isSql } from '../lib/smart'
  import { ai, condition, isLive, loadSettings } from '../lib/ai.svelte'
  import SmartInput from './SmartInput.svelte'
  import Grid from './Grid.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  let { tab, full }: { tab: Tab; full: string } = $props()
  const c = $derived(app.conns.find((c) => c.id === tab.pid))
  let res = $state<SqlResult | null>(null), st: Stmt | null = null, no = $state(0)
  let grid = $state<any>(), busy = $state(''), open = $state(false), unsaved = $state(0), problem = $state('')
  let where = $state(''), used = $state(''), short = $state(''), sort = $state<{ name: string; down: boolean } | null>(null), look = $state('')
  let started = $state(0), now = $state(0), alive = true
  $effect(() => { tab.dirty = open || unsaved > 0 })

  async function work(what: string, f: () => Promise<void>) {
    if (busy) return
    busy = what; started = now = Date.now()
    try { await f() } catch (e: any) { say(String(e?.message ?? e), true) }
    busy = ''
  }
  function take(r: SqlResult) {
    open = r.open
    if (r.lost) { open = false; tab.live = false }
    if (r.error) { problem = r.error; return false }
    if (res?.more) api.CloseResult(tab.key, res.cursor)
    res = r; problem = ''
    return true
  }
  const load = (cond = used, by = sort, say_ = cond === used ? short : '') => {
    if (unsaved) { say('Save or discard the edited rows first', true); return }
    return work('load', async () => {
      if (!(await login(tab.key, tab.pid))) { problem = 'Not connected'; return }
      if (!alive) { api.CloseSheet(tab.key); return }
      tab.live = true
      // The closing bracket is on its own line, so a comment in the condition cannot swallow it.
      const sql = `select * from ${full}` + (cond.trim() ? `\nwhere (${cond.trim()}\n)` : '') + (by ? `\norder by ${ident(by.name)}${by.down ? ' desc' : ''}` : '')
      const sts = await api.PrepareSQL(tab.key, sql)
      if (sts.length !== 1 || sts[0].kind !== 'query') { problem = 'Write only a condition here, for example status = 1'; return }
      if (sts[0].binds.length) { problem = 'Write the value itself. Variables such as :id work only in a sheet.'; return }
      if (take(await api.RunSQL(tab.key, sts[0], []))) { st = sts[0]; used = cond; short = say_; sort = by; no++ }
    })
  }
  // Words are turned into a condition here, without AI. SQL is used as it is.
  const read = (t: string) => (!t.trim() || isSql(t) || !res ? null : understand(t, res.columns, res.rows))
  const meant = $derived(read(where))
  const unclear = $derived(!!res && !!where.trim() && !meant && !isSql(where))
  let chat = $state('')
  function apply() {
    if (chat) return
    if (meant) return load(meant.where, meant.sort ?? sort, meant.say ?? '')
    if (unclear && !/[=<>]|\b(like|between|in)\b/i.test(where)) { say(isLive(tab.pid) ? 'Some words were not understood. Try: status active created last 7 days' : 'Some words were not understood. Say it in other words, or choose Ask AI', true); return }
    return load(where)
  }
  async function askAI() {
    if (chat || !where.trim()) return
    const mine = (chat = `data-${Date.now()}`), words = where
    try {
      await loadSettings()
      if (!ai.hasKey) { ai.open = ai.settings = true; say('Enter your Cursor key first'); return }
      const s = await condition(mine, tab.pid, full, words)
      if (s && alive && where === words) { where = s; say('Check the condition, then press Enter') }
    } catch (e: any) { say(String(e?.message ?? e), true) } finally { chat = '' }
  }
  async function again() { if (st && take(await api.RunSQL(tab.key, st, []))) no++ }
  async function more() {
    const r = res
    if (!r) return
    try {
      const p = await api.FetchRows(tab.key, r.cursor, 500)
      const base = r.rows.length
      r.rows.push(...p.rows)
      if (p.rowIds) (r.rowIds ??= []).push(...p.rowIds)
      if (p.cut) (r.cut ??= []).push(...p.cut.map(([a, b]) => [a + base, b] as [number, number]))
      r.more = p.more
      if (p.error) say(p.error, true)
    } catch (e: any) { r.more = false; say(String(e?.message ?? e), true) }
  }
  const end = (commit: boolean) => {
    if (unsaved) { say('Save or discard the edited rows first', true); return }
    return work(commit ? 'commit' : 'roll back', async () => { open = await api.EndTransaction(tab.key, commit); say(commit ? 'Committed' : 'Rolled back'); if (!commit) await again() })
  }
  async function saveRows(ch: Change[]) {
    let ok = false
    await work('save', async () => { open = await api.ApplyEdits(tab.key, res!.owner!, res!.table!, ch); ok = true; await again(); say(`${ch.length} row${ch.length > 1 ? 's' : ''} saved. Commit to keep ${ch.length > 1 ? 'them' : 'it'}`) })
    return ok
  }
  const save = (f: string) => () => work('export', async () => { const m = await api.ExportSQL(tab.key, $state.snapshot(st!), [], f, res!.table ?? ''); if (m) say(m) })

  onMount(() => {
    load()
    runners.set(tab.key, { run: () => load(), end: (commit) => { if (open) end(commit) }, put: () => false })
    closers.set(tab.key, () => ask('Close this table', unsaved ? 'The edited rows were not saved, and uncommitted changes are rolled back.' : 'It has uncommitted changes. Closing rolls them back.', 'Close and roll back'))
    const t = window.setInterval(() => (now = Date.now()), 200)
    return () => clearInterval(t)
  })
  onDestroy(() => { alive = false; if (chat) api.StopAI(chat); runners.delete(tab.key); closers.delete(tab.key); api.CloseSheet(tab.key) })
</script>

<div class="bar">
  <form class="row grow" onsubmit={(e) => { e.preventDefault(); apply() }}>
    <SmartInput bind:value={where} cols={res?.columns ?? []} rows={res?.rows ?? []} disabled={unsaved > 0 || !!chat} {meant} {unclear} onai={isLive(tab.pid) ? undefined : askAI} />
    {#if chat}<span class="soft" role="status">Asking AI…</span><button type="button" class="bare" onclick={() => api.StopAI(chat)}>Stop</button>{/if}
    {#if used || where}<button type="button" class="bare" disabled={!!busy} onclick={() => { where = ''; if (used) load('') }}>Clear</button>{/if}
    <button disabled={!!busy} title="Enter">Apply</button>
  </form>
  <span class="sep"></span>
  <input class="look" type="search" aria-label="Find in the loaded rows" placeholder="Find in rows" title="Enter goes to the next match in the loaded rows" bind:value={look} onkeydown={(e) => e.key === 'Enter' && grid?.find(look)} />
  <button class="bare" disabled={!res} title="Find, show or hide columns" onclick={() => grid.columns()}><Icon name="cols" />Columns{#if res && grid?.hiddenCount()}<span class="soft">{res.columns.length - grid.hiddenCount()} of {res.columns.length}</span>{/if}</button>
  <button class="bare" disabled={!res} title="Shows the current row from top to bottom" onclick={() => grid.oneRow()}><Icon name="row" />Row view</button>
  {#if res?.table && !c?.readOnly}<span class="sep"></span><button class="bare icon" title="Add row" aria-label="Add row" onclick={() => grid.addRow()}><Icon name="plus" /></button><button class="bare icon" title="Delete row. It is only marked until you save" aria-label="Delete row" onclick={() => grid.removeRows()}><Icon name="bin" /></button>{/if}
  <span class="sep"></span>
  <button class="bare icon" disabled={!!busy} title="Read the rows again. F5" aria-label="Read the rows again" onclick={() => load()}><Icon name="redo" /></button>
  {#if res && st}<Menu label="Export" text="Export" items={[{ name: 'CSV', go: save('csv') }, { name: 'Excel', go: save('xlsx') }, { name: 'INSERT statements', go: save('sql') }]} />{/if}
</div>
{#if used && used !== where.trim() && short !== `"${where.trim()}" in any column`}<p class="soft shown">Rows where <button class="link mono cut" title="Edit this condition as SQL" onclick={() => (where = used)}>{short || used}</button></p>{/if}
{#if problem}<p class="bad" role="alert">{problem}</p>{/if}
{#if res}{#key no}<Grid bind:this={grid} session={tab.key} {res} {more} onsave={saveRows} ondirty={(n) => (unsaved = n)} {sort} onsort={(name) => load(used, sort?.name !== name ? { name, down: false } : sort.down ? null : { name, down: true })} />{/key}
{:else}<div class="grow"><p class="soft">{busy ? 'Reading the rows…' : ''}</p></div>{/if}
<div class="foot row">
  {#if busy}<span role="status">{busy === 'export' ? 'Exporting' : 'Working'}, {((now - started) / 1000).toFixed(0)} s</span><button class="bare" onclick={() => api.CancelSQL(tab.key)}>Stop</button>
  {:else if res}<span class="soft">{res.rows.length.toLocaleString('en-US')} row{res.rows.length === 1 ? '' : 's'}{res.more ? ', more below' : ''}, {took(res.ms)}</span>{/if}
  <span class="grow"></span>
  {#if unsaved}<span class="open"><b>{unsaved} row{unsaved > 1 ? 's' : ''} edited</b><button class="bare" onclick={() => grid.discard()}>Discard</button><button class="main" disabled={!!busy} onclick={() => grid.save()}>Save</button></span>
  {:else if open}<span class="open" role="status"><b>Uncommitted changes</b><button class="bare" disabled={!!busy} title="F12" onclick={() => end(false)}>Roll back</button><button class="main" disabled={!!busy} title="F11" onclick={() => end(true)}>Commit</button></span>{/if}
</div>

<style>
  .shown { display: flex; gap: 6px; padding: 4px 14px; font-size: 12px; border-bottom: 1px solid var(--thin); } .shown button { min-width: 0; font-size: 12px; }
  .look { width: 130px; } p { margin: 0; padding: 8px 14px; white-space: pre-wrap; } .foot { min-height: 34px; padding: 2px 6px 2px 14px; border-top: 1px solid var(--line); }
</style>
