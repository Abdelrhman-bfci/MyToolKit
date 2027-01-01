<script lang="ts">
  import type { KV } from '../lib/api'
  let { items = $bindable([]), what, onedit, readonly = false }: { items: KV[]; what: string; onedit?: () => void; readonly?: boolean } = $props()
</script>

<div class="scroll">
  <table>
    <tbody>
      {#each items as it, i}
        <tr class:off={it.disabled}>
          {#if readonly}
            <th class="mono">{it.name}</th><td class="mono val">{it.value}</td>
          {:else}
            <td class="s"><input type="checkbox" aria-label="Use {it.name || what}" checked={!it.disabled} onchange={(e) => { it.disabled = !e.currentTarget.checked; onedit?.() }} /></td>
            <td class="n"><input class="mono" aria-label="{what} name" placeholder="Name" bind:value={it.name} oninput={onedit} /></td>
            <td><input class="mono" aria-label="{what} value" placeholder="Value" bind:value={it.value} oninput={onedit} /></td>
            <td class="s"><button class="bare danger" aria-label="Remove {it.name || what}" onclick={() => { items.splice(i, 1); onedit?.() }}>Remove</button></td>
          {/if}
        </tr>
      {/each}
    </tbody>
  </table>
  {#if !readonly}<button class="bare" onclick={() => { items.push({ name: '', value: '' }); onedit?.() }}>Add {what}</button>{:else if !items.length}<p class="soft">Nothing here.</p>{/if}
</div>

<style>
  .scroll { padding: 10px 12px; }
  table { width: 100%; border-collapse: collapse; }
  td, th { padding: 3px 4px; text-align: left; vertical-align: top; }
  th { font-weight: 600; width: 220px; } .val { word-break: break-all; user-select: text; }
  .s { width: 1%; vertical-align: middle; } .n { width: 34%; }
  td input:not([type='checkbox']) { width: 100%; }
  .off { opacity: .55; }
</style>
