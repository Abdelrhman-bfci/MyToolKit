<script lang="ts">
  import { onMount } from 'svelte'
  import { api, copyText, type MockOp, type MockResp } from '../lib/api'
  import { app, attempt, close, refresh, savers, say, type Tab } from '../lib/state.svelte'
  import { langOf, pretty } from '../lib/format'
  import Editor from './Editor.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  import Pairs from './Pairs.svelte'
  let { tab }: { tab: Tab } = $props()

  let proj = $derived(app.projects.find((p) => p.id === tab.pid))
  let m = $derived(proj?.mocks.find((m) => m.id === tab.id))
  let set = $state({ name: '', port: 0, path: '/', localOnly: false, requireSoapAction: false })
  let opId = $state('')
  let respId = $state('') // empty: the operation itself is shown
  let op = $state<MockOp>()
  let script = $state('')
  let resp = $state<MockResp>()
  let body = $state('')
  let view = $state('body')
  let problems = $state<{ line: number; message: string }[]>([])
  let ed = $state<any>()
  const changed = { set: false, op: false, resp: false }
  const touch = (k: keyof typeof changed) => () => { changed[k] = true; tab.dirty = true }
  let address = $derived(m ? `http://localhost:${m.port}${m.path === '/' ? '' : m.path}` : '')

  async function save() {
    if (changed.set) { await api.SaveMock(tab.pid, tab.id, { ...$state.snapshot(set), port: Number(set.port) }); changed.set = false }
    if (changed.op && op) {
      const o = $state.snapshot(op)
      await api.SaveOperation(tab.pid, tab.id, o.id, { name: o.name, method: o.method ?? '', path: o.path ?? '', dispatch: o.dispatch, xpath: o.xpath ?? '', rules: o.rules ?? [], defaultResponse: o.defaultResponse ?? '', script })
      changed.op = false
    }
    if (changed.resp && resp) {
      await api.SaveResponse(tab.pid, tab.id, opId, { response: { ...$state.snapshot(resp), status: Number(resp.status) || 200, delayMs: Number(resp.delayMs) || 0 }, body })
      changed.resp = false
    }
    tab.dirty = false
    await refresh()
  }
  // Moving inside the tab saves first, so nothing typed is lost.
  async function pick(o: string, r: string) {
    if (tab.dirty && (await attempt(async () => (await save(), true))) !== true) return
    await attempt(async () => {
      const src = m!.operations.find((x) => x.id === o)
      if (!src) return
      if (r) { const d = await api.GetResponse(tab.pid, tab.id, o, r); body = d.body; resp = { ...d.response, headers: d.response.headers ?? [] } } else resp = undefined
      script = await api.GetScript(tab.pid, tab.id, o)
      op = { ...$state.snapshot(src), rules: $state.snapshot(src.rules) ?? [] } as MockOp
      opId = o; respId = r
      problems = op.dispatch === 'SCRIPT' ? await api.CheckScript(script) : []
    })
  }
  onMount(() => {
    savers.set(tab.key, save)
    if (m) set = { name: m.name, port: m.port, path: m.path, localOnly: !!m.localOnly, requireSoapAction: !!m.requireSoapAction }
    const o = m?.operations[0]
    if (o && !tab.goto) pick(o.id, o.responses.length === 1 ? o.responses[0].id : '')
  })
  $effect(() => {
    const g = tab.goto
    if (g && m) { tab.goto = undefined; const o = m.operations.find((o) => o.id === g.op); if (o) pick(o.id, o.responses.find((r) => r.id === g.resp || r.name === g.resp)?.id ?? '') }
  })
  let t = 0
  function scriptEdit() { touch('op')(); clearTimeout(t); t = window.setTimeout(async () => (problems = await api.CheckScript(script)), 400) }
  const toggle = () => attempt(async () => { if (tab.dirty) await save(); m!.running ? await api.StopMock(tab.id) : await api.StartMock(tab.pid, tab.id) }).then(refresh)
  async function addResponse() {
    if (tab.dirty && (await attempt(async () => (await save(), true))) !== true) return
    const o = m!.operations.find((o) => o.id === opId)!
    let n = o.responses.length + 1
    while (o.responses.some((r) => r.name === 'Response ' + n)) n++
    const src = resp ?? o.responses[0]
    const b = src ? (await api.GetResponse(tab.pid, tab.id, opId, src.id)).body : ''
    const id = await attempt(() => api.SaveResponse(tab.pid, tab.id, opId, { response: { id: '', name: 'Response ' + n, status: 200, mediaType: src?.mediaType ?? 'application/json', bodyFile: '' }, body: b }))
    if (id) { await refresh(); await pick(opId, id) }
  }
  async function removeResponse() {
    if (!(await attempt(() => api.Confirm('Delete response', `Delete "${resp!.name}"? This cannot be undone.`)))) return
    changed.resp = false; tab.dirty = changed.set || changed.op
    await attempt(() => api.DeleteResponse(tab.pid, tab.id, opId, respId)); await refresh(); await pick(opId, '')
  }
  async function removeMock() {
    if (!(await attempt(() => api.Confirm('Delete mock', `Delete "${m!.name}" with all its responses? This cannot be undone.`)))) return
    await attempt(async () => { await api.DeleteMock(tab.pid, tab.id); await close(tab.key, true); await refresh() })
  }
  const how: Record<string, string> = { SEQUENCE: 'One after another', RANDOM: 'Random', SCRIPT: 'Groovy script', QUERY_MATCH: 'XPath rules', XPATH: 'XPath gives the name' }
</script>

{#if m}
  <header class:live={m.running}>
    <label class="port"><span class="soft">Port</span><input type="number" min="1" max="65535" bind:value={set.port} oninput={touch('set')} /></label>
    <div class="grow">
      <input class="name" aria-label="Mock name" bind:value={set.name} oninput={touch('set')} />
      <div class="row"><label class="row soft">Path <input class="mono" bind:value={set.path} oninput={touch('set')} /></label>
        <label class="row"><input type="checkbox" bind:checked={set.localOnly} onchange={touch('set')} /> This PC only</label>
        {#if m.kind === 'soap'}<label class="row"><input type="checkbox" bind:checked={set.requireSoapAction} onchange={touch('set')} /> Check SOAPAction</label>{/if}</div>
    </div>
    <button class="bare" onclick={async () => { await copyText(address); say('Address copied') }}><Icon name="copy" />Copy address</button>
    <button disabled={!tab.dirty} title="Ctrl+S" onclick={() => attempt(save)}>Save</button>
    <button class="main" onclick={toggle}><Icon name={m.running ? 'stop' : 'run'} />{m.running ? 'Stop' : 'Start'}</button>
    <Menu label="More" items={[{ name: 'Delete this mock', go: removeMock, danger: true }]} />
  </header>
  <div class="split">
    <nav class="scroll" aria-label="Operations and responses">
      {#each m.operations as o (o.id)}
        <button class="op" class:on={o.id === opId && !respId} onclick={() => pick(o.id, '')}>{#if o.method}<b>{o.method}</b>{/if}<span class="cut">{m.kind === 'rest' ? o.path : o.name}</span></button>
        {#each o.responses as r (r.id)}<button class="resp" class:on={r.id === respId} onclick={() => pick(o.id, r.id)}><span class="cut grow">{r.name}</span>{#if r.status !== 200}<span class="soft">{r.status}</span>{/if}{#if r.delayMs}<span class="soft" title="Delay {r.delayMs} ms">delayed</span>{/if}</button>{/each}
      {/each}
      {#if m.kind === 'rest'}<button class="bare" onclick={() => (app.dialog = { kind: 'action', pid: tab.pid, mid: tab.id })}>Add path</button>{/if}
      {#if opId}<button class="bare" onclick={addResponse}>Add response</button>{/if}
    </nav>
    <section class="pane">
      {#if resp && respId}
        <div class="line row">
          <input class="grow" aria-label="Response name" bind:value={resp.name} oninput={touch('resp')} />
          <label class="row soft">Status <input class="num" type="number" bind:value={resp.status} oninput={touch('resp')} /></label>
          <label class="row soft">Delay ms <input class="num" type="number" min="0" bind:value={resp.delayMs} oninput={touch('resp')} /></label>
          {#if m.kind === 'rest'}<label class="row soft">Type <input class="mono" bind:value={resp.mediaType} oninput={touch('resp')} /></label>{/if}
        </div>
        <div class="views"><button class="v" class:on={view === 'body'} onclick={() => (view = 'body')}>Body</button><button class="v" class:on={view === 'headers'} onclick={() => (view = 'headers')}>Headers{resp.headers!.length ? ` (${resp.headers!.length})` : ''}</button><span class="grow"></span>
          <label class="row soft" title="Turns < and & inside inserted values into XML text"><input type="checkbox" bind:checked={() => !!resp!.entitize, (v) => (resp!.entitize = v)} onchange={touch('resp')} /> Escape inserted values</label>
          <button class="bare" onclick={() => { try { body = pretty(body); touch('resp')() } catch (e: any) { say(e.message, true) } }}>Format</button><button class="bare danger" onclick={removeResponse}>Delete response</button></div>
        {#if view === 'body'}{#key respId}<Editor bind:value={body} lang={langOf(body)} label="Response body" onedit={touch('resp')} />{/key}{:else}<Pairs bind:items={resp.headers!} what="header" onedit={touch('resp')} />{/if}
      {:else if op}
        <div class="line row wrap">
          {#if m.kind === 'rest'}<select aria-label="Method" bind:value={op.method} onchange={touch('op')}>{#each ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'] as x}<option>{x}</option>{/each}</select><input class="mono grow" aria-label="Path" bind:value={op.path} oninput={touch('op')} />{/if}
          <label class="row soft">Choose the response by <select bind:value={op.dispatch} onchange={() => { touch('op')(); scriptEdit() }}>{#each Object.entries(how) as [k, v]}<option value={k}>{v}</option>{/each}</select></label>
          {#if op.dispatch !== 'SEQUENCE' && op.dispatch !== 'RANDOM'}<label class="row soft">Otherwise use <select bind:value={() => op!.defaultResponse ?? '', (v) => (op!.defaultResponse = v)} onchange={touch('op')}><option value="">an error</option>{#each m.operations.find((o) => o.id === opId)?.responses ?? [] as r}<option>{r.name}</option>{/each}</select></label>{/if}
        </div>
        {#if op.dispatch === 'SCRIPT'}
          {#key opId}<Editor bind:this={ed} bind:value={script} lang="groovy" label="Groovy script" onedit={scriptEdit} />{/key}
          <div class="check" role="status">{#each problems as p}<button class="bare danger" onclick={() => ed?.goLine(p.line)}>Line {p.line}: {p.message}</button>{:else}<span class="soft">The script is supported. It must return the name of a response.</span>{/each}</div>
        {:else if op.dispatch === 'XPATH'}<div class="form"><label for="xp{tab.id}">XPath</label><input id="xp{tab.id}" class="mono" bind:value={op.xpath} oninput={touch('op')} /></div>
        {:else if op.dispatch === 'QUERY_MATCH'}
          <div class="scroll rules">
            {#each op.rules! as q, i}<div class="rule"><div class="row"><input class="grow" aria-label="Rule name" placeholder="Rule name" bind:value={q.name} oninput={touch('op')} /><label class="row"><input type="checkbox" checked={!q.disabled} onchange={(e) => { q.disabled = !e.currentTarget.checked; touch('op')() }} /> Use</label><button class="bare danger" onclick={() => { op!.rules!.splice(i, 1); touch('op')() }}>Remove</button></div>
              <label class="row soft">When <input class="mono grow" placeholder="//MsgCode" bind:value={q.query} oninput={touch('op')} /></label><label class="row soft">is <input class="mono grow" bind:value={q.value} oninput={touch('op')} /> reply with <select bind:value={q.response} onchange={touch('op')}>{#each m.operations.find((o) => o.id === opId)?.responses ?? [] as r}<option>{r.name}</option>{/each}</select></label></div>{/each}
            <button class="bare" onclick={() => { op!.rules!.push({ name: 'Rule ' + (op!.rules!.length + 1), query: '', value: '', response: m!.operations.find((o) => o.id === opId)?.responses[0]?.name ?? '' }); touch('op')() }}>Add rule</button>
          </div>
        {:else}<p class="soft hint">Every call gets the next response in the list on the left{op.dispatch === 'RANDOM' ? ', in random order' : ''}.</p>{/if}
      {:else}<p class="soft hint">This mock has no paths yet. Add one on the left.</p>{/if}
    </section>
  </div>
{/if}

<style>
  header { display: flex; align-items: center; gap: 14px; padding: 10px 14px; border-bottom: 1px solid var(--line); }
  .port { display: grid; } .port span { font-size: 11px; line-height: 1; }
  .port input { font: 600 34px/1 var(--sign); width: 118px; border-color: transparent; background: none; padding: 2px 0; appearance: textfield; font-variant-numeric: tabular-nums; }
  .port input::-webkit-inner-spin-button { display: none; } .live .port input { color: var(--run); }
  .port input:hover, .name:hover { border-color: var(--line); }
  .name { font-size: 15px; font-weight: 600; border-color: transparent; background: none; width: 100%; padding-left: 0; margin-bottom: 4px; }
  header .row { gap: 14px; } header .row .row { gap: 6px; }
  .split { flex: 1; min-height: 0; display: grid; grid-template-columns: 250px 1fr; }
  nav { border-right: 1px solid var(--line); padding: 8px 6px; }
  nav > button { display: flex; justify-content: flex-start; gap: 6px; width: 100%; text-align: left; border: 0; background: none; border-radius: 6px; padding: 4px 8px; }
  nav > button.bare { width: auto; color: var(--act); }
  nav > .op { font-weight: 600; } nav > .resp { padding-left: 22px; } nav > .on { background: var(--pick); }
  nav > button:hover:not(.on) { background: var(--board); }
  .line { padding: 8px 10px; } .wrap { flex-wrap: wrap; } .num { width: 90px; }
  .check { max-height: 110px; overflow: auto; border-top: 1px solid var(--line); padding: 5px 10px; } .check button { display: block; }
  .hint { padding: 6px 14px; } .rules { padding: 4px 12px; } .rule { display: grid; gap: 6px; padding: 10px 0; border-bottom: 1px solid var(--line); }
</style>
