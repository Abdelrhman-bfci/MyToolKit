<script lang="ts">
  import { api, type Mock, type Project } from '../lib/api'
  import { app, attempt, keep, kept, open, refresh } from '../lib/state.svelte'
  import Icon from './Icon.svelte'
  let shut = $state<Record<string, boolean>>(kept('shut', {}))
  let folded = $state<Record<string, boolean>>(kept('projects', {})) // projects that were opened or closed by hand
  let off = $state(kept('stopped', true))
  const mocks = $derived(app.projects.flatMap((p) => p.mocks.map((m) => ({ p, m }))).sort((a, b) => a.m.port - b.m.port))
  const running = $derived(mocks.filter((x) => x.m.running)), stopped = $derived(mocks.filter((x) => !x.m.running))
  const count = (p: Project) => p.interfaces.reduce((n, i) => n + i.requests.length, 0)
  const isOpen = (p: Project) => folded[p.id] ?? app.projects.length === 1
  // Shows the request whose tab is in front.
  let seen = ''
  $effect(() => { const t = app.tabs.find((t) => t.key === app.active); if (t && t.key !== seen) { seen = t.key; if (t.kind === 'request' && !isOpen({ id: t.pid } as Project)) folded[t.pid] = true } })
  const toggle = (p: Project, m: Mock) => attempt(async () => { m.running ? await api.StopMock(m.id) : await api.StartMock(p.id, m.id) }).then(refresh)
  const add = (pid: string, iid: string, op: string) => attempt(async () => { const id = await api.NewRequest(pid, iid, op, ''); await refresh(); folded[pid] = true; open('request', pid, id) })
</script>

{#snippet mock(p: Project, m: Mock)}
  <div class="it" class:on={app.active === 'mock' + m.id}>
    <button class="face" title="{m.name}, {p.name}" onclick={() => open('mock', p.id, m.id)}><span class="port" class:live={m.running}>{m.port}</span><span class="cut">{m.name}</span><small class="cut">{p.name}</small></button>
    <span class="acts"><button aria-label="{m.running ? 'Stop' : 'Start'} {m.name}" onclick={() => toggle(p, m)}><Icon name={m.running ? 'stop' : 'run'} />{m.running ? 'Stop' : 'Start'}</button></span>
  </div>
{/snippet}

<div class="scroll end">
  {#if app.projects.length}
    <h3>Running mocks <span>{running.length}</span><button class="bare icon" title="New mock" aria-label="New mock" onclick={() => (app.dialog = { kind: 'mock', pid: app.tabs.find((t) => t.key === app.active)?.pid })}><Icon name="plus" /></button></h3>
    {#each running as { p, m } (m.id)}{@render mock(p, m)}{:else}<p class="soft">None is running.</p>{/each}
    {#if stopped.length}
      <h3>Stopped <span>{stopped.length}</span><button class="bare" aria-expanded={off} onclick={() => { off = !off; keep('stopped', off) }}>{off ? 'Hide' : 'Show'}</button></h3>
      {#if off}{#each stopped as { p, m } (m.id)}{@render mock(p, m)}{/each}{/if}
    {/if}
    <h3 class="cutline">Projects <span>{app.projects.length}</span></h3>
  {/if}
  {#each app.projects as p (p.id)}
    <div class="it" class:on={app.active === 'project' + p.id}>
      <button class="face" aria-expanded={isOpen(p)} onclick={() => { folded[p.id] = !isOpen(p); keep('projects', $state.snapshot(folded)) }}><span class="tw">{isOpen(p) ? '▾' : '▸'}</span><b class="cut">{p.name}</b><small title="Requests">{count(p)}</small></button>
      <span class="acts"><button title="Variables, environments and folder" onclick={() => open('project', p.id, p.id)}>Settings</button><button onclick={() => (app.dialog = { kind: 'wsdl', pid: p.id })}>Add WSDL</button></span>
    </div>
    {#if isOpen(p)}
      {#each p.interfaces as i (i.id)}
        <div class="it in1"><button class="face" title={i.name} aria-expanded={!shut[i.id]} onclick={() => { shut[i.id] = !shut[i.id]; keep('shut', $state.snapshot(shut)) }}><span class="tw">{shut[i.id] ? '▸' : '▾'}</span><span class="cut">{i.name}</span></button>
          {#if i.kind === 'soap' && i.operations.length}<span class="acts"><button onclick={() => add(p.id, i.id, i.operations[0].name)}>New request</button></span>{/if}</div>
        {#if !shut[i.id]}{#each i.requests as r (r.id)}<div class="it in2" class:on={app.active === 'request' + r.id}><button class="face" title={r.name} onclick={() => open('request', p.id, r.id)}><span class="kind">{i.kind === 'rest' ? r.method : 'SOAP'}</span><span class="cut">{r.name}</span>{#if i.operations.length > 1 && i.kind === 'soap' && r.name !== r.operation}<small class="cut">{r.operation}</small>{/if}</button></div>{/each}{/if}
      {/each}
      <div class="it in1"><button class="face new" onclick={() => add(p.id, '', '')}>New REST request</button></div>
    {/if}
  {/each}
</div>

<style>
  .end { padding-bottom: 12px; } p { margin: 2px 14px; } small { max-width: 50%; }
  .port { font: 600 15px/1 var(--sign); font-variant-numeric: tabular-nums; width: 46px; flex: none; color: var(--soft); } .port.live { color: var(--run); }
  .tw { width: 10px; color: var(--soft); flex: none; } .in1 { margin-left: 22px; } .in2 { margin-left: 34px; } .new { color: var(--act); }
  .kind { font: 600 10.5px var(--code); color: var(--soft); width: 42px; flex: none; }
</style>
