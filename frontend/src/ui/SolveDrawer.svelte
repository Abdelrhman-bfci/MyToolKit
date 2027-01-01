<script lang="ts">
  import { solve, solveAll, solveApply, solveChoose, solvePropose, solveToggle } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let { onclose }: { onclose: () => void } = $props()

  // The context is written for us, so the field is sized to show all of it
  // instead of cutting the last line off at the box edge.
  const fit = (node: HTMLTextAreaElement) => {
    const resize = () => {
      node.style.height = 'auto'
      node.style.height = node.scrollHeight + 2 + 'px'
    }
    resize()
    node.addEventListener('input', resize)
    const observer = new ResizeObserver(resize)
    observer.observe(node)
    return { destroy: () => { node.removeEventListener('input', resize); observer.disconnect() } }
  }
</script>

<div class="drawer-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose() }}>
  <section class="drawer fix-panel" role="dialog" aria-label="Solve with Cursor">
    <header class="drawer-head">
      <span class="tile violet"><Icon name="WandSparkles" size={21} /></span>
      <div class="grow">
        <h2>Solve with Cursor</h2>
        <p class="soft">{solve.issue || 'Fix one issue from this flow'}</p>
      </div>
      <button class="icon-btn" title="Close" aria-label="Close" onclick={onclose}><Icon name="X" /></button>
    </header>

    <div class="drawer-body">
      <div class="fix-repo">
        <div class="row">
          <Icon name="FolderGit2" size={16} />
          <span class="cut">{solve.tree ? solve.tree.dir : 'No folder chosen yet'}</span>
        </div>
        {#if solve.tree}
          <div class="row soft">
            <span>{solve.tree.repo ? `branch ${solve.tree.branch}` : 'Not a git repository'}</span>
            {#if solve.tree.cut}<span>·</span><span>first {solve.tree.files.length} files</span>{/if}
          </div>
        {/if}
        <div class="row">
          <button class="text-btn" onclick={() => solveChoose()} disabled={solve.busy}>
            {solve.tree ? 'Another folder' : 'Choose folder'}
          </button>
        </div>
      </div>

      {#if solve.tree}
        <details class="fix-files">
          <summary>{solve.chosen.length} of {solve.tree.files.length} source files available to Cursor</summary>
          <div class="fix-paths">
            {#each solve.tree.files as file (file.path)}
              <label class="fix-line">
                <input type="checkbox" checked={solve.chosen.includes(file.path)} onchange={() => solveToggle(file.path)} />
                <span class="mono cut">{file.path}</span>
              </label>
            {/each}
          </div>
          <div class="row"><button class="link" onclick={() => solveAll(true)}>Include all</button><button class="link" onclick={() => solveAll(false)}>Exclude all</button></div>
        </details>

        <label class="fix-field">
          <span>Issue context</span>
          <textarea bind:value={solve.context} rows="5" spellcheck="false" aria-label="Issue context sent to Cursor" use:fit></textarea>
          <span class="soft">Codes, states, timings and setting names only. No ids, values, file names or payloads.</span>
        </label>
      {/if}

      {#if solve.error}<p class="fix-error" role="alert">{solve.error}</p>{/if}

      {#if solve.proposal}
        <div class="fix-diff">
          <p class="soft">{solve.proposal.files.length === 1 ? '1 file changed' : `${solve.proposal.files.length} files changed`}</p>
          {#each solve.proposal.files as file (file.newPath)}
            <p class="file"><span class="mono cut">{file.newPath}</span><span class="soft">+{file.added} −{file.removed}</span></p>
          {/each}
          <pre>{solve.proposal.diff}</pre>
        </div>
        <label class="fix-field"><span>Branch</span><input type="text" bind:value={solve.branch} /></label>
        <label class="fix-field"><span>Commit message</span><input type="text" bind:value={solve.message} /></label>
        <button class="primary" onclick={() => solveApply()} disabled={solve.busy || !solve.branch || !solve.message}>
          <Icon name="GitCommitHorizontal" size={15} />Commit on {solve.branch}
        </button>
      {:else if solve.tree && solve.chosen.length}
        <button class="primary" onclick={() => solvePropose()} disabled={solve.busy}>
          <Icon name="WandSparkles" size={15} />{solve.busy ? 'Asking Cursor…' : 'Propose a fix'}
        </button>
      {/if}

      {#if solve.commit}
        <p class="fix-done"><Icon name="CircleCheck" size={15} />Committed {solve.commit} on {solve.branch}. Not pushed.</p>
      {/if}
    </div>
  </section>
</div>
