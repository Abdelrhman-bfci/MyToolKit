<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { api, copyText } from '../lib/api'
  import { app, attempt, runners, say, toSheet } from '../lib/state.svelte'
  import { ai, attach, blocks, connHere, inline, isLive, isSql, loadSettings, newQuestion, question, ready, send, suggest, tableNames, type Turn } from '../lib/ai.svelte'
  import Icon from './Icon.svelte'
  let field = $state<HTMLTextAreaElement>(), list = $state<HTMLDivElement>()
  let known = $state(false), now = $state(Date.now()), adding = $state('')
  let preview = $state<{ text: string; hidden: number } | null>(null)
  // settings
  let key = $state(''), models = $state<{ id: string; displayName: string }[]>([]), problem = $state(''), testing = $state(false)

  const conn = $derived(app.conns.find((c) => c.id === ai.cid))
  const live = $derived(isLive(ai.cid))
  const here = $derived(connHere())
  // An empty conversation follows the open tab.
  $effect(() => { if (!ai.turns.length && !ai.busy && !ai.sql && !ai.error && ai.cid !== here) { ai.cid = here; ai.added = []; ai.dropped = [] } })
  const tables = $derived(ai.cid ? [...new Set([...ai.inSql, ...ai.added, ...suggest(ai.cid, ai.text)])].filter((t) => !ai.dropped.includes(t)).slice(0, 12) : [])
  const sheet = $derived(app.tabs.find((t) => t.key === app.active && t.kind === 'sql' && t.pid === ai.cid))
  const quick = $derived(ai.error ? ['Why does this error happen, and how do I fix it?'] : ai.sql ? ['Explain this SQL', 'Find mistakes in this SQL', 'Make this SQL faster'] : [])

  onMount(() => {
    attempt(loadSettings).then(() => { known = true; if (!ai.hasKey) ai.settings = true; tick().then(() => field?.focus()) })
    const t = setInterval(() => (now = Date.now()), 500)
    return () => clearInterval(t)
  })
  $effect(() => { if (ai.settings && ai.hasKey && !models.length) api.TestAIKey('').then((r) => (models = r.models), () => {}) })
  // Any change makes an open preview old.
  $effect(() => { ai.text; ai.sql; ai.error; tables; preview = null })
  $effect(() => { const t = ai.turns.at(-1); t?.text; t?.error; if (list && list.scrollHeight - list.scrollTop - list.clientHeight < 160) tick().then(() => list && (list.scrollTop = list.scrollHeight)) })

  async function saveSettings(e: Event) {
    e.preventDefault()
    if (testing) return
    testing = true; problem = ''
    try {
      const r = await api.TestAIKey(key)
      models = r.models
      if (ai.model && !models.some((m) => m.id === ai.model)) ai.model = ''
      await api.SaveAISettings(key, ai.model)
      key = ''; ai.hasKey = true; ai.settings = false
      say('The key works')
    } catch (e: any) { problem = String(e?.message ?? e) }
    testing = false
  }
  const forget = () => attempt(async () => { await api.ForgetAIKey(); ai.hasKey = false; ai.model = ''; models = []; say('Key removed') })
  function go(text = '') { if (text) ai.text = text; if (!ai.text.trim()) { field?.focus(); return } send(question(tables)); tick().then(() => list && (list.scrollTop = list.scrollHeight)) }
  const look = () => attempt(async () => { if (preview) { preview = null; return } const q = question(tables); await ready(q); preview = await api.AIPreview(q) })
  const fromSheet = () => attempt(async () => { const s = await runners.get(app.active)?.current?.(); if (s) await attach(s); else say('There is no SQL in the sheet', true) })
  function addTable() { const t = adding.trim(); adding = ''; if (t) { const n = /^".*"$/.test(t) ? t : t.toUpperCase(); ai.dropped = ai.dropped.filter((d) => d !== n); ai.added = [...new Set([...ai.added, n])] } }
  const copy = async (s: string) => say((await copyText(s)) ? 'Copied' : 'It was not copied', false)
  const doing = (t: Turn) => ({ starting: 'Starting', thinking: 'Thinking', working: 'Working', writing: 'Writing' })[t.state] ?? 'Working'
  const repair = (c: string[]) => go(`Correct your SQL. The database says: ${c.join('. ')}.`)
  const sec = (ms: number) => (ms / 1000).toFixed(ms < 10000 ? 1 : 0) + ' s'
</script>

<aside class="ai pane" aria-label="AI assistant">
  <header class="bar"><Icon name="ai" /><b>Ask AI</b><span class="soft cut grow">{ai.cid ? 'about ' + (conn?.name ?? '') : ''}</span>
    {#if ai.turns.length}<button class="bare" title="Deletes this conversation, also at Cursor" onclick={() => { newQuestion(); field?.focus() }}>New question</button>{/if}
    <button class="bare" aria-pressed={ai.settings} onclick={() => (ai.settings = !ai.settings)}>Settings</button>
    <button class="bare icon" title="Close. Ctrl+I" aria-label="Close" onclick={() => (ai.open = false)}><Icon name="close" /></button></header>

  {#if ai.settings}
    <form class="scroll set" onsubmit={saveSettings}>
      <label>Cursor key <input type="password" autocomplete="off" bind:value={key} required={!ai.hasKey} placeholder={ai.hasKey ? 'Saved. Type to replace it' : ''} /></label>
      <p class="soft">Create it in the Cursor dashboard under API Keys. It is saved encrypted for your Windows user, and used only with api.cursor.com.</p>
      <label>Model <select bind:value={ai.model}><option value="">Chosen by Cursor</option>{#if ai.model && !models.some((m) => m.id === ai.model)}<option value={ai.model}>{ai.model}</option>{/if}{#each models as m}<option value={m.id}>{m.displayName}</option>{/each}</select></label>
      {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
      <div class="row">{#if ai.hasKey}<button type="button" class="bare danger" onclick={forget}>Remove key</button>{/if}<span class="grow"></span>{#if ai.hasKey}<button type="button" onclick={() => (ai.settings = false)}>Cancel</button>{/if}<button class="main" disabled={testing}>{testing ? 'Testing…' : 'Test and save'}</button></div>
      <h3>What leaves this PC</h3>
      <ul><li>Your question, and the SQL or error you attach</li><li>Names, types, keys and comments of the tables shown under the question</li></ul>
      <h3>What does not</h3>
      <ul><li>Rows, passwords and connection addresses are never added</li><li>Values in 'single quotes', e-mail addresses and numbers of 6 digits or more are replaced first, and put back in the answer here</li><li>Nothing is sent for connections marked as Production</li></ul>
      <p class="soft">Names of people in your own sentences are not recognised. Leave them out, or put them in single quotes. Conversations are deleted at Cursor when you start a new question or close the program.</p>
    </form>
  {:else}
    <div class="scroll talk" bind:this={list} aria-live="polite">
      {#each ai.turns as t, k}
        <div class="q" dir="auto">{t.question}{#if t.with}<small class="soft">with {t.with}</small>{/if}</div>
        <div class="a">
          {#each blocks(t.text) as b, i}
            {#if b.code}
              <div class="code"><pre class="mono" dir="ltr">{b.text}</pre>
                <div class="row">{#if isSql(b) && ai.cid}<button class="bare" disabled={!!t.state} title="Adds it at the end of the sheet. It is not run" onclick={() => toSheet(ai.cid, b.text, false)}><Icon name="pen" />Put in sheet</button>{/if}<button class="bare" onclick={() => copy(b.text)}><Icon name="copy" />Copy</button><span class="grow"></span>
                  {#if t.checks[i] && !t.checks[i].length}<span class="good">Tables and columns exist</span>{/if}</div>
                {#if t.checks[i]?.length}<div class="wrong"><ul>{#each t.checks[i] as c}<li>{c}</li>{/each}</ul>{#if k === ai.turns.length - 1 && !ai.busy}<button onclick={() => repair(t.checks[i])}>Ask for a correction</button>{/if}</div>{/if}
              </div>
            {:else}<p dir="auto">{#each inline(b.text) as s}{#if s.kind === 'b'}<b>{s.text}</b>{:else if s.kind === 'code'}<code>{s.text}</code>{:else}{s.text}{/if}{/each}</p>{/if}
          {/each}
          {#if t.error}<p class="bad" role="alert">{t.error}</p>{/if}
          {#if t.state}<p class="soft">{doing(t)}, {Math.max(0, Math.round((now - t.began) / 1000))} s</p>
          {:else if t.sent}<details><summary class="soft">{t.stopped ? 'Stopped. ' : t.firstMs ? `First word after ${sec(t.firstMs)}, done in ${sec(t.ms)}. ` : ''}What was sent</summary><pre class="mono sent">{t.sent}</pre></details>{:else if t.stopped}<p class="soft">Stopped before anything was sent</p>{/if}
        </div>
      {:else}
        {#if live}<div class="hint"><b>Off for Production</b><p class="soft">{conn?.name} is marked as Production, so nothing about it is sent. Open a local or test connection to ask.</p></div>
        {:else}<div class="hint"><p class="soft">{ai.cid ? 'Say what you want to know from the database, in Arabic or English. The SQL comes back here and you decide whether to run it.' : 'Ask a general question. Open a connection to ask about its tables.'}</p></div>{/if}
      {/each}
    </div>
    <form class="ask" onsubmit={(e) => { e.preventDefault(); go() }}>
      {#if ai.sql || ai.error || tables.length}
        <div class="chips">
          {#if ai.sql}<span class="tag" title={ai.sql}><Icon name="code" /><span class="cut">SQL: {ai.sql.replace(/\s+/g, ' ')}</span><button type="button" aria-label="Take off the SQL" onclick={() => attach('')}><Icon name="close" /></button></span>{/if}
          {#if ai.error}<span class="tag" title={ai.error}><Icon name="time" /><span class="cut">{ai.error}</span><button type="button" aria-label="Take off the error" onclick={() => (ai.error = '')}><Icon name="close" /></button></span>{/if}
          {#each tables as t (t)}<span class="tag"><Icon name="table" /><span class="cut">{t}</span><button type="button" aria-label="Take off {t}" onclick={() => { ai.dropped = [...ai.dropped, t]; ai.added = ai.added.filter((a) => a !== t) }}><Icon name="close" /></button></span>{/each}
        </div>
      {/if}
      {#if quick.length && !ai.text && !ai.busy && !live}<div class="chips">{#each quick as q}<button type="button" onclick={() => (ai.text = q)}>{q}</button>{/each}</div>{/if}
      {#if preview}<div class="see"><span class="soft">This is the whole text that will be sent{preview.hidden ? `. ${preview.hidden} value${preview.hidden > 1 ? 's are' : ' is'} hidden` : ''}</span><pre class="mono sent">{preview.text}</pre></div>{/if}
      <textarea bind:this={field} dir="auto" rows="3" aria-label="Question" placeholder={ai.turns.length ? 'Ask more about this' : 'Ask a question'} bind:value={ai.text} disabled={live}
        onkeydown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); go() } }}></textarea>
      <div class="row">
        {#if ai.cid && !live}
          <input class="add mono" list="ai-tables" aria-label="Add a table" placeholder="Add a table" bind:value={adding} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addTable() } }} onchange={addTable} /><datalist id="ai-tables">{#each tableNames(ai.cid).slice(0, 3000) as t}<option value={t}></option>{/each}</datalist>
          {#if sheet && !ai.sql}<button type="button" class="bare" title="The selection, or the statement at the cursor" onclick={fromSheet}>Attach SQL</button>{/if}
        {/if}
        <span class="grow"></span>
        <button type="button" class="bare" aria-pressed={!!preview} disabled={live || ai.busy || !ai.text.trim()} title="Shows the exact text before it is sent" onclick={look}>Preview</button>
        {#if ai.busy}<button type="button" onclick={() => api.StopAI(ai.chat)}><Icon name="stop" />Stop</button>
        {:else}<button class="main" disabled={live || !known || !ai.hasKey || !ai.text.trim()}>Ask</button>{/if}
      </div>
    </form>
  {/if}
</aside>

<style>
  .ai { border-left: 1px solid var(--line); background: var(--paper); } .bar { gap: 6px; padding-right: 6px; } .bar > :global(svg) { color: var(--act); }
  .set { padding: 14px 16px; display: grid; gap: 10px; align-content: start; } .set label { display: grid; gap: 4px; } .set p, .set h3, .set ul { margin: 0; } .set h3 { font-size: 13px; margin-top: 8px; } ul { padding-left: 18px; }
  .talk { padding: 12px 14px; } .talk * { user-select: text; } .talk button { user-select: none; }
  .q { background: var(--pick); border-radius: 8px; padding: 7px 11px; margin: 0 0 10px 28px; white-space: pre-wrap; overflow-wrap: anywhere; } .q small { display: block; }
  .a { margin-bottom: 18px; } .a p { margin: 0 0 8px; white-space: pre-wrap; overflow-wrap: anywhere; } code { font: 12px var(--code); background: var(--board); border-radius: 4px; padding: 0 4px; unicode-bidi: isolate; }
  .code { border: 1px solid var(--line); border-radius: 8px; background: var(--raise); margin: 0 0 10px; overflow: hidden; } .code pre { margin: 0; padding: 9px 11px; overflow-x: auto; line-height: 1.5; } .code .row { border-top: 1px solid var(--thin); padding: 2px 8px 2px 3px; gap: 2px; }
  .good { color: var(--run); font-size: 12px; } .wrong { background: var(--warn); padding: 7px 10px; } .wrong ul { margin: 0 0 6px; }
  details { font-size: 12px; } summary { cursor: pointer; } .sent { white-space: pre-wrap; overflow-wrap: anywhere; margin: 6px 0 0; background: var(--raise); border: 1px solid var(--line); border-radius: 6px; padding: 8px; max-height: 34vh; overflow: auto; }
  .hint { padding: 8px 2px; } .hint p { margin: 4px 0; }
  .ask { border-top: 1px solid var(--line); padding: 10px 12px; display: grid; gap: 8px; background: var(--board); } .ask > * { min-width: 0; }
  textarea { font: inherit; color: inherit; width: 100%; resize: vertical; min-height: 58px; max-height: 40vh; border: 1px solid var(--line); border-radius: 6px; background: var(--raise); padding: 7px 9px; } textarea::placeholder { color: var(--soft); }
  .add { width: 120px; } .chips { display: flex; flex-wrap: wrap; gap: 5px; max-height: 110px; overflow: auto; } .chips > button { font-size: 12px; padding: 3px 9px; }
  .tag { display: inline-flex; align-items: center; gap: 5px; max-width: 100%; min-width: 0; border: 1px solid var(--line); border-radius: 6px; background: var(--raise); padding: 1px 2px 1px 7px; font-size: 12px; } .tag > :global(svg) { width: 13px; height: 13px; color: var(--soft); } .tag button { border: 0; background: none; padding: 4px; } .tag button :global(svg) { width: 10px; height: 10px; }
  [aria-pressed='true'] { background: var(--pick); }
</style>
