<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from '../lib/state.svelte'
  let box: HTMLDialogElement
  let no: HTMLButtonElement
  const q = app.question!
  const end = (v: boolean) => { app.question = null; q.answer(v) }
  onMount(() => { box.showModal(); no.focus() })
</script>

<dialog bind:this={box} oncancel={(e) => { e.preventDefault(); end(false) }} aria-label={q.title}>
  <h2>{q.title}</h2>
  <p>{q.text}</p>
  <div class="row"><button bind:this={no} onclick={() => end(false)}>Cancel</button><button class="main" onclick={() => end(true)}>{q.yes}</button></div>
</dialog>

<style>
  dialog { border: 1px solid var(--line); border-radius: 6px; background: var(--paper); color: var(--ink); width: 460px; max-width: 92vw; padding: 18px 20px; } dialog::backdrop { background: rgb(10 25 35 / .45); }
  h2 { margin: 0 0 8px; font-size: 17px; } p { margin: 0 0 16px; white-space: pre-wrap; overflow-wrap: anywhere; } .row { justify-content: flex-end; }
</style>
