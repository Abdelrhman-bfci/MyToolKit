<script lang="ts">
  import Icon from './Icon.svelte'
  import { api, type RecentLog } from '../lib/api'
  import { attempt, closeHistory, logs, openLogs, openRecentLogs, say } from '../lib/state.svelte'

  // Recent logs, laid out the way Flowline lays them out: search and Open logs
  // on top, the list grouped by day, then the startup switch and Clear history.
  let entries = $state<RecentLog[]>([])
  let restore = $state(false)
  let query = $state('')
  let busy = $state(false)
  let error = $state('')
  let confirming = $state(false)
  let loaded = $state(false)

  const today = new Date()
  const yesterday = new Date(today)
  yesterday.setDate(today.getDate() - 1)
  const dayLabel = (date: Date) => {
    if (date.toDateString() === today.toDateString()) return 'Today'
    if (date.toDateString() === yesterday.toDateString()) return 'Yesterday'
    return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
  }
  const nameOf = (path: string) => path.split(/[\\/]/).pop() ?? path
  const folderOf = (path: string) => path.slice(0, path.length - nameOf(path).length)
  const shown = $derived(
    entries.filter((entry) => !query.trim() || entry.files.some((path) => path.toLowerCase().includes(query.trim().toLowerCase()))),
  )
  const current = (entry: RecentLog) => {
    const open = (logs.view?.files ?? []).map(nameOf).sort().join('|')
    return !!open && entry.files.map(nameOf).sort().join('|') === open
  }

  const load = async () => {
    const state = await attempt(() => api.LogHistory())
    if (!state) return
    entries = state.entries
    restore = state.restore
    loaded = true
  }
  load()

  const update = async (action: () => Promise<unknown>) => {
    busy = true
    error = ''
    try {
      await action()
      await load()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    } finally {
      busy = false
      confirming = false
    }
  }

  const reopen = async (entry: RecentLog) => {
    closeHistory()
    await openRecentLogs(entry.id)
  }
  const browse = async () => {
    closeHistory()
    await openLogs()
  }
  const toggleRestore = () =>
    update(async () => {
      const state = await api.RestoreOnStartup(!restore)
      entries = state.entries
      restore = state.restore
    })
  const clearAll = () =>
    update(async () => {
      await api.ClearRecentLogs()
      query = ''
    })
  const remove = (entry: RecentLog) => update(() => api.RemoveRecentLog(entry.id))
</script>

<div class="drawer-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) closeHistory() }}>
  <section class="drawer history-drawer" role="dialog" aria-label="Recent logs">
    <header class="drawer-head">
      <span class="tile violet"><Icon name="History" size={21} /></span>
      <div class="grow">
        <h2>Recent logs</h2>
        <p class="soft">The last 20 selections on this device</p>
      </div>
      <button class="icon-btn" title="Close" aria-label="Close" onclick={closeHistory}><Icon name="X" /></button>
    </header>

    <div class="drawer-body history-panel">
      <div class="row history-tools">
        <label class="search-box grow"><Icon name="Search" size={15} /><input type="search" placeholder="Search by file or folder" aria-label="Search by file or folder" bind:value={query} /></label>
        <button class="primary" onclick={browse}><Icon name="FolderOpen" />Open logs</button>
      </div>

      <div class="history-status" class:loading={busy} role="status">{error}</div>

      <div class="history-list">
        {#each shown as entry, i (entry.id)}
          {#if i === 0 || dayLabel(new Date(entry.openedAt)) !== dayLabel(new Date(shown[i - 1].openedAt))}
            <h3>{dayLabel(new Date(entry.openedAt))}</h3>
          {/if}
          <div class="row history-entry">
            <button
              class="reopen-log"
              title="{(current(entry) ? 'Reload' : 'Open') + '\n' + entry.files.join('\n')}"
              aria-label="{(current(entry) ? 'Reload ' : 'Open ') + entry.files.map(nameOf).join(', ')}"
              onclick={() => reopen(entry)}
            >
              <span class="tile {entry.files.length > 1 ? 'blue' : 'violet'}"><Icon name={entry.files.length > 1 ? 'Files' : 'FileText'} size={18} /></span>
              <div class="grow">
                <div class="row">
                  <strong>{entry.files.map(nameOf).join(', ')}</strong>
                  {#if entry.files.length > 1}<span class="count">{entry.files.length} files</span>{/if}
                  {#if current(entry)}<span class="badge success">Current</span>{/if}
                </div>
                <div class="history-path">{[...new Set(entry.files.map(folderOf))].join(' · ')}</div>
              </div>
              <time>{new Date(entry.openedAt).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}</time>
              <Icon name={current(entry) ? 'RefreshCw' : 'ChevronRight'} size={15} />
            </button>
            <button class="icon-btn" title="Remove from history · {entry.files.map(nameOf).join(', ')}" aria-label="Remove from history" onclick={() => remove(entry)}><Icon name="X" size={15} /></button>
          </div>
        {:else}
          {#if query.trim()}
            <div class="empty"><Icon name="SearchX" size={26} /><strong>No matching logs</strong><p>Search for another file or folder.</p></div>
          {:else if loaded}
            <div class="empty"><Icon name="History" size={26} /><strong>No recent logs</strong><p>Open one or more files to start your history.</p></div>
          {/if}
        {/each}
      </div>

      <div class="row history-footer">
        {#if confirming}
          <strong>Clear history? Your files will stay on disk.</strong>
          <span class="spacer"></span>
          <button class="text-btn" onclick={() => (confirming = false)}>Cancel</button>
          <button class="text-btn clear-history" onclick={clearAll}><Icon name="Trash2" />Clear history</button>
        {:else}
          <button class="raw-toggle" role="switch" aria-checked={restore} onclick={toggleRestore}><span class="switch-track"></span>Reopen last logs on startup</button>
          <span class="spacer"></span>
          <button class="text-btn clear-history" disabled={!entries.length} onclick={() => (confirming = true)}><Icon name="Trash2" />Clear history</button>
        {/if}
      </div>

      <p class="history-hint">Flowline saves file paths and opening times here. Reopening a selection reads the latest files from disk.</p>
    </div>
  </section>
</div>
