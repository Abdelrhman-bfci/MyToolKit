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
  { part: 'dashhead', label: 'dashboard title', flowline: '#dashboard-view .dash-head h1', toolkit: '#dashboard-view .dash-head h1' },
  { part: 'dashnote', label: 'dashboard note', flowline: '#dashboard-view .dash-note', toolkit: '#dashboard-view .dash-note' },
  { part: 'dashback', label: 'back to flows button', flowline: '#dashboard-view .dash-head .text-btn', toolkit: '#dashboard-view .dash-head .text-btn' },
  { part: 'stat', label: 'stat card', flowline: '.stat', toolkit: '.stat' },
  { part: 'statlabel', label: 'stat label', flowline: '.stat-label', toolkit: '.stat-label' },
  { part: 'statvalue', label: 'stat value', flowline: '.stat-value', toolkit: '.stat-value' },
  { part: 'statsub', label: 'stat caption', flowline: '.stat-sub', toolkit: '.stat-sub' },
  { part: 'stattile', label: 'stat tile', flowline: '.stat .tile', toolkit: '.stat .tile' },
  { part: 'dashpanelhead', label: 'dashboard panel title', flowline: '#dashboard-view .panel-head h2', toolkit: '#dashboard-view .panel-head h2' },
  { part: 'dashfoot', label: 'dashboard footnote', flowline: '.dash-foot', toolkit: '.dash-foot' },
  { part: 'dashrow', label: 'slowest request row', flowline: '.dash-row', toolkit: '.dash-row' },
  { part: 'dashname', label: 'slowest request name', flowline: '.dash-name strong', toolkit: '.dash-name strong' },
  { part: 'dashcount', label: 'slowest request sample chip', flowline: '.dash-name .count', toolkit: '.dash-name .count' },
  { part: 'dashvalue', label: 'slowest request value', flowline: '.dash-value', toolkit: '.dash-value' },
  { part: 'dashtrack', label: 'bar track', flowline: '.dash-track', toolkit: '.dash-track' },
  { part: 'dashbar', label: 'bar fill', flowline: '.dash-bar', toolkit: '.dash-bar' },
  { part: 'trendlegend', label: 'trend legend entry', flowline: '.trend-legend span', toolkit: '.trend-legend span' },
  { part: 'trendgrid', label: 'trend axis value', flowline: '.trend-grid span', toolkit: '.trend-grid span' },
  { part: 'trendaxis', label: 'trend time label', flowline: '.trend-axis span', toolkit: '.trend-axis span' },
  { part: 'trendtip', label: 'trend tooltip', flowline: '.trend-tip', toolkit: '.trend-tip' },
  { part: 'dashsearch', label: 'breakdown search', flowline: '.dash-table .search-box', toolkit: '.dash-table .search-box' },
  { part: 'dashsort', label: 'breakdown sort button', flowline: '.dash-table th button', toolkit: '.dash-table th button' },
  { part: 'dashtd', label: 'breakdown cell', flowline: '.dash-table td', toolkit: '.dash-table td' },
  { part: 'dashoutcomes', label: 'status bar', flowline: '.dash-outcomes', toolkit: '.dash-outcomes' },
  { part: 'historypanel', label: 'history panel', flowline: '.history-panel', toolkit: '.history-panel' },
  { part: 'historytools', label: 'history toolbar', flowline: '.history-tools', toolkit: '.history-tools' },
  { part: 'historystatus', label: 'history status', flowline: '.history-status', toolkit: '.history-status' },
  { part: 'historyday', label: 'history day heading', flowline: '.history-list h3', toolkit: '.history-list h3' },
  { part: 'historyentry', label: 'history row', flowline: '.history-entry', toolkit: '.history-entry' },
  { part: 'reopenlog', label: 'history open button', flowline: '.reopen-log', toolkit: '.reopen-log' },
  { part: 'reopenname', label: 'history file name', flowline: '.reopen-log strong', toolkit: '.reopen-log strong' },
  { part: 'historytile', label: 'history file tile', flowline: '.history-entry .tile', toolkit: '.history-entry .tile' },
  { part: 'historypath', label: 'history folder', flowline: '.history-path', toolkit: '.history-path' },
  { part: 'reopentime', label: 'history time', flowline: '.reopen-log time', toolkit: '.reopen-log time' },
  { part: 'historyfooter', label: 'history footer', flowline: '.history-footer', toolkit: '.history-footer' },
  { part: 'historyhint', label: 'history hint', flowline: '.history-hint', toolkit: '.history-hint' },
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

  <div id="dashboard-view">
    <div class="dash-head">
      <div class="grow"><h1>Request performance</h1><p class="dash-note">Inbound requests · First request to last response</p></div>
      <button class="text-btn">Back to flows</button>
    </div>
    <div class="stat-row">
      <div class="stat panel blue">
        <div class="row"><span class="stat-label">Measured requests</span><div class="spacer"></div><div class="tile">${icon}</div></div>
        <strong class="stat-value">24</strong>
        <span class="stat-sub">2 missing timings</span>
      </div>
    </div>
    <div class="dash-charts">
      <section class="panel trend-panel">
        <header class="panel-head"><h2>Latency over time</h2><span class="spacer"></span><div class="row trend-legend"><span>Average</span><span class="p95">P95</span></div></header>
        <div class="trend-body">
          <div class="trend-plot"><div class="trend-grid" style="bottom: 20%"><span>5 s</span></div></div>
          <div class="trend-axis"><span style="left: 10%">13:10</span></div>
        </div>
        <div class="dash-foot">${icon}Select an interval to inspect individual requests.</div>
      </section>
      <section class="panel dash-panel">
        <header class="panel-head"><h2>Slowest requests</h2></header>
        <div class="dash-rows">
          <button class="dash-row"><div class="dash-name"><strong>LookupRq</strong><span class="count">n=3</span><span class="spacer"></span><span class="dash-value">15.9 s</span></div><div class="dash-track"><span class="dash-bar" style="width: 60%"></span></div></button>
        </div>
      </section>
    </div>
    <section class="panel dash-table">
      <header class="panel-head"><h2>Request breakdown</h2><span class="count">12</span><span class="spacer"></span><label class="search-box">${icon}<input type="search" placeholder="Find a request code" /></label></header>
      <div class="breakdown">
        <table><thead><tr><th><button>Average</button></th></tr></thead>
          <tbody><tr><td><div class="row"><div class="dash-outcomes"><span class="success" style="width: 80%"></span></div>${icon}</div></td></tr></tbody></table>
      </div>
      <div class="dash-foot">${icon}P95 is the 95th percentile.</div>
    </section>
  </div>
  <div class="trend-tip"><strong>13:10 – 13:20</strong><span>5 requests</span></div>
  <div class="history-panel">
    <div class="row history-tools"><label class="search-box grow"><input type="search" placeholder="Search by file or folder" /></label><button class="primary">Open logs</button></div>
    <div class="history-status">Could not read recent logs.</div>
    <div class="history-list">
      <h3>Today</h3>
      <div class="row history-entry">
        <button class="reopen-log"><span class="tile violet">${icon}</span><div class="grow"><div class="row"><strong>gateway.log</strong><span class="count">2 files</span><span class="badge success">Current</span></div><div class="history-path">C:\logs\</div></div><time>09:23 PM</time>${icon}</button>
        <button class="icon-btn">${icon}</button>
      </div>
    </div>
    <div class="row history-footer"><button class="raw-toggle"><span class="switch-track"></span>Reopen last logs on startup</button></div>
    <p class="history-hint">Flowline saves file paths and opening times here.</p>
  </div>
</div>`
}
