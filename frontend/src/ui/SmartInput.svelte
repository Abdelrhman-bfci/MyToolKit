<script lang="ts">
  // The condition of the Data tab. It completes columns, operators and values,
  // and shows what plain words mean before they are used.
  import { complete, type Col, type Found } from '../lib/smart'
  import Icon from './Icon.svelte'
  import { ident } from '../lib/state.svelte'
  let { value = $bindable(''), cols, rows, disabled = false, meant, unclear, onai }: { value: string; cols: Col[]; rows: (string | null)[][]; disabled?: boolean; meant: Found | null; unclear: boolean; onai?: () => void } = $props()
  let el: HTMLInputElement, open = $state(false), at = $state(-1), caret = $state(0)
  const uid = $props.id()
  // Only at the end of the text, so completing never breaks what stands after it.
  const hints = $derived(open && caret >= value.length ? complete(value, cols, rows).filter((h) => h.text !== value.slice(h.from)) : [])
  const means = $derived(meant ? [meant.say ?? meant.where, meant.sort && `sorted by ${ident(meant.sort.name)}${meant.sort.down ? ', highest or newest first' : ''}`].filter(Boolean).join(', ') : '')
  const words = $derived(!!value.trim())
  const shown = $derived(open && (hints.length > 0 || words))
  // Ask AI is always the last line, after the suggestions.
  const last = $derived(hints.length - 1 + (words && onai ? 1 : 0))
  function askAI() { open = false; at = -1; onai?.() }
  const move = () => { caret = el.selectionStart ?? value.length }
  function take(i: number) {
    if (i === hints.length && i === last) return askAI()
    const h = hints[i]
    if (!h) return
    value = value.slice(0, h.from) + h.text + ' '
    at = -1; caret = value.length; open = true
    requestAnimationFrame(() => { el.focus(); el.setSelectionRange(value.length, value.length); el.scrollLeft = el.scrollWidth })
  }
  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault(); move(); open = true
      if (last >= 0) at = e.key === 'ArrowDown' ? (at + 1) % (last + 1) : at <= 0 ? last : at - 1
      setTimeout(() => document.getElementById(`${uid}-${at}`)?.scrollIntoView({ block: 'nearest' }))
    } else if (e.key === 'Tab' && !e.shiftKey && open && hints.length && (at >= 0 || (value && !value.endsWith(' ')))) { e.preventDefault(); take(Math.max(0, at)) }
    else if (e.key === 'Enter') { if (open && at >= 0 && at <= last) { e.preventDefault(); take(at) } else open = false }
    else if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); open = false; at = -1 }
  }
</script>

<div class="smart grow">
  <input bind:this={el} bind:value class="mono" role="combobox" aria-label="Which rows" aria-autocomplete="list" aria-expanded={shown} aria-controls="{uid}-list" aria-activedescendant={at >= 0 ? `${uid}-${at}` : undefined} autocomplete="off" spellcheck="false" {disabled}
    placeholder="Which rows? For example: status active created last 7 days"
    onfocus={() => { move(); open = true }} onclick={() => { move(); open = true }} oninput={() => { move(); at = -1; open = true }} onkeyup={move} onkeydown={keys} onblur={() => { open = false; at = -1 }} />
  {#if shown}
    <div class="drop">
      <div id="{uid}-list" role="listbox" aria-label="Suggestions">
      {#if hints.length}<div class="opts" role="presentation">
        {#each hints as h, i}<div id="{uid}-{i}" class="opt" class:on={i === at} role="option" tabindex="-1" aria-selected={i === at} onpointerdown={(e) => { e.preventDefault(); take(i) }}><span class="mono cut">{h.text}</span><span class="soft cut">{h.note}</span></div>{/each}
      </div>{/if}
      {#if words && means}<p class="cut" title={means}><span class="soft">{meant?.say ? "Enter searches" : "Enter shows"}</span> <span class:mono={!meant?.say}>{means}</span></p>
      {:else if words && unclear && !hints.length}<p class="soft">Not complete, or not understood yet</p>{/if}
      {#if words && onai}<div id="{uid}-{hints.length}" class="opt ai" class:on={at === hints.length} role="option" tabindex="-1" aria-selected={at === hints.length} onpointerdown={(e) => { e.preventDefault(); askAI() }}><span class="cut"><Icon name="ai" />Ask AI</span><span class="soft cut">writes the condition from your words</span></div>
      {:else if words}<p class="soft">Ask AI is off for Production</p>{/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .smart { position: relative; min-width: 0; } input { width: 100%; }
  .drop { position: absolute; z-index: 20; top: calc(100% + 4px); left: 0; width: max(100%, 460px); max-width: 70vw; background: var(--raise); border: 1px solid var(--line); border-radius: 8px; box-shadow: 0 10px 28px rgb(10 25 35 / .22); padding: 4px; }
  .opts { max-height: 260px; overflow: auto; } .opt { display: flex; justify-content: space-between; gap: 14px; padding: 5px 9px; border-radius: 5px; cursor: default; } .opt:hover { background: var(--hover); } .opt.on { background: var(--pick); } .opt .soft { font-size: 12px; }
  .ai { border-top: 1px solid var(--thin); border-radius: 0 0 5px 5px; margin-top: 4px; } .ai :global(svg) { color: var(--act); margin-right: 7px; vertical-align: -3px; }
  p { margin: 4px 0 0; padding: 6px 9px 4px; border-top: 1px solid var(--thin); font-size: 12px; } p:first-child { border: 0; margin: 0; }
</style>
