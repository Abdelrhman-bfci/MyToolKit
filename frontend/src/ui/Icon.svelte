<script module lang="ts">
  const PATHS = {
    db: '<ellipse cx="8" cy="3.5" rx="5.5" ry="2"/><path d="M2.5 3.5v9c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2v-9M2.5 8c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2"/>',
    api: '<path d="M2 5h11M10 2l3 3-3 3M14 11H3M6 8l-3 3 3 3"/>',
    find: '<circle cx="7" cy="7" r="4.5"/><path d="m10.5 10.5 3.5 3.5"/>',
    run: '<path d="M4.500 3v10l8-5z"/>',
    stop: '<rect x="4" y="4" width="8" height="8" rx="1"/>',
    time: '<circle cx="8" cy="8" r="5.5"/><path d="M8 4.5V8l2.500 1.500"/>',
    star: '<path d="m8 2 1.8 3.900 4.200.5-3.100 2.900.8 4.200L8 11.400l-3.700 2.100.8-4.200L2 6.400l4.200-.5z"/>',
    cols: '<rect x="2" y="3" width="12" height="10" rx="1.5"/><path d="M6 3v10M10 3v10"/>',
    row: '<rect x="2" y="3" width="12" height="10" rx="1.5"/><path d="M2 8h12"/>',
    plus: '<path d="M8 3v10M3 8h10"/>',
    out: '<path d="M8 2v8M5 7l3 3 3-3M3 13.5h10"/>',
    bin: '<path d="M3 4.5h10M6 4.5V3h4v1.500M4.500 4.500l.5 9h6l.5-9"/>',
    more: '<path d="M3.500 8h.01M8 8h.01M12.500 8h.01" stroke-width="2.4"/>',
    table: '<rect x="2" y="3" width="12" height="10" rx="1.5"/><path d="M2 6.500h12M6.500 6.500V13"/>',
    code: '<path d="M5.500 4 2 8l3.500 4M10.500 4 14 8l-3.500 4"/>',
    list: '<path d="M6 4h8M6 8h8M6 12h8M2.500 4h.01M2.500 8h.01M2.500 12h.01"/>',
    copy: '<rect x="5" y="5" width="8.5" height="8.5" rx="1.5"/><path d="M3 10.500v-7a1 1 0 0 1 1-1h6.500"/>',
    pen: '<path d="m3 13 .7-3L11 2.700 13.300 5 6 12.300z"/>',
    redo: '<path d="M13 8a5 5 0 1 1-1.500-3.500L13 6M13 2.500V6H9.500"/>',
    folder: '<path d="M2 4.500a1 1 0 0 1 1-1h3.500l1.500 2h5a1 1 0 0 1 1 1V12a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1z"/>',
    tool: '<path d="M9.500 6.500 3 13M13.500 4.500a3.300 3.300 0 0 1-4.600 3L8.500 7a3.300 3.300 0 0 1 3-4.500L10 4.500 11.500 6z"/>',
    ai: '<path d="M7 2.500 8.500 6.500 12.500 8 8.500 9.500 7 13.500 5.500 9.500 1.500 8 5.500 6.500zM13 2v3M11.500 3.500h3"/>',
    close: '<path d="m4 4 8 8M12 4l-8 8"/>',
    log: '<path d="M3 2.500h7l3 3V13.500H3z"/><path d="M10 2.500v3h3M5 8h6M5 10.500h4"/>',
    monitor: '<rect x="2" y="3" width="12" height="8.500" rx="1.500"/><path d="M6 14h4M8 11.500V14"/>',
    layers: '<path d="m8 2 6 3-6 3-6-3z"/><path d="m2 8 6 3 6-3M2 11l6 3 6-3"/>',
    shield: '<path d="M8 2 3 4v4c0 3 2.400 5 5 6 2.600-1 5-3 5-6V4z"/><path d="m5.800 8 1.600 1.600 3-3"/>',
    wallet: '<rect x="2" y="4" width="12" height="9" rx="1.600"/><path d="M2 6.500h12M10.500 9.500h.01"/>',
    switch: '<path d="M2 5.500h9M8.500 3 11 5.500 8.500 8M14 10.500H5M7.500 8 5 10.500 7.500 13"/>',
    server: '<rect x="2" y="3" width="12" height="4.500" rx="1.200"/><rect x="2" y="8.500" width="12" height="4.500" rx="1.200"/><path d="M4.500 5.200h.01M4.500 10.700h.01"/>',
    check: '<circle cx="8" cy="8" r="5.800"/><path d="m5.500 8 1.800 1.800 3.200-3.600"/>',
    alert: '<circle cx="8" cy="8" r="5.800"/><path d="M8 5v3.500M8 11h.01"/>',
    half: '<circle cx="8" cy="8" r="5.800"/><path d="M8 2.200a5.800 5.800 0 0 1 0 11.600z" fill="currentColor"/>',
    expand: '<path d="M6 2.500H2.500V6M10 2.500h3.500V6M6 13.500H2.500V10M10 13.500h3.500V10"/>',
  }
  export type IconName = keyof typeof PATHS
</script>

<script lang="ts">
  let { name }: { name: IconName } = $props()
</script>

<svg viewBox="0 0 16 16" aria-hidden="true">{@html PATHS[name]}</svg>

<style>
  svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; flex: none; }
</style>
