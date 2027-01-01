<script lang="ts">
  import type { LogFlow } from '../lib/api'
  import { askLog, clearLogChat, logChat, stopLogChat } from '../lib/state.svelte'
  import { stateName, stateTone, threadLabel, took } from '../lib/logfmt'
  import Icon from './Icon.svelte'

  let { flow, onclose }: { flow: LogFlow; onclose: () => void } = $props()

  const send = () => { if (logChat.text.trim() && !logChat.busy) void askLog() }
  const key = (e: KeyboardEvent) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); send() }
  }
</script>

<div class="drawer-backdrop chat" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose() }}>
  <section class="drawer chat-panel" role="dialog" aria-label="Ask Cursor">
    <header class="drawer-head">
      <span class="tile violet"><Icon name="Sparkles" size={21} /></span>
      <div class="grow">
        <h2>Ask Cursor</h2>
        <p class="soft">Explore this flow</p>
      </div>
      <button class="icon-btn" title="Close" aria-label="Close" onclick={onclose}><Icon name="X" /></button>
    </header>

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
        onkeydown={key}></textarea>
      <div class="row">
        <span style="flex:1"></span>
        {#if logChat.busy}
          <button class="text-btn" onclick={() => stopLogChat()}><Icon name="Square" size={15} />Stop</button>
        {:else}
          <button class="primary" onclick={send} disabled={!logChat.text.trim()}><Icon name="Send" size={15} />Send</button>
        {/if}
      </div>
      <p>Send shares your message, the context and up to four previous turns with Cursor. Usage may be billed. Chat has no access to your repository.</p>
    </div>
  </section>
</div>
