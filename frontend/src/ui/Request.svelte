<script lang="ts">
  import { onMount } from 'svelte'
  import { api, copyText, type Req, type Result, type History } from '../lib/api'
  import { app, attempt, close, open, refresh, savers, say, type Tab } from '../lib/state.svelte'
  import { langOf, pretty, size, took } from '../lib/format'
  import Editor from './Editor.svelte'
  import Pairs from './Pairs.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'
  let { tab }: { tab: Tab } = $props()

  let r = $state<Req>()
  let body = $state('')
  let view = $state('body')
  let rview = $state('body')
  let res = $state<Result | null>(null)
  let shown = $state('')
  let raw = $state(false)
  let token = $state('')
  let past = $state<History[]>([])
  let proj = $derived(app.projects.find((p) => p.id === tab.pid))
  let ends = $derived([...new Set([...(proj?.interfaces.find((i) => i.id === r?.interfaceId)?.endpoints ?? []), ...(proj?.mocks ?? []).map((m) => `http://localhost:${m.port}${m.path}`)])])

  const edit = () => (tab.dirty = true)
  const lists = (q: Req): Req => ({ ...q, headers: q.headers ?? [], query: q.query ?? [], pathParams: q.pathParams ?? [] })
  const data = () => ({ request: { ...$state.snapshot(r!), timeoutMs: Number(r!.timeoutMs) || 0 }, body })
  onMount(() => {
    attempt(async () => { const d = await api.GetRequest(tab.pid, tab.id); body = d.body; r = lists(d.request) })
    savers.set(tab.key, async () => {
      const d = await api.SaveRequest(tab.pid, data())
      r = lists(d.request)
      tab.dirty = false
      await refresh()
    })
  })
  function show(x: Result) {
    res = x
    shown = x.body
    if (!raw && !x.binary && x.body.length < 3_000_000) try { shown = pretty(x.body) } catch { /* shown as received */ }
  }
  async function send() {
    if (token) return
    token = crypto.randomUUID()
    const x = await attempt(() => api.Send(tab.pid, token, data()))
    token = ''
    if (x) { show(x); rview = 'body'; past = await api.History(tab.id) }
  }
  function format() { try { const f = pretty(body); if (f !== body) { body = f; edit() } } catch (e: any) { say(e.message, true) } }
  async function pickFile(k: 'clientCert' | 'clientKey', pat: string) { const f = await attempt(() => api.ChooseFile('Choose a file', pat)); if (f && r) { r[k] = f; edit() } }
  const curl = async () => { const c = await attempt(() => api.Curl(tab.pid, data())); if (c) { await copyText(c); say('cURL command copied') } }
  const twin = async () => { const id = await attempt(() => api.DuplicateRequest(tab.pid, tab.id)); if (id) { await refresh(); open('request', tab.pid, id) } }
  const toMock = () => (app.dialog = { kind: 'tomock', pid: tab.pid, data: { status: res!.status, body: res!.body, kind: r!.kind, method: r!.method, url: res!.url, type: res!.headers.find((h) => h.name === 'Content-Type')?.value ?? '', name: r!.name } })
  async function remove() {
    if (!(await attempt(() => api.Confirm('Delete request', `Delete "${r!.name}" and its body? This cannot be undone.`)))) return
    await attempt(async () => { await api.DeleteRequest(tab.pid, tab.id); await close(tab.key, true); await refresh() })
  }
</script>

<svelte:window onkeydown={(e) => { if (app.active === tab.key && e.ctrlKey && e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); send() } }} />

{#if r}
  <div class="top">
    <div class="row">
      {#if r.kind === 'rest'}
        <select aria-label="Method" bind:value={r.method} onchange={edit}>{#each ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'] as m}<option>{m}</option>{/each}</select>
      {:else}<b class="soft mono">SOAP</b>{/if}
      <input class="mono grow" aria-label="Address" list="ends-{tab.id}" placeholder="http://host:port/path" bind:value={r.url} oninput={edit} onkeydown={(e) => e.key === 'Enter' && send()} />
      <datalist id="ends-{tab.id}">{#each ends as e}<option value={e}></option>{/each}</datalist>
      {#if token}<button onclick={() => api.CancelSend(token)}>Cancel</button>{:else}<button class="main" onclick={send}><Icon name="run" />Send <kbd>Ctrl Enter</kbd></button>{/if}
      <button disabled={!tab.dirty} title="Ctrl+S" onclick={() => attempt(savers.get(tab.key)!)}>Save</button>
      <Menu label="More" items={[{ name: 'Rename', go: () => { view = 'options'; setTimeout(() => document.getElementById('nm' + tab.id)?.focus()) } }, { name: 'Copy as cURL', go: curl }, { name: 'Duplicate', go: twin }, { name: 'Delete', go: remove, danger: true }]} />
    </div>
  </div>
  <div class="split">
    <section class="pane" aria-label="Request">
      <div class="views">
        <button class="v" class:on={view === 'body'} onclick={() => (view = 'body')}>Body</button>
        {#if r.kind === 'rest'}<button class="v" class:on={view === 'params'} onclick={() => (view = 'params')}>Parameters {#if r.query!.length + r.pathParams!.length}<span class="soft">{r.query!.length + r.pathParams!.length}</span>{/if}</button>{/if}
        <button class="v" class:on={view === 'headers'} onclick={() => (view = 'headers')}>Headers {#if r.headers!.length}<span class="soft">{r.headers!.length}</span>{/if}</button>
        <button class="v" class:on={view === 'auth'} onclick={() => (view = 'auth')}>Sign-in</button>
        <button class="v" class:on={view === 'options'} onclick={() => (view = 'options')}>Options</button>
        <span class="grow"></span>
        {#if view === 'body'}<button class="bare" onclick={format}>Format</button>{/if}
      </div>
      {#if view === 'body'}<Editor bind:value={body} lang={langOf(body)} label="Request body" onedit={edit} />
      {:else if view === 'headers'}<Pairs bind:items={r.headers!} what="header" onedit={edit} />
      {:else if view === 'params'}
        <div class="scroll"><h3>Query</h3><Pairs bind:items={r.query!} what="query parameter" onedit={edit} /><h3>Path, used for {'{name}'} in the address</h3><Pairs bind:items={r.pathParams!} what="path parameter" onedit={edit} /></div>
      {:else if view === 'auth'}
        <div class="form">
          <label for="at{tab.id}">Type</label>
          <select id="at{tab.id}" bind:value={() => r!.auth.type ?? '', (v) => (r!.auth.type = v)} onchange={edit}><option value="">None</option><option value="basic">Basic</option>{#if r.kind === 'soap'}<option value="wsse-text">WS-Security, plain password</option><option value="wsse-digest">WS-Security, password digest</option>{/if}</select>
          {#if r.auth.type}
            <label for="au{tab.id}">Username</label><input id="au{tab.id}" bind:value={r.auth.username} oninput={edit} />
            <label for="ap{tab.id}">Password</label><input id="ap{tab.id}" type="password" value={r.auth.password?.startsWith('dpapi:') ? '' : r.auth.password} placeholder={r.auth.password?.startsWith('dpapi:') ? 'Saved. Type to replace it' : ''} oninput={(e) => { r!.auth.password = e.currentTarget.value; edit() }} />
            <span></span><span class="soft">Saved passwords are encrypted for your Windows account.</span>
          {/if}
        </div>
      {:else}
        <div class="form scroll">
          <label for="nm{tab.id}">Name</label><input id="nm{tab.id}" bind:value={r.name} oninput={edit} />
          {#if r.kind === 'soap'}
            <label for="sv{tab.id}">SOAP version</label><select id="sv{tab.id}" bind:value={r.soapVersion} onchange={edit}><option>1.1</option><option>1.2</option></select>
            <label for="sa{tab.id}">SOAPAction</label><input id="sa{tab.id}" class="mono" bind:value={r.soapAction} oninput={edit} />
          {:else}<label for="mt{tab.id}">Content type</label><input id="mt{tab.id}" class="mono" list="types" placeholder="application/json" bind:value={r.mediaType} oninput={edit} /><datalist id="types"><option value="application/json"></option><option value="application/xml"></option><option value="application/x-www-form-urlencoded"></option><option value="text/plain"></option></datalist>{/if}
          <label for="to{tab.id}">Timeout in ms</label><input id="to{tab.id}" type="number" min="0" placeholder="120000" bind:value={r.timeoutMs} oninput={edit} />
          <label for="tl{tab.id}">Certificates</label><label class="row"><input id="tl{tab.id}" type="checkbox" bind:checked={() => !!r!.skipTls, (v) => (r!.skipTls = v)} onchange={edit} /> Accept any server certificate and old TLS</label>
          <label for="cc{tab.id}">Client certificate</label><div class="row"><input id="cc{tab.id}" class="grow" placeholder=".p12, .pfx or .pem file" bind:value={r.clientCert} oninput={edit} /><button onclick={() => pickFile('clientCert', '*.p12;*.pfx;*.pem;*.crt;*.cer')}>Choose</button></div>
          {#if /\.(p12|pfx)$/i.test(r.clientCert ?? '')}<label for="cp{tab.id}">Its password</label><input id="cp{tab.id}" type="password" placeholder={r.certPassword ? 'Saved. Type to replace it' : ''} oninput={(e) => { r!.certPassword = e.currentTarget.value; edit() }} />
          {:else if r.clientCert}<label for="ck{tab.id}">Private key</label><div class="row"><input id="ck{tab.id}" class="grow" bind:value={r.clientKey} oninput={edit} /><button onclick={() => pickFile('clientKey', '*.pem;*.key')}>Choose</button></div>{/if}
          <label for="px{tab.id}">Proxy</label><input id="px{tab.id}" class="mono" placeholder="System setting. Write none for a direct connection" bind:value={r.proxy} oninput={edit} />
        </div>
      {/if}
    </section>
    <section class="pane" aria-label="Response">
      <div class="views">
        {#if res}
          <button class="v" class:on={rview === 'body'} onclick={() => (rview = 'body')}>Response</button>
          <button class="v" class:on={rview === 'headers'} onclick={() => (rview = 'headers')}>Headers</button>
          <button class="v" class:on={rview === 'sent'} onclick={() => (rview = 'sent')}>Sent</button>
          <span class="grow"></span>
          <span class="chip {res.status >= 400 || res.error ? 'e-red' : 'e-green'}">{res.status ? res.statusText : 'Failed'}</span><span class="soft cut info">{took(res.ms)}, {size(res.size)}</span>
          {#if past.length > 1}<select aria-label="Earlier answers" onchange={(e) => { const h = past.find((h) => h.id === +e.currentTarget.value); if (h) show(h.result) }}>{#each past as h}<option value={h.id}>{new Date(h.time).toLocaleTimeString('en-GB')} {h.result.status || 'failed'}</option>{/each}</select>{/if}
          <button class="bare icon" title="Copy the response" aria-label="Copy the response" onclick={async () => { await copyText(shown); say('Response copied') }}><Icon name="copy" /></button>
          <Menu label="More for the response" items={[...(res.status ? [{ name: 'Use in a mock', go: toMock }] : []), { name: 'Show as received', on: raw, go: () => { raw = !raw; show(res!) } }]} />
        {:else}<span class="soft">Response</span>{/if}
      </div>
      {#if token}<p class="note soft">Waiting for an answer…</p>
      {:else if !res}<p class="note soft">Press Send or Ctrl+Enter. The answer appears here.</p>
      {:else}
        {#if res.error}<p class="note bad" role="alert">{res.error}</p>{/if}
        {#if res.binary}<p class="note soft">This answer is not text. It is shown as Base64.</p>{/if}
        {#if res.truncated}<p class="note bad">The answer is larger than 50 MB. Only the first part is shown.</p>{/if}
        {#if rview === 'body'}<Editor value={shown} lang={langOf(shown)} readonly label="Response body" />
        {:else if rview === 'headers'}<Pairs items={res.headers} what="header" readonly />
        {:else}<p class="note mono cut">{res.method} {res.url}</p><Pairs items={res.sentHeaders} what="header" readonly /><Editor value={res.sentBody} lang={langOf(res.sentBody)} readonly label="Sent body" />{/if}
      {/if}
    </section>
  </div>
{/if}

<style>
  .top { padding: 18px var(--pad); display: grid; gap: 10px; border-bottom: 1px solid var(--line); background: var(--surface); }
  .split { flex: 1; min-height: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 20px; padding: 20px var(--pad) 24px; background: var(--canvas); }
  section { display: flex; flex-direction: column; min-height: 0; min-width: 0; background: var(--surface); border: 1px solid var(--line); border-radius: 13px; box-shadow: var(--shadow); overflow: hidden; }
  h3 { font-size: 13px; margin: 12px 14px 0; }
  .note { margin: 0; padding: 10px 14px; white-space: pre-wrap; } .note.cut { white-space: nowrap; }
  .info { margin: 0 4px 0 6px; } .views select { padding: 2px 4px; }
  .form { align-content: start; }
</style>
