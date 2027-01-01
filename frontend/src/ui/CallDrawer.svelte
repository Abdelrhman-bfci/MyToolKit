<script lang="ts">
  import { api, type LogCall, type LogEvent, type LogFlow } from '../lib/api'
  import { clock, shortService, took } from '../lib/logfmt'
  import Icon from './Icon.svelte'

  let { flow, call, initial, onclose }: { flow: LogFlow; call: LogCall; initial?: LogEvent; onclose: () => void } = $props()

  const messages = $derived(call.messages ?? [])
  const pair = $derived.by(() => {
    const request = messages.find((m) => m.kind === 'request')
    const response = messages.find((m) => m.kind === 'response')
    const rest = messages.filter((m) => m !== request && m !== response)
    return [...(request ? [request] : []), ...(response ? [response] : []), ...rest]
  })
  let index = $state(0)
  $effect(() => {
    if (!initial) return
    const at = pair.findIndex((m) => m === initial || (m.kind === initial!.kind && m.code === initial!.code && m.time === initial!.time))
    if (at >= 0) index = at
  })
  const event = $derived<LogEvent | undefined>(pair[index])
  let body = $state('')
  let pretty = $state('')
  let raw = $state(false)
  let busy = $state(false)

  const name = (e: LogEvent) => (e.kind === 'response' ? 'Response' : e.kind === 'request' ? 'Request' : e.kind)

  $effect(() => {
    const e = pair[index]
    body = ''
    pretty = ''
    raw = false
    if (!e?.payload) return
    let live = true
    busy = true
    api.LogPayload(e.payload.id).then((text) => {
      if (!live) return
      body = text
      busy = false
      const format = (e.payload?.format ?? '').toUpperCase()
      const fmt = format === 'JSON' ? api.FormatJSON : format === 'XML' ? api.FormatLogXML : null
      if (fmt) fmt(text).then((out) => { if (live) pretty = out }).catch(() => {})
    }).catch(() => { if (live) busy = false })
    return () => { live = false }
  })

  const shown = $derived(raw || !pretty ? body : pretty)
  const canFormat = $derived(!!pretty)
  const copy = async () => {
    try { await navigator.clipboard.writeText(shown) } catch { /* the clipboard may refuse */ }
  }
</script>

<div class="drawer-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose() }}>
  <aside class="drawer" role="dialog" aria-modal="true" aria-label="{call.service} call">
    <header class="drawer-head">
      <div>
        <h2>{shortService(call.service)}</h2>
        <p class="soft">{call.caller ?? '—'} → {call.service ?? '—'}{call.request ? ` · ${call.request}` : ''}</p>
      </div>
      <span style="flex:1"></span>
      {#if call.status}<span class="status-code {call.status === '200' ? 'ok' : 'bad'}">{call.status}</span>{/if}
      {#if call.duration != null}<span class="num">{took(call.duration)}</span>{/if}
      <button class="icon" aria-label="Close the call" onclick={onclose}><Icon name="close" /></button>
    </header>

    <div class="message-tabs" role="tablist">
      {#each pair as m, i (i)}
        <button role="tab" aria-pressed={index === i} onclick={() => (index = i)}>
          {name(m)}
          <span class="count">{m.payload?.format ?? '—'}</span>
        </button>
      {/each}
    </div>

    <div class="drawer-body">
      {#if event}
        <div class="event-meta">
          <strong>{event.code ?? 'No message code'}</strong>
          {#if event.time}<span class="soft mono">{clock(event.time)}</span>{/if}
          {#if event.status}<span class="status-code {event.status === '200' ? 'ok' : 'bad'}">{event.status}</span>{/if}
          {#if event.statusMessage}<span class="soft cut">{event.statusMessage}</span>{/if}
          <span style="flex:1"></span>
          {#if event.payload}
            <span class="segments">
              <button aria-pressed={!raw} onclick={() => (raw = false)} disabled={!canFormat}>Formatted</button>
              <button aria-pressed={raw} onclick={() => (raw = true)}>Raw</button>
            </span>
            <button class="text-btn" onclick={copy}>Copy</button>
          {/if}
        </div>
        {#if event.payload}
          {#if busy}<p class="empty">Reading the body…</p>{:else}<pre class="code-pane">{shown}</pre>{/if}
        {:else}
          <p class="empty">No payload was logged for this {event.kind}. The event details are above.</p>
        {/if}
        {#if event.refs?.length}
          <p class="soft mono refs">{event.refs.map((r) => `${r.source}:${r.line}`).join(', ')}</p>
        {/if}
      {:else}
        <p class="empty">This call logged no request or response.</p>
      {/if}
    </div>
  </aside>
</div>
