<script lang="ts">
  import Icon, { type IconName } from './Icon.svelte'
  export interface Item { name: string; go: () => unknown; danger?: boolean; on?: boolean }
  let { label, icon = 'more', text = '', items }: { label: string; icon?: IconName; text?: string; items: Item[] } = $props()
  let at = $state<{ x: number; y: number } | null>(null)
  let button: HTMLButtonElement
  // Fixed to the window, so no scrolling panel can cut the menu off.
  function toggle() {
    if (at) { at = null; return }
    const b = button.getBoundingClientRect()
    at = { x: Math.max(8, Math.min(window.innerWidth - 248, b.left)), y: Math.min(b.bottom + 4, window.innerHeight - items.length * 31 - 20) }
  }
  function keys(e: KeyboardEvent) {
    const l = [...(e.currentTarget as HTMLElement).querySelectorAll('button')], i = l.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowDown') { e.preventDefault(); l[(i + 1) % l.length].focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); l[(i + l.length - 1) % l.length].focus() }
    else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); at = null; button.focus() }
  }
  const first = (n: HTMLElement) => n.querySelector('button')?.focus()
</script>

<button bind:this={button} class="bare" class:icon={!text} title={text ? undefined : label} aria-label={label} aria-haspopup="menu" aria-expanded={!!at} onclick={toggle}>{#if text}{text}<span class="soft" aria-hidden="true">▾</span>{:else}<Icon name={icon} />{/if}</button>
{#if at}
  <div class="back" role="presentation" onpointerdown={() => (at = null)}></div>
  <div class="menu" role="menu" tabindex="-1" aria-label={label} style="left:{at.x}px;top:{at.y}px" use:first onkeydown={keys}>
    {#each items as i}<button class="bare" class:danger={i.danger} role="menuitem" onclick={() => { at = null; i.go() }}>{i.on === undefined ? '' : i.on ? '✓ ' : ''}{i.name}</button>{/each}
  </div>
{/if}

<style>
  .back { position: fixed; inset: 0; z-index: 30; }
  .menu { position: fixed; z-index: 31; min-width: 190px; max-width: 240px; display: grid; background: var(--raise); border: 1px solid var(--line); border-radius: 8px; padding: 5px; box-shadow: 0 8px 28px rgb(10 25 35 / .22); outline: 0; }
  .menu button { justify-content: flex-start; font-weight: 400; color: var(--ink); } .menu button.danger { color: var(--bad); }
</style>
