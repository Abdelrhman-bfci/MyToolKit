<script lang="ts">
  import Icon from './Icon.svelte'
  import { api, copyText } from '../lib/api'
  import { say } from '../lib/state.svelte'
  import { toBase64, type ExportDoc } from '../lib/export'

  let { doc, onclose }: { doc: ExportDoc; onclose: () => void } = $props()
  let busy = $state(false)
  // A page to attach, or a PDF to print and mail. Both carry the same document.
  let asPDF = $state(false)

  const copy = async () => {
    const done = await copyText(doc.text)
    say(done ? 'The export was copied' : 'The clipboard refused the text', !done)
  }
  const save = async () => {
    busy = true
    try {
      const path = asPDF ? await api.SaveExportPDF(doc.pdfName, doc.pdf) : await api.SaveBytes(doc.name, toBase64(doc.html))
      say(path ? 'Saved ' + path : 'The file was not saved')
      if (path) onclose()
    } catch (e: any) {
      say(String(e?.message ?? e), true)
    } finally {
      busy = false
    }
  }
</script>

<div class="drawer-backdrop" role="presentation" onclick={(e) => { if (e.target === e.currentTarget) onclose() }}>
  <section class="drawer export-drawer" role="dialog" aria-label="Export">
    <header class="drawer-head">
      <span class="tile violet"><Icon name="FileDown" size={21} /></span>
      <div class="grow">
        <h2>Export</h2>
        <p class="soft">{doc.subtitle}</p>
      </div>
      <button class="icon-btn" title="Close" aria-label="Close" onclick={onclose}><Icon name="X" /></button>
    </header>

    <div class="drawer-body export-panel">
      <p class="soft">Save the export to attach to a ticket, or copy the text straight into a ticket or a chat.</p>
      <pre class="export-preview">{doc.text}</pre>
    </div>

    <footer class="export-foot">
      <span class="soft cut">{asPDF ? doc.pdfName : doc.name}</span>
      <span class="spacer"></span>
      <button class="raw-toggle" role="switch" aria-checked={asPDF} title="Save a PDF instead of a page" onclick={() => (asPDF = !asPDF)}>
        <span class="switch-track"></span>PDF
      </button>
      <button class="text-btn" onclick={copy}><Icon name="Copy" />Copy text</button>
      <button class="primary" disabled={busy} onclick={save}><Icon name="FileDown" />{asPDF ? 'Save PDF' : 'Save page'}</button>
    </footer>
  </section>
</div>
