<script lang="ts">
  import { onMount } from 'svelte'
  import { app, attempt, browse, ident, lists, newSheet, open, openObject, openTool, saved, setTheme, say, toSheet } from '../lib/state.svelte'
  import { TOOLS } from '../lib/tools'
  import { ai, askAbout, isLive } from '../lib/ai.svelte'
  import { api, type DbObject } from '../lib/api'
  import { plan, write, type Plan } from '../lib/smart'
  import Icon, { type IconName } from './Icon.svelte'
  interface Hit { icon: IconName; name: string; what: string; go: () => unknown }
  let box: HTMLDialogElement, q = $state(''), at = $state(0)
  onMount(() => box.showModal())
  const dialog = (kind: any, data?: any) => () => (app.dialog = { kind, ...data })
  const here = app.tabs.find((t) => t.key === app.active)?.pid

  const all: Hit[] = [
    ...app.tabs.filter((t) => t.key !== app.active).map((t): Hit => ({ icon: t.kind === 'obj' ? 'table' : t.kind === 'sql' ? 'pen' : 'api', name: t.title, what: 'open tab', go: () => (app.active = t.key) })),
    ...app.conns.map((c): Hit => ({ icon: 'db', name: c.name, what: `connection, ${c.user}@${c.host}`, go: () => { app.side = 'db'; open('sql', c.id, c.id + '#1') } })),
    ...[...lists].sort(([a], [b]) => Number(b === here) - Number(a === here)).flatMap(([cid, l]) => { const n = app.conns.find((c) => c.id === cid)?.name; return n ? l.map((o): Hit => ({ icon: 'table', name: o.name, what: `${o.kind.toLowerCase()} in ${n}`, go: () => { app.side = 'db'; openObject(cid, o) } })) : [] }),
    ...app.projects.flatMap((p) => [
      ...p.mocks.map((m): Hit => ({ icon: 'api', name: m.name, what: `mock on ${m.port}${m.running ? ', running' : ''}, ${p.name}`, go: () => { app.side = 'soap'; open('mock', p.id, m.id) } })),
      ...p.interfaces.flatMap((i) => i.requests.map((r): Hit => ({ icon: 'api', name: r.name, what: `request in ${p.name}`, go: () => { app.side = 'soap'; open('request', p.id, r.id) } }))),
    ]),
    ...saved().map((s): Hit => ({ icon: 'star', name: s.name, what: 'saved query', go: () => { if (here && app.conns.some((c) => c.id === here)) toSheet(here, s.sql, false); else app.toast = { text: 'Open a connection first', bad: true } } })),
    ...(here && app.conns.some((c) => c.id === here) ? [{ icon: 'plus', name: 'New sheet', what: 'command', go: () => newSheet(here) } as Hit] : []),
    ...TOOLS.map((t): Hit => ({ icon: 'tool', name: t.name, what: 'tool, ' + t.words, go: () => openTool(t.id) })),
    { icon: 'plus', name: 'New connection', what: 'command', go: dialog('conn') },
    { icon: 'plus', name: 'New mock', what: 'command', go: dialog('mock') },
    { icon: 'plus', name: 'New project', what: 'command', go: dialog('project') },
    { icon: 'folder', name: 'Import from SoapUI', what: 'command', go: dialog('import') },
    { icon: 'folder', name: 'Import from SQL Developer', what: 'command', go: dialog('sqldev') },
    { icon: 'list', name: 'Light colours', what: 'command', go: () => setTheme('light') },
    { icon: 'list', name: 'Dark colours', what: 'command', go: () => setTheme('dark') },
    { icon: 'list', name: 'Colours as in Windows', what: 'command', go: () => setTheme('') },
  ]
  // A sentence such as "customers created today" becomes SQL in the sheet. It is not run.
  const isConn = (cid?: string) => !!cid && app.conns.some((c) => c.id === cid)
  const base = isConn(here) ? here! : [...lists.keys()].find(isConn) ?? ''
  const tables = (lists.get(base) ?? []).filter((o) => /TABLE|VIEW/.test(o.kind))
  const connName = app.conns.find((c) => c.id === base)?.name ?? ''
  const toAI = (text: string) => { if (isLive(base)) say('Some words were not understood, and AI is off for production connections', true); else askAbout({ cid: base, text }) }
  const make = (p: Plan<DbObject>, text: string) => attempt(async () => {
    const o = p.table, d = await browse(base, (k) => api.DBDetail(k, o.owner, o.kind, o.name, 'columns'))
    if (!d) return
    const mine = app.conns.find((c) => c.id === base)?.user.toUpperCase() === o.owner
    const sql = write(p, (mine ? '' : ident(o.owner) + '.') + ident(o.name), d.rows.map((r) => ({ name: r[1], type: r[2] })))
    if (sql) toSheet(base, sql, false); else toAI(text)
  })
  const written = $derived.by((): Hit[] => {
    const t = q.trim()
    // Ask AI is always the last line.
    const last: Hit = isLive(base) ? { icon: 'ai', name: 'Ask AI', what: 'off for production connections', go: () => (ai.open = true) }
      : t ? { icon: 'ai', name: `Ask AI: ${t}`, what: base ? `about ${connName}` : 'general question', go: () => askAbout({ cid: base, text: t }) } : { icon: 'ai', name: 'Ask AI', what: 'opens the AI panel', go: () => (ai.open = true) }
    const p = t.split(/\s+/).length > 1 ? plan(t, tables) : null
    return [...(p ? [{ icon: 'pen', name: `Write SQL: ${t}`, what: `${p.count ? 'counts' : 'rows of'} ${p.table.name} in ${connName}`, go: () => make(p, t) } as Hit] : []), last]
  })
  // Every word must be there. Names that begin with the text come first.
  const hits = $derived.by(() => {
    const t = q.trim().toLowerCase(), words = t.split(/\s+/)
    const l = t ? all.filter((h) => { const s = (h.name + ' ' + h.what).toLowerCase(); return words.every((w) => s.includes(w)) }) : all
    const rank = (h: Hit) => (h.name.toLowerCase().startsWith(t) ? 0 : h.name.toLowerCase().includes(t) ? 1 : 2)
    return (t ? l.sort((a, b) => rank(a) - rank(b)) : l).slice(0, 50).concat(written)
  })
  function go(h?: Hit) { if (!h) return; app.finding = false; h.go() }
  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); at = (at + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length; setTimeout(() => box.querySelector('.on')?.scrollIntoView({ block: 'nearest' })) }
    else if (e.key === 'Enter') { e.preventDefault(); go(hits[at]) }
  }
</script>

<dialog bind:this={box} oncancel={() => (app.finding = false)} onclick={(e) => { if (e.target === box) app.finding = false }} onkeydown={keys} aria-label="Find anything">
  <input type="search" aria-label="Find anything" placeholder="Find anything, or say what you need: customers created today" bind:value={q} oninput={() => (at = 0)} />
  <div class="scroll">
    {#if hits.length === 1}<p class="soft">Nothing matches. Tables are found after you open their connection.</p>{/if}
    {#each hits as h, i}<button class:on={i === at} class:last={i === hits.length - 1} tabindex="-1" onpointermove={() => (at = i)} onclick={() => go(h)}><Icon name={h.icon} /><span class="cut">{h.name}</span><span class="soft cut">{h.what}</span></button>{/each}
  </div>
</dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: 12px; background: var(--raise); color: var(--ink); width: 620px; max-width: 92vw; margin-top: 10vh; padding: 8px; box-shadow: 0 18px 50px rgb(10 25 35 / .3); } dialog::backdrop { background: rgb(10 25 35 / .35); }
  input { width: 100%; border: 0; border-bottom: 1px solid var(--line); border-radius: 0; background: none; font-size: 16px; padding: 8px 10px 12px; outline: 0; } .scroll { max-height: 50vh; margin-top: 6px; }
  button { width: 100%; border: 0; background: none; justify-content: flex-start; gap: 10px; padding: 7px 10px; } button.last { position: sticky; bottom: 0; background: var(--raise); border-top: 1px solid var(--thin); border-radius: 0 0 6px 6px; } button.last :global(svg) { color: var(--act); } button.on { background: var(--pick); } button .soft { margin-left: auto; font-size: 12px; max-width: 55%; } p { margin: 8px 10px; }
</style>
