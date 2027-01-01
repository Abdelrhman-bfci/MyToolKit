<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from '../lib/state.svelte'
  const q = app.login!
  const c = app.conns.find((c) => c.id === q.cid)
  let box: HTMLDialogElement, field: HTMLInputElement
  let password = $state(''), remember = $state(true)
  onMount(() => { box.showModal(); field.focus() })
</script>

<dialog bind:this={box} oncancel={(e) => { e.preventDefault(); q.answer(null) }} aria-label="Password"><form onsubmit={(e) => { e.preventDefault(); q.answer({ password, remember }) }}>
  <h2>Connect to {c?.name}</h2>{#if q.message}<p class="bad" role="alert">{q.message}</p>{/if}
  <label>Password for {c?.user} <input bind:this={field} type="password" autocomplete="off" bind:value={password} required /></label>
  <label class="row"><input type="checkbox" bind:checked={remember} /> Save it, encrypted for your Windows user</label>
  <div class="row"><button type="button" onclick={() => q.answer(null)}>Cancel</button><button class="main">Connect</button></div></form></dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 460px; max-width: 92vw; padding: 18px 20px; } dialog::backdrop { background: rgb(10 25 35 / .45); }
  form { display: grid; gap: 12px; } h2 { margin: 0; font-size: 17px; } p { margin: 0; } label:not(.row) { display: grid; gap: 4px; } div { justify-content: flex-end; }
</style>
