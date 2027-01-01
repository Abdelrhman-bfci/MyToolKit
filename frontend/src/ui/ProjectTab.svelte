<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type Env, type KV } from '../lib/api'
  import { app, attempt, closeProjectTabs, refresh, savers, type Tab } from '../lib/state.svelte'
  import Pairs from './Pairs.svelte'
  let { tab }: { tab: Tab } = $props()
  let p = $derived(app.projects.find((p) => p.id === tab.pid))
  let name = $state(''), vars = $state<KV[]>([]), envs = $state<Env[]>([]), active = $state('')
  const edit = () => (tab.dirty = true)
  onMount(() => {
    if (p) { const s = $state.snapshot(p); name = s.name; vars = s.properties ?? []; envs = (s.environments ?? []).map((e) => ({ ...e, vars: e.vars ?? [] })); active = s.activeEnv ?? '' }
    savers.set(tab.key, async () => { await api.SaveMeta(tab.pid, { name, properties: $state.snapshot(vars), environments: $state.snapshot(envs), activeEnv: active }); tab.dirty = false; await refresh() })
  })
  async function shut() {
    if (tab.dirty && !(await attempt(() => api.Confirm('Unsaved changes', 'Close this project and lose its unsaved changes?')))) return
    await attempt(() => api.CloseProject(tab.pid)); closeProjectTabs(tab.pid); await refresh()
  }
</script>

{#if p}
  <div class="scroll page">
    <div class="row"><input class="name grow" aria-label="Project name" bind:value={name} oninput={edit} /><button class="bare" onclick={() => attempt(() => api.ShowFolder(tab.pid))}>Show folder</button><button class="bare" onclick={shut}>Close project</button><button disabled={!tab.dirty} onclick={() => attempt(savers.get(tab.key)!)}>Save</button></div>
    <p class="soft mono">{p.dir}</p>
    {#if p.importNotes?.length}
      <section class="notes"><div class="row"><h2 class="grow">Not carried over from SoapUI</h2><button class="bare" onclick={() => attempt(() => api.DismissNotes(tab.pid)).then(refresh)}>Dismiss</button></div><ul>{#each p.importNotes as n}<li>{n}</li>{/each}</ul></section>
    {/if}
    <h2>Variables</h2><p class="soft">Write {'${name}'} in any address, header or body.</p>
    <Pairs bind:items={vars} what="variable" onedit={edit} />
    <div class="row"><h2 class="grow">Environments</h2><label class="row">Active <select bind:value={active} onchange={edit}><option value="">None</option>{#each envs as e}<option>{e.name}</option>{/each}</select></label></div>
    <p class="soft">The active environment replaces variables that have the same name.</p>
    {#each envs as e, i}<section class="env"><div class="row"><input aria-label="Environment name" value={e.name} onchange={(x) => { if (active === e.name) active = x.currentTarget.value; e.name = x.currentTarget.value; edit() }} /><button class="bare danger" onclick={() => { if (active === e.name) active = ''; envs.splice(i, 1); edit() }}>Remove</button></div><Pairs bind:items={e.vars} what="variable" onedit={edit} /></section>{/each}
    <button class="bare" onclick={() => { envs.push({ name: 'Environment ' + (envs.length + 1), vars: vars.map((v) => ({ ...v })) }); edit() }}>Add environment</button>
  </div>
{/if}

<style>
  .page { padding: 14px 18px; } .name { font-size: 18px; font-weight: 600; border-color: transparent; background: none; padding-left: 0; }
  h2 { font-size: 14px; margin: 20px 0 2px; } p { margin: 2px 0; } .notes { background: var(--warn); border-radius: 4px; padding: 0 14px 8px; margin-top: 12px; } .notes h2 { margin-top: 10px; } ul { margin: 4px 0; padding-left: 18px; }
  .env { border-left: 3px solid var(--line); padding-left: 12px; margin: 10px 0; }
</style>
