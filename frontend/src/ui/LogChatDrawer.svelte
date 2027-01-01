<script lang="ts">
  import { api } from '../lib/api'
  import { askLog, clearLogChat, logChat, stopLogChat } from '../lib/state.svelte'
  import type { LogFlow } from '../lib/api'
  import { stateName, stateTone, threadLabel, took } from '../lib/logfmt'
  import Icon from './Icon.svelte'

  let { flow, onclose }: { flow: LogFlow; onclose: () => void } = $props()

  let hasKey = $state(false)
  let model = $state('')
  let models = $state<{ id: string; displayName: string }[]>([])
  let picking = $state(false)
  let settings = $state(false)
  let key = $state('')
  let problem = $state('')
  let testing = $state(false)

  const modelName = $derived(models.find((m) => m.id === model)?.displayName || model || 'Cursor model')

  $effect(() => { void read() })
  const read = async () => {
    try {
      const s = await api.AISettings()
      hasKey = s.hasKey
      model = s.model
      if (s.hasKey && !models.length) models = (await api.TestAIKey('')).models
    } catch {
      /* the drawer still works without a key; the composer says what is missing */
    }
  }
  const pick = async (id: string) => {
    model = id
    picking = false
    try { await api.SaveAISettings('', id) } catch { /* the next send reports it */ }
  }
  const save = async () => {
    if (testing) return
    testing = true
    problem = ''
    try {
      const r = await api.TestAIKey(key)
      models = r.models
      if (model && !models.some((m) => m.id === model)) model = ''
      await api.SaveAISettings(key, model)
      key = ''
      hasKey = true
      settings = false
    } catch (e: any) {
      problem = String(e?.message ?? e)
    }
    testing = false
  }
  const forget = async () => {
    try {
      await api.ForgetAIKey()
      hasKey = false
      model = ''
      models = []
    } catch (e: any) { problem = String(e?.message ?? e) }
  }

  const send = () => { if (logChat.text.trim() && !logChat.busy) void askLog() }
  const onkey = (e: KeyboardEvent) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); send() }
  }
</script>

<div class="drawer-backdrop chat" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose() }}>
  <section class="drawer chat-panel" role="dialog" aria-label={settings ? 'Cursor settings' : 'Ask Cursor'}>
    <header class="drawer-head">
      <span class="tile violet"><Icon name={settings ? 'Settings2' : 'Sparkles'} size={21} /></span>
      <div class="grow">
        <h2>{settings ? 'Cursor settings' : 'Ask Cursor'}</h2>
        <p class="soft">{settings ? 'Chat uses the same key and model as issue fixes' : 'Explore this flow'}</p>
      </div>
      <button class="icon-btn" title="Close" aria-label="Close" onclick={onclose}><Icon name="X" /></button>
    </header>

    {#if settings}
      <div class="drawer-body settings">
        <label class="fix-field">
          <span>Cursor API key</span>
          <input type="password" bind:value={key} placeholder={hasKey ? 'A key is saved. Type a new one to replace it.' : 'Paste the key from cursor.com'} autocomplete="off" spellcheck="false" />
          <span class="soft">The key is encrypted on this computer and never leaves it.</span>
        </label>
        <label class="fix-field">
          <span>Model</span>
          <select bind:value={model}>
            {#if model && !models.some((m) => m.id === model)}<option value={model}>{model}</option>{/if}
            {#each models as m (m.id)}<option value={m.id}>{m.displayName}</option>{/each}
          </select>
        </label>
        {#if problem}<p class="fix-error" role="alert">{problem}</p>{/if}
        <div class="row">
          <button class="primary" onclick={save} disabled={testing}>{testing ? 'Checking…' : hasKey ? 'Save' : 'Save key'}</button>
          {#if hasKey}<button class="text-btn" onclick={forget}><Icon name="KeyRound" size={15} />Forget the key</button>{/if}
          <span style="flex:1"></span>
          <button class="text-btn" onclick={() => (settings = false)}>Back to the chat</button>
        </div>
      </div>
    {:else}
      <div class="chat-scope">
        <div class="row">
          <span class="side-tag">A</span>
          <strong class="cut">{flow.code}</strong>
          <span class="cut soft">{threadLabel(flow) || flow.id}</span>
          <span style="flex:1"></span>
          <span>{took(flow.duration)}</span>
          <span class="badge {stateTone(flow)}">{stateName(flow)}</span>
        </div>
      </div>

      <div class="row chat-controls">
        <details class="chat-context">
          <summary><Icon name="FileCheck2" size={15} />Review context<Icon name="ChevronDown" size={14} /></summary>
          <textarea bind:value={logChat.summary} aria-label="Context shared with Cursor" spellcheck="false"></textarea>
          <p class="soft">Edit or clear this summary before sending. The default omits ids, raw logs, payloads, urls and configuration values.</p>
        </details>
        <button class="text-btn" onclick={() => clearLogChat()} disabled={logChat.busy}><Icon name="MessageSquarePlus" size={15} />New chat</button>
      </div>

      <div class="chat-messages" role="log">
        {#each logChat.turns as turn, i (i)}
          <div class="chat-message from-user">
            <div class="row"><Icon name="UserRound" size={15} /><strong>You</strong></div>
            <div class="chat-text">{turn.q}</div>
          </div>
          <div class="chat-message from-cursor">
            <div class="row"><Icon name="Sparkles" size={15} /><strong>Cursor</strong></div>
            <div class="chat-text">{turn.a || (logChat.busy ? '…' : '')}</div>
          </div>
        {:else}
          <p class="soft">Ask about this request. Nothing is sent until you press Send.</p>
        {/each}
      </div>

      <div class="chat-composer">
        <textarea
          bind:value={logChat.text}
          rows="2"
          maxlength="3000"
          placeholder="Ask about this flow…"
          aria-label="Message Cursor"
          disabled={logChat.busy}
          onkeydown={onkey}></textarea>
        <div class="row">
          <div class="model-picker">
            <button class="model-trigger" title="Select Cursor model · {model || 'none yet'}" aria-label="Select Cursor model, currently {modelName}" disabled={!hasKey || logChat.busy} onclick={() => (picking = !picking)}>
              <Icon name="Box" size={15} /><span class="cut">{modelName}</span><Icon name="ChevronDown" size={14} />
            </button>
            {#if picking}
              <div class="model-menu" role="listbox" aria-label="Cursor models">
                {#each models as m (m.id)}
                  <button role="option" aria-selected={m.id === model} onclick={() => pick(m.id)}>{m.displayName}<span class="soft">{m.id}</span></button>
                {:else}
                  <p class="soft">Save a key first.</p>
                {/each}
              </div>
            {/if}
          </div>
          <button class="text-btn" onclick={() => (settings = true)}><Icon name="Settings2" size={15} />Settings</button>
          <span style="flex:1"></span>
          {#if logChat.busy}
            <button class="text-btn" onclick={() => stopLogChat()}><Icon name="Square" size={15} />Stop</button>
          {:else}
            <button class="primary" onclick={send} disabled={!hasKey || !logChat.text.trim()}><Icon name="Send" size={15} />{hasKey ? 'Send' : 'Set up Cursor'}</button>
          {/if}
        </div>
        <p>Send shares your message, the context and up to four previous turns with Cursor. Usage may be billed. Chat has no access to your repository.</p>
      </div>
    {/if}
  </section>
</div>
