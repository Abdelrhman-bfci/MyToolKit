<script module lang="ts">
  // Columns hidden by the user, kept while the app runs for results with the same columns.
  const hiddenBy = new Map<string, string[]>()
</script>

<script lang="ts">
  import { api, copyText, type Change, type SqlResult } from '../lib/api'
  import { say } from '../lib/state.svelte'
  type V = string | null
  let { session, res, more, onsave, ondirty, sort, onsort }: { session: string; sort?: { name: string; down: boolean } | null; onsort?: (name: string) => void; res: SqlResult; more: () => Promise<void>; onsave: (c: Change[]) => Promise<boolean>; ondirty: (n: number) => void } = $props()

  const H = 28
  let top = $state(0), height = $state(300), host = $state<HTMLDivElement>()
  let loading = $state(false), saving = $state(false)
  let widths = $state<number[]>([])
  let cur = $state<[number, number] | null>(null)
  let picked = $state<[number, number] | null>(null) // first and last picked row
  let typing = $state<{ r: number; c: number; text: string } | null>(null)
  let big = $state<{ r: number; c: number; text: string } | null>(null)
  let edits = $state<Record<number, Record<number, V>>>({})
  let gone = $state<Record<number, boolean>>({})
  let added = $state<Record<number, V>[]>([])
  const sign = res.columns.map((c) => c.name).join('|')
  let hidden = $state<string[]>(hiddenBy.get(sign) ?? [])
  const vis = $derived(res.columns.map((_, i) => i).filter((i) => !hidden.includes(res.columns[i].name)))
  let choosing = $state(false), look = $state(''), single = $state(false), lookRow = $state('')
  const has = (n: string, q: string) => n.toLowerCase().includes(q.trim().toLowerCase())
  function hide(names: string[], off: boolean) { hidden = off ? [...new Set([...hidden, ...names])] : hidden.filter((h) => !names.includes(h)); if (hidden.length >= res.columns.length) hidden = hidden.slice(1); hiddenBy.set(sign, $state.snapshot(hidden)) }
  function jump(i: number) {
    hide([res.columns[i].name], false)
    choosing = false
    cur = [cur?.[0] ?? 0, i]; picked = null
    setTimeout(() => { host!.scrollLeft = Math.max(0, vis.slice(0, vis.indexOf(i)).reduce((a, k) => a + widths[k], 0) - 120); host!.focus() })
  }
  export const columns = () => { look = ''; choosing = true }
  export const oneRow = () => { if (total) { cur ??= [0, vis[0]]; lookRow = ''; single = true } }
  export const hiddenCount = () => hidden.length
  /** Goes to the next loaded cell that holds the text. */
  export function find(t: string) {
    const q = t.trim().toLowerCase(), n = vis.length
    if (!q || !total) return
    const at = cur ? cur[0] * n + Math.max(0, vis.indexOf(cur[1])) : -1
    for (let k = 1; k <= total * n; k++) {
      const p = (at + k) % (total * n), r = Math.floor(p / n), c = vis[p % n]
      if ((value(r, c) ?? '').toLowerCase().includes(q)) { cur = [r, c]; picked = null; show(r); setTimeout(() => host?.querySelector('.cur')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }), 30); return }
    }
    say('Not found in the loaded rows')
  }
  // A date column without any time in its first rows is shown without 00:00:00. Copying and editing use the full value.
  const days = new Set(res.columns.flatMap((c, i) => (c.type.startsWith('DATE') && res.rows.slice(0, 200).every((r) => r[i] == null || r[i]!.endsWith(' 00:00:00')) ? [i] : [])))
  const brief = (v: string, i: number) => (days.has(i) && v.endsWith(' 00:00:00') ? v.slice(0, -9) : v.length > 300 ? v.slice(0, 300) : v)
  const can = $derived(!!res.table && !!res.rowIds)
  const total = $derived(res.rows.length + added.length)
  const count = $derived(Object.keys(edits).length + Object.values(gone).filter(Boolean).length + added.length)
  $effect(() => ondirty(count))
  const cuts = $derived(new Set((res.cut ?? []).map(([r, c]) => r + ':' + c)))

  $effect.pre(() => {
    if (widths.length === res.columns.length) return
    widths = res.columns.map((c, i) => Math.min(340, Math.max(64, 34 + 7.4 * Math.max(c.name.length, ...res.rows.slice(0, 60).map((r) => Math.min(60, brief(r[i] ?? '', i).length))))))
  })
  const gutter = $derived(18 + 8 * String(total).length)
  const wide = $derived(vis.reduce((a, i) => a + widths[i], gutter))
  const from = $derived(Math.max(0, Math.floor(top / H) - 6))
  const to = $derived(Math.min(total, Math.ceil((top + height) / H) + 6))
  const isNew = (r: number) => r >= res.rows.length
  const value = (r: number, c: number): V | undefined => (isNew(r) ? added[r - res.rows.length]?.[c] : edits[r] && c in edits[r] ? edits[r][c] : res.rows[r][c])
  const changed = (r: number, c: number) => (isNew(r) ? added[r - res.rows.length][c] !== undefined : !!edits[r] && c in edits[r])
  const editable = (r: number, c: number) => can && !saving && !res.columns[c].fixed && !cuts.has(r + ':' + c) && !gone[r]

  async function near() {
    if (loading || !res.more || !host || top + height < res.rows.length * H - 40 * H) return
    loading = true
    await more()
    loading = false
  }
  $effect(() => { top; height; res.rows.length; near() })

  function put(r: number, c: number, v: V) {
    if (isNew(r)) { added[r - res.rows.length][c] = v; return }
    if (v === res.rows[r][c]) { if (edits[r]) { delete edits[r][c]; if (!Object.keys(edits[r]).length) delete edits[r] } }
    else (edits[r] ??= {})[c] = v
  }
  /** Long texts come with only their beginning. This reads the rest, and is true when the value is complete. */
  let reading = false
  async function whole(r: number, c: number): Promise<boolean> {
    if (!cuts.has(r + ':' + c)) return true
    const id = res.rowIds?.[r]
    if (!res.source || !id || reading) return false
    reading = true
    try {
      const t = await api.ReadText(session, res.source[0], res.source[1], res.columns[c].name, id)
      res.rows[r][c] = t
      res.cut = res.cut!.filter(([a, b]) => a !== r || b !== c)
      return true
    } catch (e: any) { say(String(e?.message ?? e), true); return false } finally { reading = false }
  }
  async function edit(r: number, c: number, first?: string) {
    if (first === undefined && cuts.has(r + ':' + c) && !(await whole(r, c)) && res.source) return
    const v = value(r, c) ?? ''
    if (first === undefined && (!editable(r, c) || v.length > 200 || v.includes('\n'))) { big = { r, c, text: v }; return }
    if (editable(r, c)) typing = { r, c, text: first ?? v }
  }
  function keep(b: { r: number; c: number; text: string }) {
    const old = value(b.r, b.c) ?? ''
    // A text box drops the \r of Windows line ends; put them back when the value had them.
    const t = old.includes('\r\n') ? b.text.replace(/\r?\n/g, '\r\n') : b.text
    if (t !== old) put(b.r, b.c, t === '' ? null : t)
    big = null
  }
  function finish(keep: boolean) {
    const t = typing
    typing = null
    // An empty text is null in Oracle. A cell that was null and stays empty is not a change.
    if (t && keep && !((value(t.r, t.c) ?? '') === t.text)) put(t.r, t.c, t.text === '' ? null : t.text)
    host?.focus()
  }
  export function addRow() { added.push({}); const r = total - 1; cur = [r, Math.max(0, res.columns.findIndex((c) => !c.fixed))]; picked = null; setTimeout(() => show(r)) }
  export function removeRows() {
    const [a, b] = span()
    if (a < 0) return
    for (let r = b; r >= a; r--) {
      if (isNew(r)) added.splice(r - res.rows.length, 1)
      else { gone[r] = !gone[r]; delete edits[r] }
    }
    if (b >= res.rows.length) { cur = null; picked = null }
  }
  export function discard() { edits = {}; gone = {}; added = []; typing = null }
  export async function save() {
    if (typing) finish(true)
    const names = res.columns.map((c) => c.name)
    const row = (o: Record<number, V>) => Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined).map(([c, v]) => [names[+c], v]))
    const out: Change[] = []
    for (const [r, g] of Object.entries(gone)) if (g) out.push({ action: 'delete', rowId: res.rowIds![+r], values: {}, old: row(Object.fromEntries(res.rows[+r].map((v, c) => [c, v] as const).filter(([c]) => !cuts.has(r + ':' + c)))) })
    for (const [r, e] of Object.entries(edits)) out.push({ action: 'update', rowId: res.rowIds![+r], values: row($state.snapshot(e)), old: row(Object.fromEntries(Object.keys(e).map((c) => [c, res.rows[+r][+c]]))) })
    for (const a of added) out.push({ action: 'insert', rowId: '', values: row($state.snapshot(a)), old: {} })
    saving = true
    const ok = await onsave(out)
    saving = false
    if (ok) discard()
  }

  const span = (): [number, number] => (picked ? [Math.min(...picked), Math.max(...picked)] : cur ? [cur[0], cur[0]] : [-1, -1])
  function show(r: number) {
    if (!host) return
    if (r * H < host.scrollTop) host.scrollTop = r * H
    else if ((r + 2) * H > host.scrollTop + host.clientHeight - 14) host.scrollTop = (r + 2) * H - host.clientHeight + 14
  }
  async function copy() {
    if (picked) {
      const [a, b] = span()
      const cell = (v: V | undefined) => (v == null ? '' : /[\t\n"]/.test(v) ? '"' + v.replaceAll('"', '""') + '"' : v)
      const rows = [vis.map((i) => res.columns[i].name)]
      for (let r = a; r <= b; r++) rows.push(vis.map((c) => cell(value(r, c))))
      await copyText(rows.map((r) => r.join('\t')).join('\r\n'))
      say(`${b - a + 1} row(s) copied with column names${vis.some((c) => { for (let r = a; r <= b; r++) if (cuts.has(r + ':' + c)) return true; return false }) ? '. Long texts are shortened, export the rows to get all of them' : ''}`)
    } else if (cur) { const all = await whole(cur[0], cur[1]); if (!all && res.source) return; await copyText(value(cur[0], cur[1]) ?? ''); say(all ? 'Value copied' : 'Only the beginning of this long text was copied') }
  }
  function keys(e: KeyboardEvent) {
    if (typing || big || choosing || single) return
    if (e.ctrlKey && e.key.toLowerCase() === 'c') { e.preventDefault(); copy(); return }
    if (!cur || e.ctrlKey || e.altKey) return
    let [r, c] = cur
    const page = Math.floor(height / H) - 2
    const step: Record<string, [number, number]> = { ArrowDown: [1, 0], ArrowUp: [-1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1], PageDown: [page, 0], PageUp: [-page, 0], Home: [0, -res.columns.length], End: [0, res.columns.length] }
    if (step[e.key]) {
      e.preventDefault()
      r = Math.max(0, Math.min(total - 1, r + step[e.key][0])); c = vis[Math.max(0, Math.min(vis.length - 1, vis.indexOf(c) + step[e.key][1]))]
      cur = [r, c]; picked = null; show(r)
      host?.querySelector(`[data-c="${c}"]`)?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    } else if (e.key === 'Enter' || e.key === 'F2') { e.preventDefault(); edit(r, c) }
    else if (e.key === 'Delete' && editable(r, c)) { e.preventDefault(); put(r, c, null) }
    else if (e.key.length === 1 && editable(r, c)) { e.preventDefault(); edit(r, c, e.key) }
  }
  function pickRow(e: MouseEvent, r: number) { picked = e.shiftKey && picked ? [picked[0], r] : [r, r]; cur = [r, cur?.[1] ?? 0]; host?.focus() }
  function resize(e: PointerEvent, i: number) {
    e.preventDefault()
    const x = e.clientX, w = widths[i], el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    el.onpointermove = (m) => (widths[i] = Math.max(40, w + m.clientX - x))
    el.onpointerup = () => (el.onpointermove = null)
  }
  const focus = (n: HTMLInputElement) => { n.focus(); if (typing && typing.text.length !== 1) n.select() }
  const modal = (n: HTMLDialogElement) => { n.showModal() }
  const inPick = (r: number) => { const [a, b] = span(); return !!picked && r >= a && r <= b }
</script>

<div class="grid" role="grid" tabindex="0" aria-label="Result" aria-rowcount={total} bind:this={host} bind:clientHeight={height} onscroll={() => (top = host!.scrollTop)} onkeydown={keys}>
  <div class="head" style="width:{wide}px"><span class="no" style="width:{gutter}px"></span>{#each vis as i (i)}{@const c = res.columns[i]}<span class="cell" class:r={c.right} role="columnheader" title="{c.name}, {c.type}{c.notNull ? ', not null' : ''}" style="width:{widths[i]}px">{#if onsort}<button class="cut by" onclick={() => onsort(c.name)}>{c.name}{sort?.name === c.name ? (sort.down ? ' ▾' : ' ▴') : ''}</button>{:else}<span class="cut">{c.name}</span>{/if}<i role="presentation" onpointerdown={(e) => resize(e, i)}></i></span>{/each}</div>
  <div class="body" style="height:{total * H}px;width:{wide}px">
    {#each { length: Math.max(0, to - from) } as _, k (from + k)}
      {@const r = from + k}
      <div class="line" role="row" class:gone={gone[r]} class:new={isNew(r)} class:pick={inPick(r)} style="top:{r * H}px">
        <button class="no" tabindex="-1" style="width:{gutter}px" onclick={(e) => pickRow(e, r)}>{isNew(r) ? '+' : r + 1}</button>
        {#each vis as i (i)}
          {@const c = res.columns[i]}
          {@const v = value(r, i)}
          {#if typing && typing.r === r && typing.c === i}<input class="cell in" aria-label={c.name} style="width:{widths[i]}px" bind:value={() => typing?.text ?? '', (v) => { if (typing) typing.text = v }} use:focus onblur={() => typing && finish(true)} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); finish(true) } else if (e.key === 'Escape') { e.preventDefault(); finish(false) } else if (e.key === 'Tab') { e.preventDefault(); finish(true); cur = [r, vis[Math.min(vis.length - 1, vis.indexOf(i) + 1)]] } e.stopPropagation() }} />
          {:else}<span class="cell cut" role="gridcell" tabindex="-1" data-c={i} class:r={c.right} class:null={v == null} class:ed={changed(r, i)} class:here={cur?.[0] === r} class:cur={cur?.[0] === r && cur[1] === i} style="width:{widths[i]}px" onmousedown={() => { cur = [r, i]; picked = null }} ondblclick={() => edit(r, i)}>{v == null ? (isNew(r) && v === undefined ? '' : 'null') : brief(v, i)}</span>{/if}
        {/each}
      </div>
    {/each}
  </div>
</div>
{#if big}
  {@const b = big}
  <dialog use:modal oncancel={() => (big = null)} aria-label={res.columns[b.c].name}>
    <h2>{res.columns[b.c].name} <span class="soft">{res.columns[b.c].type}</span></h2>
    {#if cuts.has(b.r + ':' + b.c)}<p class="bad">Only the beginning of this text is shown. Export the result to get all of it.</p>{/if}
    <textarea class="mono" aria-label="Value" readonly={!editable(b.r, b.c)} bind:value={big.text}></textarea>
    <div class="row"><button onclick={() => copyText(b.text).then(() => say('Value copied'))}>Copy</button><span class="grow"></span><button onclick={() => (big = null)}>Close</button>
      {#if editable(b.r, b.c)}<button onclick={() => { put(b.r, b.c, null); big = null }}>Set to null</button><button class="main" onclick={() => keep(b)}>Keep</button>{/if}</div>
  </dialog>
{/if}

{#if choosing}
  <dialog use:modal class="small" onclose={() => (choosing = false)} aria-label="Columns">
    <h2>Columns</h2>
    <input type="search" placeholder="Find a column" aria-label="Find a column" bind:value={look} onkeydown={(e) => { if (e.key === 'Enter') { const i = res.columns.findIndex((c) => has(c.name, look)); if (i >= 0) jump(i) } }} />
    <div class="cols">{#each res.columns as c, i}{#if has(c.name, look)}<div class="row"><label class="row grow"><input type="checkbox" checked={!hidden.includes(c.name)} onchange={(e) => hide([c.name], !e.currentTarget.checked)} /><span class="cut">{c.name}</span><span class="soft cut">{c.type}</span></label><button class="bare" onclick={() => jump(i)}>Go to</button></div>{/if}{:else}{/each}</div>
    <div class="row"><button class="bare" onclick={() => hide(res.columns.map((c) => c.name), false)}>Show all</button>{#if look.trim()}<button class="bare" onclick={() => { hidden = res.columns.map((c) => c.name).filter((n) => !has(n, look)); hiddenBy.set(sign, $state.snapshot(hidden)) }}>Show only these</button>{:else}<button class="bare" onclick={() => { const empty = res.columns.filter((_, i) => res.rows.every((r) => r[i] == null)).map((c) => c.name); if (empty.length && empty.length < res.columns.length) hide(empty, true); else say('No column is empty in all loaded rows') }}>Hide empty</button>{/if}<span class="grow"></span><button class="main" onclick={() => (choosing = false)}>Done</button></div>
    <p class="soft">Hidden columns are still part of an export.</p>
  </dialog>
{/if}
{#if single && cur && cur[0] < total}
  {@const r = cur[0]}
  <dialog use:modal onclose={() => (single = false)} aria-label="One row">
    <div class="row top"><h2 class="grow">Row {r + 1}</h2><input type="search" placeholder="Find a column or value" aria-label="Find in this row" bind:value={lookRow} /><button disabled={r === 0} onclick={() => { cur = [r - 1, cur![1]]; show(r - 1) }}>Previous</button><button disabled={r >= total - 1} onclick={() => { cur = [r + 1, cur![1]]; show(r + 1) }}>Next</button></div>
    <div class="cols one">{#each res.columns as c, i}{@const v = value(r, i)}{#if has(c.name + ' ' + (v ?? ''), lookRow)}<b class="cut" title={c.type}>{c.name}</b><button class="val" class:null={v == null} class:ed={changed(r, i)} title="Open the value" onclick={() => { single = false; big = { r, c: i, text: v ?? '' } }}>{v == null ? 'null' : v.slice(0, 400)}</button>{/if}{/each}</div>
    <div class="row"><span class="soft grow">Click a value to open, copy or edit it.</span><button class="main" onclick={() => (single = false)}>Close</button></div>
  </dialog>
{/if}

<style>
  .cols { display: grid; gap: 4px; max-height: 52vh; overflow: auto; margin: 10px 0; } .small { width: 480px; } .small input[type=search] { width: 100%; } .small p { margin: 8px 0 0; }
  .one { grid-template-columns: minmax(120px, 34%) 1fr; gap: 0 12px; align-items: start; } .one b { padding: 5px 0; } .val { border: 0; border-bottom: 1px solid var(--line); border-radius: 0; background: none; text-align: left; white-space: pre-wrap; overflow-wrap: anywhere; min-height: 28px; } .val.ed { background: var(--warn); } .top { margin-bottom: 4px; } .top h2 { margin: 0; }
  .grid { flex: 1; min-height: 0; overflow: auto; background: var(--raise); font-size: 12.5px; outline-offset: -2px; position: relative; }
  .head { position: sticky; top: 0; z-index: 2; display: flex; background: var(--paper); color: var(--soft); font-weight: 600; min-width: 100%; box-shadow: inset 0 -1px var(--line); }
  .cell { flex: none; height: 28px; line-height: 27px; padding: 0 11px; border-bottom: 1px solid var(--thin); white-space: pre; position: relative; }
  .head .cell { display: flex; } .head .cell.r { justify-content: flex-end; } .by { border: 0; background: none; padding: 0; font-weight: 600; display: block; } .by:hover { color: var(--ink); } .head i { position: absolute; right: -3px; top: 0; bottom: 0; width: 7px; cursor: col-resize; z-index: 1; }
  .no { flex: none; position: sticky; left: 0; z-index: 1; height: 28px; border: 0; border-bottom: 1px solid var(--thin); border-radius: 0; background: var(--paper); color: var(--soft); padding: 0 8px; justify-content: flex-end; font-size: 11.5px; font-variant-numeric: tabular-nums; }
  .body { position: relative; min-width: 100%; } .line { position: absolute; left: 0; display: flex; min-width: 100%; } .line:hover, .line .cell.here { background: var(--hover); }
  .r { text-align: right; font-variant-numeric: tabular-nums; } .null { color: var(--soft); font-style: italic; opacity: .75; }
  .line .cell.ed, .line.new .cell { background: var(--warn); } .line.gone .cell { text-decoration: line-through; color: var(--bad); } .line.pick .cell { background: var(--pick); }
  .cell.cur { box-shadow: inset 0 0 0 2px var(--act); } .in { border: 0; border-radius: 0; box-shadow: inset 0 0 0 2px var(--act); }
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 760px; max-width: 92vw; padding: 16px 18px; } dialog::backdrop { background: rgb(10 25 35 / .45); }
  h2 { margin: 0 0 8px; font-size: 15px; } h2 .soft { font-weight: 400; } textarea { width: 100%; height: 46vh; resize: vertical; border: 1px solid var(--line); background: var(--raise); color: var(--ink); padding: 8px; margin-bottom: 10px; }
</style>
