<script lang="ts">
  import { onMount } from 'svelte'
  import { api, onTraffic, type Entry } from '../lib/api'
  import { app, attempt, open } from '../lib/state.svelte'
  import { langOf, pretty, took } from '../lib/format'
  import Editor from './Editor.svelte'
  let shown = $state(true), q = $state('')
  let list = $state.raw<Entry[]>([])
  let sel = $state<Entry | null>(null)
  let side = $state('body')
  // Many calls can arrive at once, so the list is redrawn at most once per frame.
  let queue: Entry[] = [], due = false
  onMount(() => {
    api.Traffic().then((l) => (list = l.reverse()))
    return onTraffic((e) => { queue.push(e); if (!due) { due = true; setTimeout(() => { due = false; list = [...queue.reverse(), ...list].slice(0, 300); queue = [] }, 60) } })
  })
  const pick = async (e: Entry) => { const x = await attempt(() => api.TrafficEntry(e.id)); if (x) { sel = x; shown = true } }
  const nice = (s: string) => { try { return pretty(s) } catch { return s } }
  const rows = $derived.by(() => { const w = q.toLowerCase().split(/\s+/).filter(Boolean); return w.length ? list.filter((e) => { const t = [e.status, e.mock, e.error, e.response, e.operation].join(' ').toLowerCase(); return w.every((x) => t.includes(x)) }) : list })
  const pid = (e: Entry) => app.projects.find((p) => p.mocks.some((m) => m.id === e.mockId))?.id
</script>

<div class="top row"><button class="bare" aria-expanded={shown} onclick={() => (shown = !shown)}><span class="soft">{shown ? '▾' : '▸'}</span> <b>Mock calls</b> {#if list.length}<span class="soft">{list.length}</span>{/if}</button><span class="grow"></span>{#if list.length}{#if shown}<input type="search" aria-label="Filter calls" placeholder="Filter calls" bind:value={q} />{/if}<button class="bare" onclick={async () => { await api.ClearTraffic(); list = []; sel = null }}>Clear</button>{/if}</div>
{#if shown}
  <div class="area" class:two={sel}>
    <div class="scroll">
      {#each rows as e (e.id)}
        <button class="call" class:on={sel?.id === e.id} onclick={() => pick(e)}><span class="soft t">{new Date(e.time).toLocaleTimeString('en-GB')}</span><span class="st"><span class="chip {e.error || e.status >= 400 ? 'e-red' : 'e-green'}">{e.status}</span></span><span class="cut w">{e.mock || 'Mock'}</span><span class="cut grow">{e.error || e.response || e.operation}</span><span class="soft">{took(e.ms)}</span></button>
      {:else}<p class="soft">{list.length ? 'No call matches.' : 'Calls to your running mocks appear here.'}</p>{/each}
    </div>
    {#if sel}
      <div class="pane det">
        <div class="views"><button class="v" class:on={side === 'body'} onclick={() => (side = 'body')}>Received</button><button class="v" class:on={side === 'reply'} onclick={() => (side = 'reply')}>Answered</button><button class="v" class:on={side === 'more'} onclick={() => (side = 'more')}>Details{sel.notes?.length ? ` (${sel.notes.length})` : ''}</button><span class="grow"></span>{#if sel.opId && pid(sel)}<button class="bare" onclick={() => open('mock', pid(sel!)!, sel!.mockId, { op: sel!.opId, resp: sel!.response })}>Open response</button>{/if}<button class="bare" onclick={() => (sel = null)}>Close</button></div>
        {#if side === 'more'}<div class="scroll more"><p class="mono">{sel.method} {sel.url} from {sel.from}</p>{#if sel.error}<p class="bad">{sel.error}</p>{/if}{#each sel.notes ?? [] as n}<p>{n}</p>{/each}{#each sel.headers ?? [] as h}<p class="mono"><b>{h.name}</b>: {h.value}</p>{/each}</div>
        {:else}{@const s = nice((side === 'body' ? sel.body : sel.reply) ?? '')}<Editor value={s} lang={langOf(s)} readonly label={side === 'body' ? 'Received body' : 'Answered body'} />{/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .top { border-top: 1px solid var(--line); padding: 3px 8px; min-height: 34px; } .top input { padding: 2px 8px; width: 190px; }
  .area { height: 210px; display: grid; grid-template-columns: 1fr; background: var(--paper); border-top: 1px solid var(--line); } .area.two { grid-template-columns: minmax(300px, 2fr) 3fr; }
  .area > * { min-height: 0; min-width: 0; height: 100%; } .det { border-left: 1px solid var(--line); }
  .call { display: flex; justify-content: flex-start; gap: 12px; width: 100%; border: 0; border-bottom: 1px solid var(--thin); background: none; border-radius: 0; text-align: left; padding: 4px 14px; } .call:hover { background: var(--hover); } .call.on { background: var(--pick); }
  .t, .st { font-variant-numeric: tabular-nums; } .st { width: 40px; } .w { width: 32%; } p { margin: 8px 14px; } .more p { margin: 4px 14px; word-break: break-all; user-select: text; }
</style>
