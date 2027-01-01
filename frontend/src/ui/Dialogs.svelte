<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { app, attempt, open, refresh, say } from '../lib/state.svelte'
  let d = $derived(app.dialog!)
  let chosen = $state('') // project picked in the dialog
  let p = $derived(app.projects.find((p) => p.id === (chosen || d.pid)) ?? app.projects[0])
  let box: HTMLDialogElement
  let name = $state(''), text = $state(''), port = $state(8080), path = $state('/'), iid = $state(''), skip = $state(false), busy = $state(false), method = $state('GET'), target = $state('')
  let files = $state<{ file: string; exists: boolean; on: boolean }[]>([])
  let failed = $state<string[]>([])
  let problem = $state('') // shown in the dialog: a message behind it would be hard to see
  const titles: Record<string, string> = { project: 'New project', import: 'Import from SoapUI', wsdl: 'Add a SOAP service', mock: 'New mock', action: 'Add path', tomock: 'Use this answer in a mock' }

  // Runs once: later changes to the projects must not reset what is being typed.
  onMount(() => {
    box.showModal()
    if (d.kind === 'import') api.SoapUIWorkspace().then((w) => (files = w.map((x) => ({ ...x, on: x.exists }))))
    if (d.kind === 'mock') { chosen = p?.id ?? ''; iid = d.iid ?? ''; const used = app.projects.flatMap((p) => p.mocks.map((m) => m.port)); let n = 8080; while (used.includes(n)) n++; port = n; const i = p?.interfaces.find((i) => i.id === iid); if (i) { name = i.name + ' mock'; path = '/' + i.name } }
    if (d.kind === 'tomock') { name = d.data.name; target = spots[0]?.v ?? '' }
  })
  let spots = $derived(d.kind === 'tomock' ? (p?.mocks ?? []).filter((m) => m.kind === d.data.kind).flatMap((m) => [...m.operations.map((o) => ({ v: m.id + '|' + o.id, t: `${m.name}: ${o.method ?? ''} ${o.path || o.name}` })), ...(m.kind === 'rest' ? [{ v: m.id + '|', t: `${m.name}: new path ${d.data.method} ${new URL(d.data.url).pathname}` }] : [])]) : [])
  const done = () => { app.dialog = null }
  async function more() { const f = await attempt(() => api.ChooseSoapUI()); for (const x of f ?? []) if (!files.some((y) => y.file === x)) files.push({ file: x, exists: true, on: true }) }
  async function go(e: Event) {
    e.preventDefault()
    if (busy) return
    busy = true; failed = []; problem = ''
    const { kind, mid: mockId, data } = d, pid = p?.id // d is empty once done() has run
    try {
      if (kind === 'project') { const id = await api.NewProject(name); await refresh(); done(); open('project', id, id) }
      else if (kind === 'import') {
        let n = 0, last = ''
        for (const f of files.filter((f) => f.on)) try { last = await api.ImportSoapUI(f.file); f.on = false; n++ } catch (x: any) { failed.push(f.file + ': ' + (x?.message ?? x)) }
        await refresh()
        if (n) say(`${n} project(s) imported`)
        if (!failed.length) { done(); const q = app.projects.find((q) => q.importNotes?.length && q.id === last); if (q) open('project', q.id, q.id) }
      } else if (kind === 'wsdl') { await api.AddWSDL(pid, text.trim().replace(/^"|"$/g, ''), skip); await refresh(); done(); say('SOAP service added') }
      else if (kind === 'mock') { const id = await api.NewMock(pid, iid, name, Number(port), path); await refresh(); done(); open('mock', pid, id) }
      else if (kind === 'action') { const id = await api.AddMockOperation(pid, mockId!, method, path); await refresh(); done(); open('mock', pid, mockId!, { op: id }) }
      else {
        let [mid, oid] = target.split('|')
        if (!mid) throw new Error('Choose where to add it')
        if (!oid) oid = await api.AddMockOperation(pid, mid, data.method, new URL(data.url).pathname)
        const rid = await api.SaveResponse(pid, mid, oid, { response: { id: '', name, status: data.status, mediaType: data.type, bodyFile: '' }, body: data.body })
        await refresh(); done(); open('mock', pid, mid, { op: oid, resp: rid })
      }
    } catch (x: any) { problem = String(x?.message ?? x) }
    busy = false
  }
</script>

<dialog bind:this={box} oncancel={done} aria-label={titles[d.kind]}>
  <form onsubmit={go}>
    <h2>{titles[d.kind]}</h2>
    {#if d.kind === 'project'}<label>Name <input bind:value={name} required /></label>
    {:else if d.kind === 'import'}
      <p class="soft">Projects are copied. Your SoapUI files are not changed.</p>
      <div class="files">{#each files as f}<label class="row" class:soft={!f.exists}><input type="checkbox" bind:checked={f.on} disabled={!f.exists} /><span class="cut" title={f.file}>{f.file}</span>{#if !f.exists}<span>file not found</span>{/if}</label>{:else}<p class="soft">No SoapUI workspace was found. Choose the project files.</p>{/each}</div>
      <button type="button" onclick={more}>Choose more files</button>
      {#each failed as f}<p class="bad">{f}</p>{/each}
    {:else if d.kind === 'wsdl'}
      <label>WSDL address or file <span class="row"><input class="mono grow" bind:value={text} required placeholder="http://host/service?wsdl" /><button type="button" onclick={async () => { const f = await attempt(() => api.ChooseFile('Choose a WSDL', '*.wsdl;*.xml')); if (f) text = f }}>Choose</button></span></label>
      <label class="row"><input type="checkbox" bind:checked={skip} /> Accept any server certificate</label>
    {:else if d.kind === 'mock'}
      <label>Project <select bind:value={chosen} onchange={() => (iid = '')}>{#each app.projects as q}<option value={q.id}>{q.name}</option>{/each}</select></label>
      <label>Based on <select bind:value={iid} onchange={() => { const i = p.interfaces.find((i) => i.id === iid); if (i) { name = i.name + ' mock'; path = '/' + i.name } }}><option value="">Nothing, a REST mock</option>{#each p?.interfaces.filter((i) => i.kind === 'soap') ?? [] as i}<option value={i.id}>{i.name} (SOAP)</option>{/each}</select></label>
      <label>Name <input bind:value={name} required /></label><label>Port <input type="number" min="1" max="65535" bind:value={port} required /></label><label>Path <input class="mono" bind:value={path} /></label>
    {:else if d.kind === 'action'}<label>Method <select bind:value={method}>{#each ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as x}<option>{x}</option>{/each}</select></label><label>Path, for example /orders/{'{id}'} <input class="mono" bind:value={path} required /></label>
    {:else}
      {#if spots.length}<label>Add it to <select bind:value={target}>{#each spots as s}<option value={s.v}>{s.t}</option>{/each}</select></label><label>Response name <input bind:value={name} required /></label>{:else}<p>This project has no {d.data.kind === 'soap' ? 'SOAP' : 'REST'} mock yet. Create one first.</p>{/if}
    {/if}
    {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
    <div class="row end"><button type="button" onclick={done}>Cancel</button><button class="main" disabled={busy || (d.kind === 'tomock' && !spots.length) || (d.kind === 'import' && !files.some((f) => f.on))}>{busy ? 'Working…' : d.kind === 'import' ? 'Import' : d.kind === 'project' || d.kind === 'mock' ? 'Create' : 'Add'}</button></div>
  </form>
</dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 560px; max-width: 92vw; padding: 18px 20px; }
  dialog::backdrop { background: rgb(10 25 35 / .45); }
  form { display: grid; gap: 12px; } h2 { margin: 0; font-size: 17px; } p { margin: 0; } label:not(.row) { display: grid; gap: 4px; }
  .files { display: grid; gap: 5px; max-height: 260px; overflow: auto; } .end { justify-content: flex-end; }
</style>
