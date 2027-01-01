<script lang="ts">
  import { onMount } from 'svelte'
  import type { LogCall, LogFlow } from '../lib/api'
  import Icon, { type IconName } from './Icon.svelte'

  // The flow diagram Flowline draws: the caller, the gateway, and every service
  // the request reached, wired by the calls that were logged. Positions come
  // from the layout, so a connector follows its nodes when the window changes.
  let { flow, onpick }: { flow: LogFlow; onpick?: (call: LogCall) => void } = $props()

  type Edge = { from: string; to: string; ms?: number }
  const calls = $derived(flow.integrations ?? [])
  const inbound = $derived(calls.filter((c) => c.caller !== 'Gateway'))
  const outgoing = $derived(calls.filter((c) => c.caller === 'Gateway'))
  const tree = $derived(inbound.length === 1 && inbound[0].service === 'Gateway' && outgoing.length > 0)
  const edges = $derived<Edge[]>(
    tree
      ? [{ from: 'origin', to: 'root', ms: inbound[0]?.duration }, ...outgoing.map((c, i) => ({ from: 'root', to: `dest-${i}`, ms: c.duration }))]
      : calls.flatMap((c, i) => [{ from: `src-${i}`, to: `dst-${i}`, ms: c.duration }]),
  )

  const GLYPH: Record<string, [IconName, string]> = {
    monitor: ['monitor', 'blue'], layers: ['layers', 'violet'], shield: ['shield', 'orange'],
    wallet: ['wallet', 'teal'], switch: ['switch', 'blue'], server: ['server', 'rose'],
  }
  function look(name?: string): [IconName, string] {
    const n = name ?? ''
    if (/client|mcc/i.test(n)) return GLYPH.monitor
    if (/gateway/i.test(n)) return GLYPH.layers
    if (/fraud|risk/i.test(n)) return GLYPH.shield
    if (/wallet|account/i.test(n)) return GLYPH.wallet
    if (/switch/i.test(n)) return GLYPH.switch
    return GLYPH.server
  }
  const short = (name?: string) => (name ?? 'Unknown service').replace(/(Service|Application|App)$/i, '')
  const took = (ms?: number) => (ms == null ? '—' : ms >= 1000 ? `${(ms / 1000).toFixed(2)} s` : `${Math.round(ms)} ms`)
  function stateOf(call: LogCall): 'success' | 'error' | 'partial' {
    if (call.status != null && call.status !== '200') return 'error'
    if (call.request && flow.issues?.some((i) => i.request === call.request)) return 'error'
    return call.complete ? 'success' : 'partial'
  }
  const STATE: Record<string, IconName> = { success: 'check', error: 'alert', partial: 'half' }
  const sub = (call: LogCall) => call.messages?.find((m) => m.kind === 'request')?.code ?? call.messages?.[0]?.code ?? 'request'

  let canvas: HTMLDivElement, graph: HTMLDivElement, wire: SVGSVGElement
  let labels = $state<{ x: number; y: number; text: string; hide: boolean }[]>([])
  let paths = $state<{ d: string; x: number; y: number; end: number; bottom: number }[]>([])

  function node(key: string) { return graph?.querySelector<HTMLElement>(`[data-key="${key}"]`) }
  function draw() {
    if (!graph || !wire) return
    const nextPaths: typeof paths = [], nextLabels: typeof labels = []
    for (const edge of edges) {
      const a = node(edge.from), b = node(edge.to)
      if (!a || !b) continue
      const x = a.offsetLeft + a.offsetWidth, y = a.offsetTop + a.offsetHeight / 2
      const end = b.offsetLeft - 2, bottom = b.offsetTop + b.offsetHeight / 2
      const d = end - x
      nextPaths.push({
        d: `M${x} ${y} C${x + d * 0.32} ${y} ${x + d * 0.18} ${bottom} ${x + d * 0.54} ${bottom} H${end - 3}`,
        x, y, end, bottom,
      })
      const text = took(edge.ms)
      nextLabels.push({ x: x + Math.max(d / 2, Math.min(d - 40, d * 0.65)), y: bottom, text, hide: edge.ms == null })
    }
    paths = nextPaths
    labels = nextLabels
  }
  onMount(() => {
    draw()
    const watch = new ResizeObserver(() => draw())
    if (graph) watch.observe(graph)
    return () => watch.disconnect()
  })
  $effect(() => { void flow; void calls; queueMicrotask(draw) })
</script>

{#snippet service(call: LogCall, key: string, origin = false)}
  {@const [glyph, colour] = look(origin ? call.caller : call.service)}
  {@const state = origin ? 'success' : stateOf(call)}
  <button
    class="service-node {colour}"
    data-key={key}
    title={[origin ? call.caller : call.service, origin ? 'Origin' : sub(call), state, took(call.duration), call.receiver, call.status, call.statusMessage, call.clientUrl, call.request].filter(Boolean).join(' · ')}
    onclick={() => onpick?.(call)}
  >
    <span class="tile {colour}"><Icon name={glyph} /></span>
    <span class="node-text"><strong>{short(origin ? call.caller : call.service)}</strong><span>{origin ? 'Origin' : sub(call)}</span></span>
    {#if !origin}<span class="node-state {state}"><Icon name={STATE[state]} /></span>{/if}
  </button>
{/snippet}

<div class="canvas dots" bind:this={canvas}>
  <div class="graph" class:simple={!tree} bind:this={graph}>
    <svg class="connector" bind:this={wire} aria-hidden="true">
      {#each paths as path, i (i)}
        <path d={path.d} />
        <circle cx={path.x} cy={path.y} r="3" />
        <path class="arrow" d="M{path.end - 6} {path.bottom - 4} l6 4 -6 4" />
      {/each}
    </svg>
    {#each labels as label, i (i)}
      {#if !label.hide}<span class="edge-time" style="left: {label.x}px; top: {label.y}px">{label.text}</span>{/if}
    {/each}
    {#if tree}
      {@const root = inbound[0]}
      {@render service(root, 'origin', true)}
      {@render service(root, 'root')}
      <div class="destinations">
        {#each outgoing as call, i (i)}{@render service(call, `dest-${i}`)}{/each}
      </div>
    {:else if calls.length}
      {#each calls as call, i (i)}
        {@render service(call, `src-${i}`, true)}
        {@render service(call, `dst-${i}`)}
      {/each}
    {:else}
      <p class="none">No call was recorded for this request.</p>
    {/if}
  </div>
</div>

<style>
  .canvas { overflow: auto; max-height: clamp(260px, 35vh, 410px); }
  .dots { background-color: var(--graph); background-image: radial-gradient(var(--dots) .9px, transparent .95px); background-size: 16px 16px; }
  .graph { position: relative; width: 100%; max-width: 1280px; min-width: 710px; margin: 0 auto; padding: 26px 6%; display: grid; grid-template-columns: 21% 26% 27%; justify-content: space-between; align-items: center; min-height: 218px; row-gap: 17px; }
  .graph.simple { grid-template-columns: repeat(2, 30%); padding-inline: 17%; min-width: 620px; }
  .destinations { display: grid; gap: 17px; }
  .connector { position: absolute; left: 0; top: 0; width: 100%; height: 100%; pointer-events: none; stroke: var(--wire); fill: none; stroke-width: 1.7; }
  .connector circle { fill: var(--surface); }
  .connector .arrow { stroke-linecap: round; stroke-linejoin: round; stroke-width: 2; }
  .edge-time { position: absolute; transform: translate(-50%, -50%); color: var(--secondary); border-radius: 6px; font-weight: 540; font-size: 11px; line-height: 19px; padding: 0 7px; background: var(--surface); border: 1px solid var(--line); white-space: nowrap; box-shadow: var(--shadow); }
  .service-node { padding: 11px 13px; gap: 11px; text-align: left; justify-content: start; min-width: 0; height: 62px; border-radius: 11px; background: var(--surface); border: 1px solid var(--node-edge); box-shadow: 0 3px 7px #1f2a5110, 0 1px 2px #1f2a5106; }
  .service-node.violet { border-color: var(--wire); box-shadow: 0 0 0 3px var(--accent-bg), 0 3px 7px #3722710c; }
  .service-node:hover, .service-node:focus-visible { border-color: var(--tone); box-shadow: 0 0 0 3px var(--tint), 0 4px 8px #23295612; }
  .tile { flex-shrink: 0; height: 36px; width: 36px; border-radius: 9px; background: var(--tint); color: var(--tone); display: grid; place-items: center; }
  .node-text { min-width: 0; line-height: 1.4; }
  .node-text > * { display: block; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .node-text strong { font-size: 13px; letter-spacing: -.015em; font-weight: 660; }
  .node-text span { font-size: 11.5px; font-weight: 460; color: var(--muted); margin-top: 2px; }
  .node-state { margin-left: auto; color: var(--tone); }
  .node-state :global(svg) { fill: var(--tint); stroke-width: 2; }
  .blue { --tone: var(--blue); --tint: var(--blue-bg); }
  .violet { --tone: var(--accent); --tint: var(--accent-bg); }
  .orange { --tone: var(--orange); --tint: var(--orange-bg); }
  .teal { --tone: var(--teal); --tint: var(--teal-bg); }
  .rose { --tone: var(--red); --tint: var(--red-bg); }
  .success { --tone: var(--green); --tint: var(--green-bg); }
  .error { --tone: var(--red); --tint: var(--red-bg); }
  .partial { --tone: var(--amber); --tint: var(--amber-bg); }
  .none { grid-column: 1 / -1; text-align: center; color: var(--muted); }
</style>
