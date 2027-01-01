// One set of component markup, rendered twice: once against Flowline's own
// stylesheet and once against the toolkit's. The parity check compares the
// computed style of each part, so the markup has to be identical on both sides.
export const PARTS = [
  { part: 'primary', label: 'primary button', flowline: '.primary', toolkit: '.primary' },
  { part: 'textbtn', label: 'text button', flowline: '.text-btn', toolkit: '.text-btn' },
  { part: 'iconbtn', label: 'icon button', flowline: '.flow-actions .icon-btn', toolkit: '.flow-actions .icon-btn' },
  { part: 'panelaction', label: 'panel head action', flowline: '.panel-head > .icon-btn:last-child', toolkit: '.card > header .icon-btn:last-child' },
  { part: 'flowactions', label: 'header action row', flowline: '.flow-actions', toolkit: '.flow-actions' },
  { part: 'comparetrigger', label: 'compare trigger', flowline: '.compare-trigger', toolkit: '.compare-trigger' },
  { part: 'chattrigger', label: 'ask cursor trigger', flowline: '.chat-trigger', toolkit: '.chat-trigger' },
  { part: 'solveissue', label: 'solve with cursor button', flowline: '.solve-issue', toolkit: '.solve-issue' },
  { part: 'segments', label: 'segmented control', flowline: '.segments', toolkit: '.segments' },
  { part: 'segment', label: 'segment', flowline: '.segments button', toolkit: '.segments button' },
  { part: 'tabs', label: 'tab strip', flowline: '.tabs', toolkit: '.fl .tabs' },
  { part: 'tab', label: 'tab', flowline: '.tabs button[role=tab]', toolkit: '.fl .tabs > button[role=tab]' },
  { part: 'count', label: 'count chip', flowline: '.count', toolkit: '.count' },
  { part: 'badge', label: 'badge', flowline: '.badge', toolkit: '.badge' },
  { part: 'statuscode', label: 'status code', flowline: '.status-code', toolkit: '.status-code' },
  { part: 'switch', label: 'raw log switch', flowline: '.raw-toggle', toolkit: '.raw-toggle' },
  { part: 'switchtrack', label: 'switch track', flowline: '.switch-track', toolkit: '.switch-track' },
  { part: 'panelhead', label: 'panel head', flowline: '.panel-head', toolkit: '.card > header' },
  { part: 'th', label: 'table head cell', flowline: 'th', toolkit: '.fl th' },
  { part: 'td', label: 'table cell', flowline: 'td', toolkit: '.fl td' },
  { part: 'railrow', label: 'rail row', flowline: '.flow', toolkit: '.fl .flow' },
]

const icon = '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h6M4 4v6"/></svg>'

export function markup(flavour) {
  const head = flavour === 'flowline'
    ? `<div class="panel-head" data-part="panelhead"><h2>Flow diagram</h2><span class="spacer"></span><button class="icon-btn" aria-label="Expand">${icon}</button></div>`
    : `<section class="card"><header data-part="panelhead"><h2>Flow diagram</h2><span class="spacer"></span><button class="icon-btn icon" aria-label="Expand">${icon}</button></header></section>`
  return `
<div class="fl">
  ${head}
  <div class="flow-actions">
    <button class="text-btn" data-part="textbtn">Ask Cursor</button>
    <button class="primary" data-part="primary">Solve with Cursor</button>
    <button class="icon-btn" data-part="iconbtn" aria-label="Expand">${icon}</button>
    <button class="compare-trigger" data-part="comparetrigger">Compare</button>
    <button class="chat-trigger" data-part="chattrigger">Ask Cursor</button>
    <button class="text-btn solve-issue" data-part="solveissue">Solve with Cursor</button>
  </div>
  <div class="segments" data-part="segments"><button aria-pressed="true" data-part="segment">Graph</button><button>Timeline</button></div>
  <div class="tabs" data-part="tabs"><button role="tab" aria-pressed="true" data-part="tab">Calls <span class="count" data-part="count">6</span></button><button role="tab">Issues <span class="count">3</span></button></div>
  <button class="flow" data-part="railrow"><span class="count">1</span><span class="code">PaymentAddRs</span><span class="when">700 ms</span></button>
  <span class="badge success" data-part="badge">Complete</span>
  <span class="status-code success" data-part="statuscode">200</span>
  <button class="raw-toggle" data-part="switch"><span class="switch-track" data-part="switchtrack"></span>Raw log</button>
  <table><thead><tr><th data-part="th">Call</th></tr></thead><tbody><tr><td data-part="td">Client to Gateway</td></tr></tbody></table>
</div>`
}
