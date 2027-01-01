<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type Conn } from '../lib/api'
  import { app, ask, ENVS, refreshConns, say } from '../lib/state.svelte'
  let d = $derived(app.dialog!)
  let box: HTMLDialogElement
  let c = $state<Conn>({ id: '', name: '', host: '', port: 1521, sid: '', service: '', user: '', role: '', color: '', readOnly: false, password: '' })
  let by = $state<'sid' | 'service'>('sid')
  let busy = $state(''), problem = $state(''), good = $state('')
  let found = $state<{ conn: Conn; on: boolean }[]>([]), file = $state(''), notes = $state<string[]>([]), looked = $state(false)
  const done = () => { app.dialog = null }

  onMount(() => {
    box.showModal()
    if (d.kind === 'conn' && d.data) { c = { ...c, ...d.data }; by = c.service ? 'service' : 'sid' }
    if (d.kind === 'sqldev') api.SQLDeveloperConnections().then((f) => { file = f.file; notes = f.notes; found = f.conns.map((conn) => ({ conn, on: true })); looked = true }, (e) => { problem = String(e?.message ?? e); looked = true })
  })
  const tidy = (): Conn => ({ ...$state.snapshot(c), port: Number(c.port), sid: by === 'sid' ? c.sid : '', service: by === 'service' ? c.service : '' })
  async function act(what: string, f: () => Promise<void>) {
    if (busy) return
    busy = what; problem = ''; good = ''
    try { await f() } catch (e: any) { problem = String(e?.message ?? e) }
    busy = ''
  }
  const test = () => act('test', async () => { await api.TestConnection(tidy()); good = 'Connected' })
  function submit(e: Event) {
    e.preventDefault()
    const kind = d.kind
    act('save', async () => {
      if (kind === 'conn') { await api.SaveConnection(tidy()); await refreshConns(); done() }
      else { const n = await api.ImportConnections(found.flatMap((f, i) => (f.on ? [i] : []))); await refreshConns(); done(); say(n ? `${n} connections imported` : 'All of them were already here') }
    })
  }
  async function remove() {
    if (app.tabs.some((t) => t.pid === c.id)) { problem = 'Close the open tabs of this connection first'; return }
    const id = c.id, name = c.name
    done()
    if (await ask('Delete connection', `Delete "${name}" from this list? The database itself is not touched.`, 'Delete')) { await api.DeleteConnection(id).catch((e) => say(String(e), true)); await refreshConns() }
  }
</script>

<dialog bind:this={box} oncancel={done} aria-label={d.kind === 'conn' ? 'Connection' : 'Import connections'}>
  <form onsubmit={submit}>
    {#if d.kind === 'conn'}
      <h2>{c.id ? 'Edit connection' : 'New connection'}</h2>
      <label>Name <input bind:value={c.name} required /></label>
      <div class="two"><label>Host <input class="mono" bind:value={c.host} required /></label><label>Port <input type="number" min="1" max="65535" bind:value={c.port} required /></label></div>
      <div class="two"><label>{by === 'sid' ? 'SID' : 'Service name'} {#if by === 'sid'}<input class="mono" bind:value={c.sid} required />{:else}<input class="mono" bind:value={c.service} required />{/if}</label>
        <label>Connect by <select bind:value={by}><option value="sid">SID</option><option value="service">Service name</option></select></label></div>
      <div class="two"><label>User <input class="mono" bind:value={c.user} required /></label><label>Role <select bind:value={c.role}><option value="">Normal</option><option>SYSDBA</option><option>SYSOPER</option></select></label></div>
      <label>Password <input type="password" autocomplete="off" value={c.password === 'saved' ? '' : c.password} placeholder={c.password === 'saved' ? 'Saved. Type to replace it' : 'Asked for when empty'} oninput={(e) => (c.password = e.currentTarget.value)} /></label>
      {#if c.password === 'saved'}<button type="button" class="bare start" onclick={() => (c.password = '')}>Forget the saved password</button>{:else}<p class="soft">Saved passwords are encrypted for your Windows user.</p>{/if}
      <div class="row colors" role="radiogroup" aria-label="Environment">Environment {#each ['', 'blue', 'amber', 'red', 'green', 'violet'] as k}<button type="button" role="radio" aria-checked={(c.color ?? '') === k} aria-label={ENVS[k] ?? (k || 'none')} title={ENVS[k] ? '' : k ? 'Colour only' : ''} class="pick c-{k || 'none'}" onclick={() => (c.color = k)}><i></i>{ENVS[k] ?? (k ? '' : 'None')}</button>{/each}</div>
      <label class="row"><input type="checkbox" bind:checked={c.readOnly} /> Read only: only queries can run, and Oracle refuses changes</label>
    {:else}
      <h2>Import from SQL Developer</h2>
      <p class="soft">Only the addresses and user names are copied, not the passwords. You enter each password the first time you connect.</p>
      {#if found.length}<label class="row"><input type="checkbox" checked={found.every((f) => f.on)} onchange={(e) => { for (const f of found) f.on = e.currentTarget.checked }} /> All {found.length} connections</label>{/if}
      <div class="files">{#each found as f}<label class="row"><input type="checkbox" bind:checked={f.on} /><b class="cut">{f.conn.name}</b><span class="soft cut">{f.conn.user}@{f.conn.host}/{f.conn.sid || f.conn.service}</span></label>{:else}{#if looked && !problem}<p>{file ? 'SQL Developer has no connections.' : 'No SQL Developer connections were found on this PC.'}</p>{/if}{/each}</div>
      {#each notes as n}<p class="bad">{n}</p>{/each}
    {/if}
    {#if problem}<p class="bad" role="alert">{problem}</p>{/if}{#if good}<p class="good" role="status">{good}</p>{/if}
    <div class="row">{#if d.kind === 'conn' && c.id}<button type="button" class="bare danger" onclick={remove}>Delete</button>{/if}<span class="grow"></span>
      {#if d.kind === 'conn'}<button type="button" disabled={!!busy} onclick={test}>{busy === 'test' ? 'Connecting…' : 'Test'}</button>{/if}
      <button type="button" onclick={done}>Cancel</button><button class="main" disabled={!!busy || (d.kind === 'sqldev' && !found.some((f) => f.on))}>{d.kind === 'conn' ? 'Save' : 'Import'}</button></div>
  </form>
</dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 560px; max-width: 92vw; padding: 18px 20px; }
  dialog::backdrop { background: rgb(10 25 35 / .45); }
  form { display: grid; gap: 11px; } h2 { margin: 0; font-size: 17px; } p { margin: 0; white-space: pre-wrap; } label:not(.row) { display: grid; gap: 4px; } .two { display: grid; grid-template-columns: 1fr 150px; gap: 12px; }
  .files { display: grid; gap: 5px; max-height: 300px; overflow: auto; } .files b { max-width: 45%; } .start { justify-self: start; } .good { color: var(--run); }
  .colors { flex-wrap: wrap; } .pick { padding: 3px 9px; min-height: 28px; } .pick i { width: 11px; height: 11px; border-radius: 50%; background: var(--tone); } .pick[aria-checked='true'] { border-color: var(--act); background: var(--pick); }
</style>
