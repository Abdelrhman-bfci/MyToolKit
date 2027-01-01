<script lang="ts">
  import { app, envOf, keep, kept, newSheet, open } from '../lib/state.svelte'
  import type { Conn } from '../lib/api'
  import Icon from './Icon.svelte'
  import Objects from './Objects.svelte'
  let q = $state(''), favs = $state<string[]>(kept('favs', []))
  const where = (c: Conn) => `${c.user}@${c.host}${c.port === 1521 ? '' : ':' + c.port}/${c.sid || c.service}`
  // The objects of the connection whose tab is open. The list stays when another part of the app is used.
  let cid = $state('')
  $effect(() => { const p = app.tabs.find((t) => t.key === app.active)?.pid; if (p && app.conns.some((c) => c.id === p)) cid = p; else if (cid && !app.tabs.some((t) => t.pid === cid)) cid = '' })
  let wide = $state<boolean | null>(null) // null: open until a connection is used
  const all = $derived(wide ?? !cid)
  const list = $derived(app.conns.filter((c) => (c.name + ' ' + where(c)).toLowerCase().includes(q.toLowerCase())))
  // Favourites, and what is in use now.
  const near = $derived(app.conns.filter((c) => favs.includes(c.id) || app.tabs.some((t) => t.pid === c.id)))
  const live = (id: string) => app.tabs.some((t) => t.pid === id && t.live)
  function star(id: string) { favs = favs.includes(id) ? favs.filter((f) => f !== id) : [...favs, id]; keep('favs', favs) }
</script>

{#snippet item(c: Conn)}
  <div class="it" class:on={cid === c.id}>
    <button class="face" title={where(c)} onclick={() => open('sql', c.id, c.id + '#1')}><span class="dot" class:live={live(c.id)}></span><span class="cut">{c.name}</span><small class="cut">{#if envOf(c)}<span class="chip e-{c.color}">{envOf(c)}</span>{:else}{c.host}{/if}</small></button>
    <span class="acts"><button title="Open another sheet with its own session" onclick={() => newSheet(c.id)}>New sheet</button><button onclick={() => (app.dialog = { kind: 'conn', data: { ...c } })}>Edit</button><button class="star" class:lit={favs.includes(c.id)} title={favs.includes(c.id) ? 'Remove from favourites' : 'Add to favourites'} aria-label="Favourite" aria-pressed={favs.includes(c.id)} onclick={() => star(c.id)}><Icon name="star" /></button></span>
  </div>
{/snippet}

{#if near.length}<h3>Favourites and open</h3><div class="near scroll">{#each near as c (c.id)}{@render item(c)}{/each}</div>{/if}
<h3>All connections <span>{app.conns.length}</span>{#if cid}<button class="bare" aria-expanded={all} onclick={() => (wide = !all)}>{all ? 'Hide' : 'Show'}</button>{/if}</h3>
{#if all}
  <div class="find"><input type="search" placeholder="Name, host or schema" aria-label="Find a connection" bind:value={q} /></div>
  <div class="scroll list" class:half={!!cid}>
    {#each list as c (c.id)}{@render item(c)}{:else}<p class="soft">{q ? 'No connection matches.' : 'No connections yet. Import them from SQL Developer or add one.'}</p>{/each}
  </div>
{/if}
{#if cid}{#key cid}<Objects {cid} />{/key}{/if}

<style>
  .near { flex: 0 1 auto; max-height: 24%; min-height: 34px; } .find { padding: 2px 8px 5px; } .find input { width: 100%; } .list { padding-bottom: 10px; } .half { flex: 0 1 auto; max-height: 30%; } p { margin: 6px 12px; }
  small { max-width: 60%; } .star { padding: 2px 4px; color: var(--soft); } .star.lit :global(svg) { fill: var(--amber); color: var(--amber); }
</style>
