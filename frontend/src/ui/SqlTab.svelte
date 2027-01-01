<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { api, type Bind, type Change, type Past, type SqlResult, type Stmt } from '../lib/api'
  import { app, ask, attempt, browse, closers, keep, login, openObject, readSheet, runners, saved, saveSheet, savers, say, type Saved, type Tab } from '../lib/state.svelte'
  import { askAbout, isLive } from '../lib/ai.svelte'
  import { took } from '../lib/format'
  import Editor from './Editor.svelte'
  import Grid from './Grid.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  let { tab }: { tab: Tab } = $props()

  interface Shown { st: Stmt; binds: Bind[]; res: SqlResult; name: string }
  interface Note { line: number; at: number; sql: string; full: string; text: string; bad: boolean; ms: number; output: string[]; notes: string[] }
  let c = $derived(app.conns.find((c) => c.id === tab.pid))
  const no = Number(tab.id.split('#')[1])
  let text = $state(''), ready = $state(false)
  let ed = $state<any>(), grid = $state<any>()
  let busy = $state(''), open = $state(false), unsaved = $state(0)
  let shown = $state<Shown[]>([]), log = $state<Note[]>([]), view = $state<number>(-1) // -1: messages
  let names = $state<Record<string, string[]>>({})
  let values = $state<{ binds: Bind[]; go: (ok: boolean) => void } | null>(null)
  const known: Record<string, Bind> = {}
  let past = $state<Past[] | null>(null), find = $state('')
  let queries = $state<Saved[] | null>(null), title = $state(''), look = $state('')
  const many = (n: number, more = false) => `${n.toLocaleString('en-US')} row${n === 1 && !more ? '' : 's'}`
  let split = $state(45), body = $state<HTMLDivElement>()
  let started = $state(0), now = $state(0)
  const doing = $derived(/\d/.test(busy) ? `Running ${busy}` : busy === 'export' ? 'Exporting' : 'Working')
  const cur = $derived(view >= 0 ? shown[view] : undefined)
  $effect(() => { tab.dirty = open || unsaved > 0 })

  onMount(() => {
    attempt(async () => { text = await readSheet(tab.pid, no); ready = true })
    savers.set(tab.key, keepText)
    runners.set(tab.key, { run, end: (commit) => { if (open) end(commit) }, put: (sql, go) => { if (!ready || !ed || busy) return false; attempt(() => add(sql, go)); return true }, current, selected: () => ed?.selection().text ?? '', replace: (old, t) => !!ed?.replace(old, t) })
    closers.set(tab.key, () => ask('Close this sheet', unsaved ? 'The edited rows were not saved, and uncommitted changes are rolled back.' : 'It has uncommitted changes. Closing rolls them back.', 'Close and roll back'))
    const t = window.setInterval(() => (now = Date.now()), 200)
    return () => clearInterval(t)
  })
  onDestroy(() => { clearTimeout(timer); if (ready) saveSheet(tab.pid, no, text).catch((e) => say('The sheet was not saved: ' + (e?.message ?? e), true)); runners.delete(tab.key); closers.delete(tab.key); api.CloseSheet(tab.key) })
  let timer = 0
  // The selection, or the statement the cursor is in.
  async function current() {
    const s = ed?.selection() as { from: number; text: string } | undefined
    if (!s) return ''
    if (s.text.trim()) return s.text.trim()
    const at = await api.StatementStarts(text), k = Math.max(0, at.findLastIndex((p) => p <= s.from))
    return text.slice(at[k] ?? 0, at[k + 1]).trim()
  }
  const keepText = async () => { clearTimeout(timer); if (ready) await saveSheet(tab.pid, no, text) }
  const typed = () => { clearTimeout(timer); timer = window.setTimeout(() => attempt(keepText), 700) }

  async function connect(): Promise<boolean> {
    if (!(await login(tab.key, tab.pid))) return false
    if (!tab.live) { tab.live = true; loadNames() }
    return true
  }
  async function describe(name: string) {
    if (!name) return
    await attempt(async () => { const o = await browse(tab.pid, (k) => api.DBResolve(k, name)); if (o) openObject(tab.pid, o) })
  }
  const loadNames = () => api.SQLNames(tab.key).then((n) => (names = n.tables), () => {})
  function lost() { tab.live = false; open = false }

  async function work(what: string, f: () => Promise<void>) {
    if (busy) return
    busy = what; started = now = Date.now()
    try { await f() } catch (e: any) { say(String(e?.message ?? e), true) }
    busy = ''
  }

  // Adds SQL after everything else, so it never lands inside a statement that is
  // still being written, and closes that statement when it has no end yet.
  async function add(sql: string, go: boolean) {
    if (go && unsaved) { say('Save or discard the edited rows first', true); return }
    const t = sql.trimEnd() + (/[;/]\s*$/.test(sql) ? '' : /^\s*(begin|declare)/i.test(sql) ? '\n/' : ';') + '\n'
    const old = text
    let gap = ''
    if (old.trim()) for (gap of [old.endsWith('\n') ? '\n' : '\n\n', '\n;\n\n', '\n/\n\n']) if ((await api.StatementStarts(old + gap + t)).includes((old + gap).length)) break
    if (text !== old) return add(sql, go) // typed meanwhile
    const at = ed.append(gap, t)
    if (go) await run(false, { from: at, to: at + t.length, text: t })
  }

  export function run(whole: boolean, only?: { from: number; to: number; text: string }) {
    if (unsaved) { say('Save or discard the edited rows first', true); return }
    const sel = only ?? ed?.selection() as { from: number; to: number; text: string }
    return work('run', async () => {
      if (!(await connect())) return
      const picked = sel.text.trim() !== '' && !whole
      const base = picked ? sel.from : 0
      let sts = await api.PrepareSQL(tab.key, picked ? sel.text : text)
      if (!whole && !picked) { // the statement the cursor is in, or the one just before it
        const k = sts.findLastIndex((s) => s.start <= sel.from)
        sts = sts.length ? [sts[Math.max(0, k)]] : []
      }
      if (!sts.length) { say('There is no SQL to run'); return }
      const risks = sts.flatMap((s) => [
        ...(s.risk && !c?.readOnly ? [`Line ${s.line}: ${s.risk}.`] : []),
        ...(s.letters && s.kind !== 'query' ? [`Line ${s.line}: this database cannot keep the letters ${[...s.letters].slice(0, 20).join(' ')} in VARCHAR2. They become ¿.`] : []),
        ...(s.kind === 'ddl' && open ? [`Line ${s.line}: ${s.verb} also commits your open changes.`] : []),
      ])
      if (risks.length && !(await ask('Run this?', risks.slice(0, 8).join('\n') + (risks.length > 8 ? `\nand ${risks.length - 8} more` : ''), 'Run'))) return
      const need = [...new Set(sts.flatMap((s) => s.binds))]
      let binds: Bind[] = []
      if (need.length) {
        binds = need.map((name) => ({ ...(known[name] ?? { name, type: 'text', value: '' }) }))
        const ok = await new Promise<boolean>((go) => (values = { binds, go }))
        binds = $state.snapshot(values!.binds)
        values = null
        if (!ok) return
        for (const b of binds) known[b.name] = b
      }
      for (const s of shown) if (s.res.more) api.CloseResult(tab.key, s.res.cursor)
      shown = []; log = []; view = -1
      let done = 0
      for (const s of sts) {
        if (s.kind === 'none') { done++; continue }
        if (sts.length > 1) busy = `${done + 1} of ${sts.length}`
        const r = await api.RunSQL(tab.key, s, binds.filter((b) => s.binds.includes(b.name)))
        done++
        open = r.open
        if (r.lost) lost()
        const err = r.error ?? ''
        if (!err && r.columns.length) {
          if (shown.length < 20) { shown.push({ st: s, binds, res: r, name: r.table || 'Result ' + (shown.length + 1) }); view = shown.length - 1 }
          else api.CloseResult(tab.key, r.cursor)
        }
        const what = s.kind === 'query' || s.kind === 'describe' ? many(r.rows.length, r.more) + (r.more ? ' so far' : '') : s.kind === 'change' ? `${many(r.affected)} ${{ INSERT: 'inserted', UPDATE: 'updated', DELETE: 'deleted' }[s.verb] ?? 'merged'}` : s.verb === 'COMMIT' ? 'Committed' : s.verb === 'ROLLBACK' ? 'Rolled back' : 'Done'
        const at = r.errorAt >= 0 ? base + s.start + r.errorAt : base + s.start
        const line = (picked ? ed.lineAt(base) - 1 : 0) + s.line + (r.errorLine ? r.errorLine - 1 : 0)
        log.push({ line, at: r.errorLine ? -1 : at, sql: s.text.slice(0, 160).replace(/\s+/g, ' '), full: s.text, text: err || what, bad: !!err, ms: r.ms, output: r.output, notes: r.notes })
        if (s.kind === 'ddl' && !err) loadNames()
        if (err) {
          view = -1
          if (r.errorAt >= 0) ed?.goTo(at); else if (r.errorLine) ed?.goLine(line)
          if (done < sts.length) log.push({ line: 0, at: -1, sql: '', full: '', text: `Stopped here. ${sts.length - done === 1 ? '1 statement was' : sts.length - done + ' statements were'} not run.`, bad: true, ms: 0, output: [], notes: [] })
          break
        }
      }
      if (log.some((l) => l.output.length || l.notes.length) || (sts.length > 1 && !shown.length)) view = -1
    })
  }

  async function more(s: Shown) {
    try {
      const p = await api.FetchRows(tab.key, s.res.cursor, 500)
      const base = s.res.rows.length
      s.res.rows.push(...p.rows)
      if (p.rowIds) (s.res.rowIds ??= []).push(...p.rowIds)
      if (p.cut) (s.res.cut ??= []).push(...p.cut.map(([r, c]) => [r + base, c] as [number, number]))
      s.res.more = p.more
      if (p.error) { say(p.error, true) }
    } catch (e: any) { s.res.more = false; say(String(e?.message ?? e), true) }
  }
  const end = (commit: boolean) => {
    if (unsaved) { say('Save or discard the edited rows first', true); return }
    return work(commit ? 'commit' : 'roll back', async () => { open = await api.EndTransaction(tab.key, commit); say(commit ? 'Committed' : 'Rolled back'); if (!commit && cur?.res.table) await again() })
  }
  async function again() {
    const s = cur
    if (!s) return
    const r = await api.RunSQL(tab.key, $state.snapshot(s.st), $state.snapshot(s.binds))
    if (r.lost) lost()
    if (r.error) say(r.error, true)
    else { if (s.res.more) api.CloseResult(tab.key, s.res.cursor); s.res = r; open = r.open }
  }
  async function saveRows(ch: Change[]) {
    let ok = false
    await work('save', async () => { open = await api.ApplyEdits(tab.key, cur!.res.owner!, cur!.res.table!, ch); await again(); ok = true; say(`${many(ch.length)} saved. Commit to keep ${ch.length > 1 ? 'them' : 'it'}`) })
    return ok
  }
  const save = (f: string) => work('export', async () => { const m = await api.ExportSQL(tab.key, $state.snapshot(cur!.st), $state.snapshot(cur!.binds), f, cur!.res.table ?? ''); if (m) say(m) })
  const search = () => attempt(async () => (past = await api.SQLHistory(find)))
  // The selection, or else the whole sheet.
  const chosen = () => { const s = (ed?.selection()?.text ?? '').trim(); return s || text.trim() }
  function keepQuery() {
    const name = title.trim(), sql = chosen()
    if (!name || !sql) { say(name ? 'There is no SQL to save' : 'Give it a name first', true); return }
    queries = [...saved().filter((s) => s.name !== name), { name, sql }].sort((a, b) => a.name.localeCompare(b.name))
    keep('saved', $state.snapshot(queries)); title = ''; say('Query saved')
  }
  function dropQuery(name: string) { queries = saved().filter((s) => s.name !== name); keep('saved', $state.snapshot(queries)) }
  function drag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    el.onpointermove = (m) => { const b = body!.getBoundingClientRect(); split = Math.max(12, Math.min(85, ((m.clientY - b.top) / b.height) * 100)) }
    el.onpointerup = () => (el.onpointermove = null)
  }
  const modal = (n: HTMLDialogElement) => { n.showModal(); (n.querySelector('input[type=password],.v0') as HTMLElement)?.focus() }
</script>

<div class="sheet pane">
  <header class="bar">
    <button class="main" disabled={!!busy} title="Runs the statement at the cursor, or the selection. Ctrl+Enter" onclick={() => run(false)}><Icon name="run" />Run <kbd>Ctrl Enter</kbd></button>
    <button class="bare" disabled={!!busy} title="Runs the whole sheet and stops at the first error. F5" onclick={() => run(true)}>Run all</button>
    <span class="sep"></span><button class="bare" onclick={() => { find = ''; search() }}><Icon name="time" />History</button><button class="bare" onclick={() => (queries = saved())}><Icon name="star" />Saved queries</button><button class="bare" title="Say what you need, like: count customers by status. Ctrl+K" onclick={() => (app.finding = true)}><Icon name="find" />Write for me</button>{#if !isLive(tab.pid)}<button class="bare" title="Opens the AI panel with the selected SQL. Ctrl+I opens it without" onclick={() => { const s = (ed?.selection()?.text ?? '').trim(); askAbout({ cid: tab.pid, sql: /\s/.test(s) ? s : '' }) }}><Icon name="ai" />Ask AI</button>{/if}
    {#if busy}<span class="sep"></span><button onclick={() => api.CancelSQL(tab.key)}><Icon name="stop" />Stop</button><span class="soft" role="status">{doing}, {((now - started) / 1000).toFixed(0)} s</span>{/if}
    <span class="grow"></span>
    {#if open}<span class="open" role="status"><b>Uncommitted changes</b><button class="bare" disabled={!!busy} title="F12" onclick={() => end(false)}>Roll back</button><button class="main" disabled={!!busy} title="F11" onclick={() => end(true)}>Commit</button></span>{/if}
  </header>
  <div class="body" bind:this={body} style="grid-template-rows:{split}% 7px 1fr">
    <div class="pane">{#if ready}<Editor bind:this={ed} bind:value={text} lang="sql" label="SQL" {names} onedit={typed} onrun={run} ondescribe={describe} />{/if}</div>
    <div class="grip" role="separator" aria-label="Resize results" onpointerdown={drag}></div>
    <div class="pane">
      <div class="views">
        {#each shown as s, i}<button class="v" class:on={view === i} disabled={unsaved > 0 && view !== i} onclick={() => (view = i)}>{s.name}</button>{/each}
        <button class="v" class:on={view === -1} disabled={unsaved > 0} onclick={() => (view = -1)}>Messages</button>
        <span class="grow"></span>
        {#if cur}
          <span class="soft">{many(cur.res.rows.length, cur.res.more)}{cur.res.more ? ', more below' : ''}, {took(cur.res.ms)}</span>
          <input type="search" class="look" aria-label="Find in the loaded rows" placeholder="Find in rows" title="Enter goes to the next match in the loaded rows" bind:value={look} onkeydown={(e) => e.key === 'Enter' && grid?.find(look)} />
          <button class="bare" title="Find, show or hide columns" onclick={() => grid.columns()}><Icon name="cols" />Columns{grid?.hiddenCount() ? ` (${cur.res.columns.length - grid.hiddenCount()} of ${cur.res.columns.length})` : ''}</button><button class="bare" title="Shows the current row from top to bottom" onclick={() => grid.oneRow()}><Icon name="row" />Row view</button>
          {#if cur.res.table}<span class="sep"></span><button class="bare icon" title="Add row" aria-label="Add row" onclick={() => grid.addRow()}><Icon name="plus" /></button><button class="bare icon" title="Delete row. It is only marked until you save" aria-label="Delete row" onclick={() => grid.removeRows()}><Icon name="bin" /></button>{/if}
          {#if unsaved}<button class="main" disabled={!!busy} onclick={() => grid.save()}>Save {unsaved} row{unsaved > 1 ? 's' : ''}</button><button onclick={() => grid.discard()}>Discard</button>
          {:else}<Menu label="Export" text="Export" items={[{ name: 'CSV', go: () => save('csv') }, { name: 'Excel', go: () => save('xlsx') }, { name: 'INSERT statements', go: () => save('sql') }]} />{/if}
        {/if}
      </div>
      {#if cur}{#key cur.st}<Grid bind:this={grid} session={tab.key} res={cur.res} more={() => more(cur!)} onsave={saveRows} ondirty={(n) => (unsaved = n)} />{/key}
      {:else}
        <div class="scroll log">
          {#each log as l}<div class="msg">{#if l.sql}<button class="bare cut" onclick={() => (l.at >= 0 ? ed?.goTo(l.at) : ed?.goLine(l.line))}>Line {l.line}</button><span class="mono cut soft">{l.sql}</span>{/if}
            <p class:bad={l.bad}>{l.text}{#if l.ms && !l.bad}<span class="soft">, {took(l.ms)}</span>{/if}</p>{#if l.bad && l.full && !isLive(tab.pid)}<p><button class="link" onclick={() => askAbout({ cid: tab.pid, sql: l.full, error: l.text, text: 'Why does this error happen, and how do I fix it?' })}>Explain with AI</button></p>{/if}{#each l.notes as n}<p class="soft">{n}</p>{/each}{#if l.output.length}<pre class="mono">{l.output.join('\n')}</pre>{/if}</div>
          {:else}<p class="soft">{tab.live ? 'Results show here.' : 'Write SQL above and press Ctrl+Enter. F4 on a table name shows its details.'}</p>{/each}
        </div>
      {/if}
    </div>
  </div>
</div>

{#if values}{@const v = values}
  <dialog use:modal oncancel={(e) => { e.preventDefault(); v.go(false) }} aria-label="Values"><form onsubmit={(e) => { e.preventDefault(); v.go(true) }}>
    <h2>Values for this run</h2>
    <div class="vals">{#each values.binds as b, i}<label for="b{i}{tab.id}" class="mono">:{b.name}</label><select aria-label="Type of {b.name}" bind:value={b.type}><option value="text">Text or number</option><option value="date">Date</option><option value="null">Null</option></select><input id="b{i}{tab.id}" class:v0={i === 0} class="mono" bind:value={b.value} disabled={b.type === 'null'} placeholder={b.type === 'date' ? '2026-12-31 23:59:00' : ''} />{/each}</div>
    <div class="row end"><button type="button" onclick={() => v.go(false)}>Cancel</button><button class="main">Run</button></div></form></dialog>
{/if}
{#if past}
  <dialog class="wide" use:modal oncancel={() => (past = null)} aria-label="History"><h2>History</h2>
    <input class="v0" type="search" placeholder="Find in earlier statements" aria-label="Find in history" bind:value={find} oninput={search} />
    <div class="scroll past">{#each past as p}<button onclick={() => { past = null; attempt(() => add(p.sql, false)) }}><span class="soft">{new Date(p.time).toLocaleString('en-GB')}, {p.conn}{#if p.error}, <span class="bad">failed</span>{/if}</span><span class="mono">{p.sql.slice(0, 400)}</span></button>{:else}<p class="soft">Nothing found.</p>{/each}</div>
    <div class="row end"><span class="soft grow">Click one to put it in the sheet.</span><button onclick={() => (past = null)}>Close</button></div></dialog>
{/if}

{#if queries}
  <dialog class="wide" use:modal oncancel={() => (queries = null)} aria-label="Saved queries"><h2>Saved queries</h2>
    <form class="row" onsubmit={(e) => { e.preventDefault(); keepQuery() }}><input class="v0 grow" placeholder="Name for the selected SQL, or for the whole sheet" aria-label="Name" bind:value={title} /><button class="main">Save</button></form>
    <div class="scroll past">{#each queries as s (s.name)}<div class="row"><button class="grow" onclick={() => { queries = null; attempt(() => add(s.sql, false)) }}><b>{s.name}</b><span class="mono">{s.sql.slice(0, 300)}</span></button><button class="bare icon" title="Delete" aria-label="Delete {s.name}" onclick={() => dropQuery(s.name)}><Icon name="bin" /></button></div>{:else}<p class="soft">Nothing saved yet. Saved queries can be used on every connection.</p>{/each}</div>
    <div class="row end"><span class="soft grow">Click one to put it in the sheet.</span><button onclick={() => (queries = null)}>Close</button></div></dialog>
{/if}

<style>
  .sheet { flex: 1; } .look { margin-left: 6px; } form.row { display: flex; }
  .body { flex: 1; min-height: 0; display: grid; } .grip { background: var(--board); border-block: 1px solid var(--line); cursor: row-resize; touch-action: none; } .grip:hover { background: var(--pick); }
  .log { padding: 8px 12px; } .log > p { margin: 4px 0; } .msg { border-bottom: 1px solid var(--line); padding: 5px 0; display: grid; grid-template-columns: auto 1fr; gap: 2px 8px; align-items: baseline; } .msg p, .msg pre { grid-column: 1 / -1; margin: 0; padding-left: 6px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; } .msg pre { background: var(--raise); padding: 6px 8px; }
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 520px; max-width: 92vw; padding: 18px 20px; } dialog::backdrop { background: rgb(10 25 35 / .45); } dialog.wide { width: 860px; }
  form { display: grid; gap: 12px; } h2 { margin: 0 0 6px; font-size: 17px; } p { margin: 0; } label:not(.row):not(.mono) { display: grid; gap: 4px; } .end { justify-content: flex-end; }
  .vals { display: grid; grid-template-columns: auto auto 1fr; gap: 8px; align-items: center; max-height: 50vh; overflow: auto; } .wide input { width: 100%; }
  .past { max-height: 55vh; margin: 10px 0; display: grid; gap: 4px; } .past button:not(.icon) { display: grid; justify-content: stretch; gap: 2px; text-align: left; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
