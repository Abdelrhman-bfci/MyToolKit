<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from './lib/api'
  import { app, attempt, close, envOf, kept, newSheet, open, openLogs, openTool, refresh, refreshConns, runners, savers, say, setTheme } from './lib/state.svelte'
  import Tree from './ui/Tree.svelte'
  import Request from './ui/Request.svelte'
  import MockTab from './ui/MockTab.svelte'
  import ProjectTab from './ui/ProjectTab.svelte'
  import Traffic from './ui/Traffic.svelte'
  import Dialogs from './ui/Dialogs.svelte'
  import SqlTab from './ui/SqlTab.svelte'
  import DbTree from './ui/DbTree.svelte'
  import ConnDialogs from './ui/ConnDialogs.svelte'
  import ObjTab from './ui/ObjTab.svelte'
  import Login from './ui/Login.svelte'
  import Ask from './ui/Ask.svelte'
  import Icon from './ui/Icon.svelte'
  import Menu from './ui/Menu.svelte'
  import ToolsTab from './ui/ToolsTab.svelte'
  import Palette from './ui/Palette.svelte'
  import AiPanel from './ui/AiPanel.svelte'
  import LogsTab from './ui/LogsTab.svelte'
  import { ai } from './lib/ai.svelte'
  setTheme(kept('theme', ''))
  onMount(() => {
    const t0 = performance.timeOrigin, runs = Date.now()
    const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined
    const files = Math.max(0, ...(performance.getEntriesByType('resource') as PerformanceResourceTiming[]).map((e) => e.responseEnd))
    requestAnimationFrame(() => setTimeout(() => api.Shown({ asked: t0, answered: t0 + (nav?.responseEnd ?? 0), files: t0 + files, runs })))
    refresh(); refreshConns() })
  const conn = $derived(app.conns.find((c) => c.id === app.tabs.find((t) => t.key === app.active)?.pid))
  const running = $derived(app.projects.flatMap((p) => p.mocks).filter((m) => m.running))
  let system = $state(matchMedia('(prefers-color-scheme: dark)').matches)
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', (e) => (system = e.matches))
  const dark = $derived(app.theme ? app.theme === 'dark' : system)
  const product = $derived(conn ? conn.name : app.tabs.find((t) => t.key === app.active)?.kind === 'logs' ? 'Log explorer' : app.side === 'db' ? 'Databases' : 'API toolkit')
  const iconOf = (t: (typeof app.tabs)[0]) => t.kind === 'logs' ? 'log' : t.kind === 'sql' ? 'pen' : t.kind === 'tools' ? 'tool' : t.kind === 'project' ? 'folder' : t.kind !== 'obj' ? 'api' : /TABLE|VIEW/.test(t.obj!.kind) ? 'table' : /PROC|FUNC|PACK|TRIG|TYPE/.test(t.obj!.kind) ? 'code' : 'list'
  $effect(() => { api.SetDirty(app.tabs.filter((t) => t.dirty).length) })
  async function keys(e: KeyboardEvent) {
    // F5 and Ctrl+R would reload the window and lose the open tabs.
    if (e.key === 'F5' || (e.ctrlKey && e.key.toLowerCase() === 'r')) { e.preventDefault(); if (e.key === 'F5' && !document.querySelector('dialog[open]')) runners.get(app.active)?.run(true); return }
    if (e.key === 'F11' || e.key === 'F12') { e.preventDefault(); if (!document.querySelector('dialog[open]')) runners.get(app.active)?.end(e.key === 'F11'); return }
    if (!e.ctrlKey || e.altKey) return
    const k = e.key.toLowerCase()
    if (k === 'k') { e.preventDefault(); e.stopPropagation(); if (app.finding) app.finding = false; else if (!document.querySelector('dialog[open]')) app.finding = true }
    else if (k === 'i' && !e.shiftKey) { e.preventDefault(); e.stopPropagation(); if (!document.querySelector('dialog[open]')) ai.open = !ai.open }
    else if (k === 's') { e.preventDefault(); const f = savers.get(app.active); if (f && (await attempt(async () => (await f(), true)))) say('Saved') }
    else if (k === 'w') { e.preventDefault(); close(app.active) }
    else if (k === 'tab' && app.tabs.length) { e.preventDefault(); const i = app.tabs.findIndex((t) => t.key === app.active), n = app.tabs.length; app.active = app.tabs[(i + (e.shiftKey ? n - 1 : 1)) % n].key }
  }
  const openFolder = () => attempt(async () => { const id = await api.OpenProject(); if (id) { await refresh(); open('project', id, id) } })
</script>

<svelte:window onkeydowncapture={keys} />
<div class="frame" class:asking={ai.open}>
  <header class="app-bar">
    <span class="brand"><span class="mark"><Icon name={app.side === 'db' ? 'db' : 'api'} /></span>MyToolkit</span>
    <span class="product cut">{product}</span>
    <span class="grow"></span>
    <button class="text-btn" title="Ctrl+K" onclick={() => (app.finding = true)}><Icon name="find" /><span class="cut">Find anything</span><kbd>Ctrl K</kbd></button>
    <button class="text-btn" aria-pressed={ai.open} title="Ctrl+I" onclick={() => (ai.open = !ai.open)}><Icon name="ai" />Ask AI</button>
    <button class="text-btn" onclick={() => setTheme(dark ? 'light' : 'dark')}>{dark ? 'Light' : 'Dark'} colours</button>
    <span class="local">{#if running.length}<span class="dot live"></span>{running.length} mock{running.length > 1 ? 's' : ''} running{:else}Nothing running{/if}</span>
  </header>
  <aside class="pane rail">
    <div class="sides" role="tablist"><button role="tab" aria-selected={app.side === 'soap'} onclick={() => (app.side = 'soap')}><Icon name="api" />Services</button><button role="tab" aria-selected={app.side === 'db'} onclick={() => (app.side = 'db')}><Icon name="db" />Databases</button></div>
    <div class="row menu"><button class="find grow" onclick={() => (app.finding = true)}><Icon name="find" /><span class="cut">Find anything</span><kbd>Ctrl K</kbd></button>
      {#if app.side === 'db'}<button class="bare icon" title="New connection" aria-label="New connection" onclick={() => (app.dialog = { kind: 'conn' })}><Icon name="plus" /></button><Menu label="More" items={[{ name: 'Import from SQL Developer', go: () => (app.dialog = { kind: 'sqldev' }) }]} />
      {:else}<button class="bare icon" title="New project" aria-label="New project" onclick={() => (app.dialog = { kind: 'project' })}><Icon name="plus" /></button><Menu label="More" items={[{ name: 'Import from SoapUI', go: () => (app.dialog = { kind: 'import' }) }, { name: 'Open a project folder', go: openFolder }, { name: 'New mock', go: () => (app.dialog = { kind: 'mock' }) }]} />{/if}</div>
    {#if app.side === 'db'}
    <DbTree />
    {:else}
    <Tree />
    {/if}
  </aside>
  <main class="pane">
    {#if app.tabs.length}
      <div class="tabs c-{conn ? conn.color || 'none' : 'none'}" class:plain={!conn?.color} role="tablist">
        {#each app.tabs as t (t.key)}<div class="tab" class:on={t.key === app.active}><button role="tab" aria-selected={t.key === app.active} class="cut" onclick={() => (app.active = t.key)} title={t.title} onauxclick={(e) => e.button === 1 && close(t.key)}><Icon name={iconOf(t)} /><span class="cut">{t.title}</span>{#if t.dirty}<span title="Unsaved changes">•</span>{/if}</button><button class="x" aria-label="Close {t.title}" onclick={() => close(t.key)}><Icon name="close" /></button></div>{/each}
        {#if conn}<button class="bare icon add" title="New sheet" aria-label="New sheet" onclick={() => newSheet(conn!.id)}><Icon name="plus" /></button>{/if}
      </div>
    {/if}
    {#each app.tabs as t (t.key)}<div class="body pane" hidden={t.key !== app.active}>{#if t.kind === 'request'}<Request tab={t} />{:else if t.kind === 'sql'}<SqlTab tab={t} />{:else if t.kind === 'obj'}<ObjTab tab={t} />{:else if t.kind === 'logs'}<LogsTab />{:else if t.kind === 'tools'}<ToolsTab />{:else if t.kind === 'mock'}<MockTab tab={t} />{:else}<ProjectTab tab={t} />{/if}</div>{/each}
    {#if !app.ready}<div class="empty"><p>Opening your projects…</p></div>{/if}
    {#if app.ready && !app.tabs.length}
      <div class="empty">
        {#if app.side === 'db'}<h1>{app.conns.length ? 'Pick a connection' : 'Bring in your connections'}</h1><p>{app.conns.length ? 'Each sheet has its own session, so a commit in one never commits another.' : 'Addresses and user names are copied from SQL Developer. Passwords stay there.'}</p>{#if !app.conns.length}<div class="row"><button class="main" onclick={() => (app.dialog = { kind: 'sqldev' })}>Import from SQL Developer</button></div>{/if}
        {:else if app.projects.length}<h1>Pick a request or a mock</h1><p>Choose one on the left, or press Ctrl+K and type its name.</p>
        {:else}<h1>Bring in your SoapUI projects</h1><p>Your requests, mocks and Groovy scripts are copied. The SoapUI files stay as they are.</p><div class="row"><button class="main" onclick={() => (app.dialog = { kind: 'import' })}>Import from SoapUI</button><button onclick={() => (app.dialog = { kind: 'project' })}>Start an empty project</button></div>{/if}
      </div>
    {/if}
    {#if conn || app.active === 'tools' || app.tabs.find((t) => t.key === app.active)?.kind === 'logs' ? false : app.side === 'soap' || app.active}<Traffic />{/if}
  </main>
  {#if ai.open}<AiPanel />{/if}
  <footer class="status">
    {#if conn}{#if envOf(conn)}<span class="chip e-{conn.color}">{envOf(conn)}</span>{/if}<span class="cut"><b>{conn.name}</b> as {conn.user} on {conn.host}</span>{#if conn.readOnly}<span>Read only</span>{/if}{:else}<span class="cut">Everything stays on this computer</span>{/if}
    <span class="grow"></span>
    <button class="bare" title="Format, Base64, JWT, dates, lists and more. They are also in Ctrl+K" onclick={() => openTool()}><Icon name="tool" />Tools</button>
    <button class="bare" title="Read a gateway log: one request, every service it called" onclick={() => openLogs()}><Icon name="log" />Logs</button>
  </footer>
</div>
{#if app.dialog}{#key app.dialog}{#if app.dialog.kind === 'conn' || app.dialog.kind === 'sqldev'}<ConnDialogs />{:else}<Dialogs />{/if}{/key}{/if}
{#if app.finding}<Palette />{/if}
{#if app.login}{#key app.login}<Login />{/key}{/if}
{#if app.question}{#key app.question}<Ask />{/key}{/if}
{#if app.toast}<div class="toast" class:wrong={app.toast.bad} role={app.toast.bad ? 'alert' : 'status'}><span>{app.toast.text}</span><button class="x" aria-label="Dismiss" onclick={() => (app.toast = null)}><Icon name="close" /></button></div>{/if}

<style>
  .frame { height: 100%; display: grid; grid-template-columns: var(--rail) minmax(0, 1fr); grid-template-rows: 66px minmax(0, 1fr) 30px; } .frame.asking { grid-template-columns: var(--rail) minmax(0, 1fr) clamp(320px, 30vw, 460px); } aside { border-right: 1px solid var(--line); } main { background: var(--surface); }
  .app-bar { grid-column: 1 / -1; display: flex; align-items: center; gap: 14px; padding: 0 25px; background: var(--surface); border-bottom: 1px solid var(--line); min-width: 0; overflow: hidden; }
  .app-bar > .text-btn { flex: none; }
  .app-bar .brand { flex: none; display: flex; align-items: center; gap: 10px; font-size: 21px; letter-spacing: -.055em; font-weight: 740; line-height: 1; }
  .app-bar .mark { width: 32px; height: 32px; border-radius: 9px; background: var(--accent); color: #fff; display: grid; place-items: center; flex: none; }
  .app-bar .mark :global(svg) { width: 17px; height: 17px; }
  .app-bar .product { color: var(--muted); border-left: 1px solid var(--line); padding-left: 18px; font-size: 14px; letter-spacing: -.015em; font-weight: 510; max-width: 30vw; }
  .app-bar .local { display: flex; align-items: center; gap: 6px; color: var(--muted); font-size: 12px; font-weight: 490; padding-left: 18px; border-left: 1px solid var(--line); height: 21px; }
  .app-bar .text-btn { gap: 8px; }
  .app-bar .text-btn kbd { margin-left: 2px; }
  .menu { padding: 9px 8px 2px; gap: 4px; } .find { justify-content: flex-start; color: var(--soft); padding: 6px 9px; } .find kbd { margin-left: auto; }
  .status { grid-column: 1 / -1; display: flex; gap: 14px; align-items: center; padding: 0 12px 0 20px; background: var(--surface); border-top: 1px solid var(--line); font-size: 12px; color: var(--muted); min-width: 0; } .status b { color: var(--ink); font-weight: 600; } .status button { padding: 1px 8px; color: var(--soft); }
  .sides { display: grid; grid-template-columns: 1fr 1fr; gap: 2px; padding: 18px 20px 0; border-bottom: 1px solid var(--line); } .sides button { border: 0; border-radius: 0; background: none; padding: 0 1px 12px; color: var(--muted); font-size: 13px; font-weight: 540; border-bottom: 2px solid transparent; } .sides button:hover { color: var(--ink); } .sides button[aria-selected='true'] { color: var(--accent); font-weight: 620; border-bottom-color: var(--accent); }
  .tabs { display: flex; overflow-x: auto; background: var(--surface); min-height: 44px; padding: 6px 12px 0; gap: 2px; border-bottom: 1px solid var(--line); flex: none; } .tabs.plain { border-bottom-color: var(--line); }
  .tab { display: flex; align-items: center; max-width: 260px; color: var(--soft); flex-shrink: 0; border-radius: 7px 7px 0 0; } .tab:hover:not(.on) { background: var(--hover); } .tab.on { background: var(--paper); color: var(--ink); font-weight: 600; } .tab > .cut { padding-right: 2px; } .add { align-self: center; }
  .tab button { border: 0; background: none; border-radius: 0; } .x { border: 0; background: none; padding: 3px; margin-right: 6px; opacity: .65; } .x :global(svg) { width: 12px; height: 12px; } .x:hover { color: var(--bad); }
  .body { flex: 1; } .body[hidden] { display: none; }
  .empty { flex: 1; padding: 12vh 8% 0; } .empty h1 { font-size: 26px; letter-spacing: -.045em; font-weight: 700; margin: 0 0 8px; } .empty p { margin: 0 0 18px; max-width: 60ch; color: var(--soft); }
  .toast { position: fixed; left: calc(50% + 165px); transform: translateX(-50%); bottom: 42px; max-width: 560px; width: max-content; display: flex; gap: 8px; align-items: start; background: var(--ink); color: var(--paper); border-radius: 8px; padding: 9px 6px 9px 14px; box-shadow: 0 6px 22px rgb(10 25 35 / .3); white-space: pre-wrap; word-break: break-word; z-index: 20; } .toast.wrong { background: var(--bad); }
  .toast .x { color: inherit; padding: 0 6px; }
</style>
