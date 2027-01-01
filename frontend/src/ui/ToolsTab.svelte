<script lang="ts">
  import { api, copyText } from '../lib/api'
  import { app, attempt, runners, say, tools } from '../lib/state.svelte'
  import { ago, asText, bytes64, compare, detect, encode64, readJwt, readTime, tidy, toB64, toIn, TOOLS, urlDecode, urlEncode, wall, ZONE, zoneName, type Line } from '../lib/tools'
  import Icon from './Icon.svelte'
  const tool = $derived(TOOLS.find((t) => t.id === tools.id)!)
  let file = $state<{ name: string; bytes: Uint8Array } | null>(null), over = $state(false)
  let now = $state(Date.now()), only = $state(false)
  $effect(() => { if (tools.id !== 'time' && tools.id !== 'jwt') return; now = Date.now(); const t = setInterval(() => (now = Date.now()), 1000); return () => clearInterval(t) })
  $effect(() => { if (tools.id !== 'base64') file = null })

  interface Out { text: string; note: string; bad: boolean; bytes?: Uint8Array }
  const out = $derived.by((): Out => {
    const s = tools.text, r = (text: string, note = '', bytes?: Uint8Array): Out => ({ text, note, bad: false, bytes })
    try {
      if (tools.id === 'base64' && !tools.back && file) { const t = toB64(file.bytes); return r(tools.safe ? t.replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '') : t, `${file.name}, ${file.bytes.length.toLocaleString('en-US')} bytes`) }
      if (!s.trim()) return r('')
      if (tools.id === 'format') return r(tidy(s, tools.small))
      if (tools.id === 'base64') {
        if (!tools.back) return r(encode64(s, tools.safe))
        const b = bytes64(s), t = asText(b)
        return t === null ? r('', `This is a file of ${b.length.toLocaleString('en-US')} bytes, not text`, b) : r(t, '', b)
      }
      if (tools.id === 'url') return r(tools.back ? urlDecode(s, tools.plus) : urlEncode(s))
      if (tools.id === 'list') { const l = toIn(s, { column: tools.column, text: tools.quotes, once: tools.once }); return r(l.sql, l.count ? `${l.count.toLocaleString('en-US')} value${l.count === 1 ? '' : 's'}${l.dropped ? `, ${l.dropped.toLocaleString('en-US')} repeated ${l.dropped === 1 ? 'one' : 'ones'} left out` : ''}${l.count > 1000 ? ', split because Oracle allows 1,000 in one IN' : ''}` : '') }
      return r('')
    } catch (e: any) { return { text: '', note: e.message, bad: true } }
  })
  const time = $derived.by(() => {
    if (tools.id !== 'time') return null
    try {
      const m = tools.text.trim() ? readTime(tools.text, tools.zone) : { ms: Math.floor(now / 1000) * 1000, read: 'Now' }
      const c = wall(m.ms, ZONE)
      const rows: [string, string, string?][] = [['Cairo', c, zoneName(m.ms, ZONE)], ['UTC', wall(m.ms, 'UTC')], ['ISO', new Date(m.ms).toISOString()], ['Unix seconds', String(Math.floor(m.ms / 1000))], ['Unix milliseconds', String(m.ms)], ['Oracle, Cairo time', `to_date('${c.slice(0, 19)}', 'YYYY-MM-DD HH24:MI:SS')`]]
      return { read: m.read, when: m.read === 'Now' ? '' : ago(m.ms, now), rows, problem: '' }
    } catch (e: any) { return { read: '', when: '', rows: [], problem: e instanceof RangeError ? 'This time is out of range' : e.message } }
  })
  const jwt = $derived.by(() => { if (tools.id !== 'jwt' || !tools.text.trim()) return null; try { return { ...readJwt(tools.text, now), problem: '' } } catch (e: any) { return { header: '', payload: '', times: [], expired: null, problem: e.message as string } } })
  const diff = $derived.by((): { lines: Line[]; problem: string } => {
    if (tools.id !== 'compare' || (!tools.text && !tools.other)) return { lines: [], problem: '' }
    let a = tools.text, b = tools.other, problem = ''
    if (tools.tidy) try { a = a.trim() && tidy(a, false); b = b.trim() && tidy(b, false) } catch (e: any) { problem = `${e.message}, so the texts are compared as they are`; a = tools.text; b = tools.other }
    return { lines: compare(a, b, tools.spaces), problem }
  })
  const changes = $derived(diff.lines.filter((l) => l.kind !== 'same').length)
  // Long equal parts are folded, so the differences are easy to find.
  const rows = $derived.by(() => {
    const l = diff.lines, near = new Uint8Array(l.length)
    l.forEach((x, i) => { if (x.kind !== 'same') near.fill(1, Math.max(0, i - 3), i + 4) })
    const r: (Line | number)[] = []
    for (let i = 0; i < l.length; i++) { if (near[i] || !only) r.push(l[i]); else if (typeof r.at(-1) === 'number') (r[r.length - 1] as number)++; else r.push(1) }
    return r
  })
  const fits = $derived.by(() => { const d = tools.text.length < 2_000_000 && tools.id !== 'compare' ? detect(tools.text) : ''; return d && d !== tools.id && !(d === 'base64' && tools.id === 'url') ? TOOLS.find((t) => t.id === d) : undefined })
  const from = $derived(app.tabs.find((t) => t.key === tools.from))

  const copy = async (s: string) => { const ok = await copyText(s); say(ok ? 'Copied' : 'It was not copied', !ok) }
  async function take(f?: File) {
    if (!f) return
    if (f.size > 20 << 20) { say('Files up to 20 MB can be used here', true); return }
    if (tools.id === 'base64' && !tools.back) { file = { name: f.name, bytes: new Uint8Array(await f.arrayBuffer()) }; return }
    const t = asText(new Uint8Array(await f.arrayBuffer()))
    if (t === null) say('This file is not text', true); else tools.text = t
  }
  const saveBytes = () => attempt(async () => { const m = await api.SaveBytes('decoded.bin', toB64(out.bytes!)); if (m) say('Saved to ' + m) })
  function back() {
    if (!from) return
    const ok = runners.get(from.key)?.replace?.(tools.picked, out.text)
    if (ok) { app.active = from.key; tools.from = '' } else say('The selection in the sheet has changed. Copy the result instead', true)
  }
  const swap = () => { const t = out.text; tools.back = !tools.back; file = null; tools.text = t }
</script>

<div class="tools pane">
  <nav class="side" aria-label="Tools">{#each TOOLS as t}<div class={['it', t.id === tools.id && 'on']}><button class="face" aria-current={t.id === tools.id} onclick={() => (tools.id = t.id)}>{t.name}</button></div>{/each}<p class="soft">These work on this PC. Nothing is sent or saved.</p></nav>
  <section class="pane">
    <header class="bar">
      {#if tools.id === 'format'}<label class="row"><input type="checkbox" bind:checked={tools.small} /> On one line</label>
      {:else if tools.id === 'base64' || tools.id === 'url'}
        <div class="two" role="radiogroup" aria-label="Direction">{#each [[false, 'Encode'], [true, 'Decode']] as [v, n]}<button role="radio" aria-checked={tools.back === v} onclick={() => { tools.back = v as boolean; file = null }}>{n}</button>{/each}</div>
        {#if tools.id === 'base64' && !tools.back}<label class="row"><input type="checkbox" bind:checked={tools.safe} /> For URLs and tokens</label><label class="pickfile">Choose a file<input type="file" onchange={(e) => { take(e.currentTarget.files?.[0]); e.currentTarget.value = '' }} /></label>
        {:else if tools.id === 'url' && tools.back}<label class="row"><input type="checkbox" bind:checked={tools.plus} /> + is a space</label>{/if}
        {#if out.text}<button class="bare" title="Puts the result on the left and turns the direction around" onclick={swap}>Swap</button>{/if}
      {:else if tools.id === 'list'}<input class="mono" aria-label="Column name" placeholder="Column, for example c.id" bind:value={tools.column} /><label class="row"><input type="checkbox" bind:checked={tools.quotes} /> Quotes</label><label class="row"><input type="checkbox" bind:checked={tools.once} /> Each value once</label>
      {:else if tools.id === 'time'}<label class="row">A date without a zone is <select bind:value={tools.zone}><option value={ZONE}>Cairo time</option><option value="UTC">UTC</option></select></label>{#if tools.text}<button class="bare" onclick={() => (tools.text = '')}>Show now</button>{/if}
      {:else if tools.id === 'compare'}<label class="row"><input type="checkbox" bind:checked={tools.tidy} /> Format JSON or XML first</label><label class="row"><input type="checkbox" bind:checked={tools.spaces} /> Ignore spaces</label><label class="row"><input type="checkbox" bind:checked={only} /> Only differences</label>
      {:else}<span class="soft">The signature is not checked, only the content is shown.</span>{/if}
      <span class="grow"></span>
      {#if tools.id !== 'time' && tools.id !== 'jwt' && tools.id !== 'compare'}
        {#if out.bytes && tools.back}<button class="bare" onclick={saveBytes}>Save as file</button>{/if}
        {#if from && (tools.id === 'list' || tools.id === 'format' || tools.id === 'url' || tools.id === 'base64')}<button disabled={!out.text} onclick={back}>Replace in {from.title}</button>{/if}
        <button class="main" disabled={!out.text} onclick={() => copy(out.text)}><Icon name="copy" />Copy result</button>{/if}
    </header>
    {#if fits}<p class="fits">This looks like something for <button class="link" onclick={() => { if (fits.id === 'base64' || fits.id === 'url') tools.back = true; tools.id = fits.id }}>{fits.name}</button></p>{/if}
    <div class={['work', tools.id]} role="presentation" ondragover={(e) => { e.preventDefault(); over = true }} ondragleave={() => (over = false)} ondrop={(e) => { e.preventDefault(); over = false; if (e.dataTransfer?.files.length) take(e.dataTransfer.files[0]); else { const t = e.dataTransfer?.getData('text'); if (t) tools.text = t } }}>
      {#if tools.id === 'time'}<input class="mono big" aria-label="Time" placeholder={tool.hint} bind:value={tools.text} />
      {:else if file}<div class="filebox"><b>{file.name}</b><button onclick={() => (file = null)}>Use text instead</button></div>
      {:else}<textarea class={['mono', over && 'over']} spellcheck="false" aria-label={tool.id === 'compare' ? 'First text' : 'Text'} placeholder={tool.hint} bind:value={tools.text}></textarea>{/if}

      {#if tools.id === 'compare'}<textarea class="mono" spellcheck="false" aria-label="Second text" placeholder="Second text" bind:value={tools.other}></textarea>
        <div class="diff scroll mono">
          {#if diff.problem}<p class="bad">{diff.problem}</p>{/if}
          {#if diff.lines.length}<p class="soft">{changes ? `${changes.toLocaleString('en-US')} different line${changes === 1 ? '' : 's'}` : 'The texts are the same'}</p>
            {#each rows.slice(0, 5000) as l}{#if typeof l === 'number'}<div class="fold soft">{l} equal line{l === 1 ? '' : 's'}</div>{:else}<div class="l {l.kind}"><i>{l.a || ''}</i><i>{l.b || ''}</i><b>{l.kind === 'out' ? '-' : l.kind === 'in' ? '+' : ''}</b><span>{l.text}</span></div>{/if}{/each}
            {#if rows.length > 5000}<p class="soft">Only the first 5,000 lines are shown. Choose "Only differences" to see more.</p>{/if}
          {:else}<p class="soft">Lines only in the first text are red, lines only in the second are green.</p>{/if}
        </div>
      {:else if time}
        {#if time.problem}<p class="bad" role="alert">{time.problem}</p>{:else}<p class="soft">{time.read}{time.when ? `, ${time.when}` : ''}</p>
        <div class="facts">{#each time.rows as [n, v, x]}<span class="soft">{n}</span><span class="mono">{v}{#if x}<span class="soft zone">{x}</span>{/if}</span><button class="bare icon" title="Copy" aria-label="Copy {n}" onclick={() => copy(v)}><Icon name="copy" /></button>{/each}</div>{/if}
      {:else if tools.id === 'jwt'}
        <div class="scroll res">{#if jwt?.problem}<p class="bad" role="alert">{jwt.problem}</p>{:else if jwt}
          {#if jwt.expired !== null}<p><span class="chip {jwt.expired ? 'e-red' : 'e-green'}">{jwt.expired ? 'Expired' : 'Not expired'}</span></p>{:else}<p class="soft">This token has no expiry time.</p>{/if}
          <div class="facts">{#each jwt.times as t}<span class="soft">{t.name}</span><span class="mono">{Number.isFinite(t.ms) && Math.abs(t.ms) < 8e15 ? `${wall(t.ms, ZONE)} Cairo` : 'out of range'}</span><span class="soft">{ago(t.ms, now)}</span>{/each}</div>
          <h3>Content <button class="bare" onclick={() => copy(jwt!.payload)}><Icon name="copy" />Copy</button></h3><pre class="mono">{jwt.payload}</pre><h3>Header</h3><pre class="mono">{jwt.header}</pre>{/if}</div>
      {:else}<div class="pane">{#if out.note}<p class={out.bad ? 'bad' : 'soft'} role={out.bad ? 'alert' : undefined}>{out.note}</p>{/if}<textarea class="mono" readonly aria-label="Result" placeholder="The result shows here" value={out.text}></textarea></div>{/if}
    </div>
  </section>
</div>

<style>
  .tools { flex: 1; display: grid; grid-template-columns: 190px minmax(0, 1fr); } nav { border-right: 1px solid var(--line); padding: 8px 0; background: var(--paper); } nav p { margin: 14px; font-size: 12px; }
  .bar { gap: 12px; flex-wrap: wrap; } .bar input.mono { width: 200px; } .zone { margin-left: 10px; }
  .two { display: flex; } .two button { border-radius: 0; } .two button:first-child { border-radius: 6px 0 0 6px; border-right: 0; } .two button:last-child { border-radius: 0 6px 6px 0; } .two [aria-checked='true'] { background: var(--pick); font-weight: 600; }
  .pickfile { color: var(--act); cursor: pointer; } .pickfile:hover { text-decoration: underline; } .pickfile input { position: absolute; opacity: 0; width: 1px; height: 1px; } .pickfile:focus-within { outline: 2px solid var(--act); outline-offset: 2px; border-radius: 3px; }
  .fits { margin: 0; padding: 6px 14px; background: var(--warn); }
  .work { flex: 1; min-height: 0; display: grid; grid-template-columns: 1fr 1fr; grid-template-rows: minmax(0, 1fr); gap: 10px; padding: 10px; } .work.compare { grid-template-rows: minmax(90px, 30%) minmax(0, 1fr); } .work.time { display: block; padding: 18px 20px; }
  textarea { width: 100%; height: 100%; flex: 1; resize: none; color: inherit; border: 1px solid var(--line); border-radius: 6px; background: var(--raise); padding: 9px 11px; line-height: 1.5; min-height: 0; } textarea[readonly] { background: var(--paper); } textarea::placeholder { color: var(--soft); } .over { border-color: var(--act); background: var(--pick); }
  .pane > p { margin: 0 0 6px; } .big { width: min(420px, 100%); font-size: 15px; padding: 8px 11px; }
  .facts { display: grid; grid-template-columns: max-content max-content max-content; gap: 7px 18px; align-items: center; margin: 12px 0; } .facts .mono { font-size: 13px; user-select: text; }
  .res { padding: 0 4px; } .res p { margin: 0 0 8px; } h3 { font-size: 13px; margin: 14px 0 4px; } pre { margin: 0; padding: 9px 11px; background: var(--raise); border: 1px solid var(--line); border-radius: 6px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  .filebox { display: grid; place-content: center; justify-items: center; gap: 10px; border: 1px solid var(--line); border-radius: 6px; }
  .diff { grid-column: 1 / -1; border: 1px solid var(--line); border-radius: 6px; background: var(--raise); padding: 6px 0; } .diff p { margin: 2px 12px 6px; font-family: var(--ui); }
  .l { display: grid; grid-template-columns: 46px 46px 20px 1fr; } .l i { font-style: normal; color: var(--soft); text-align: right; padding-right: 10px; } .l b { text-align: center; } .l span { white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; padding-right: 10px; }
  .l.out { background: color-mix(in srgb, var(--bad) 14%, transparent); } .l.in { background: color-mix(in srgb, var(--run) 15%, transparent); } .fold { padding: 3px 12px; background: var(--board); font-family: var(--ui); }
</style>
