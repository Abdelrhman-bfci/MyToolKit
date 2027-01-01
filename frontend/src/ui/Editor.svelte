<script lang="ts">
  import { onMount } from 'svelte'
  import { EditorState, Compartment, Prec } from '@codemirror/state'
  import { autocompletion, completionKeymap } from '@codemirror/autocomplete'
  import { PLSQL, SQLDialect, sql } from '@codemirror/lang-sql'
  import { EditorView, keymap, lineNumbers, highlightActiveLine, drawSelection } from '@codemirror/view'
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
  import { searchKeymap, search, highlightSelectionMatches } from '@codemirror/search'
  import { HighlightStyle, syntaxHighlighting, foldGutter, foldKeymap, bracketMatching, StreamLanguage } from '@codemirror/language'
  import { tags as t } from '@lezer/highlight'
  import { xml } from '@codemirror/lang-xml'
  import { json } from '@codemirror/lang-json'
  import { groovy } from '@codemirror/legacy-modes/mode/groovy'

  let { value = $bindable(''), lang = 'text', readonly = false, label, names = {}, onedit, onrun, ondescribe }: { value?: string; lang?: string; readonly?: boolean; label: string; names?: Record<string, string[]>; onedit?: () => void; onrun?: (whole: boolean) => void; ondescribe?: (name: string) => void } = $props()
  let host: HTMLDivElement
  let view: EditorView | undefined
  let mine = ''
  const langs = new Compartment()

  const colors = HighlightStyle.define([
    { tag: [t.tagName, t.propertyName, t.angleBracket], color: 'var(--tag)' }, { tag: t.attributeName, color: 'var(--attr)' },
    { tag: [t.string, t.attributeValue], color: 'var(--str)' }, { tag: [t.number, t.bool, t.null], color: 'var(--num)' },
    { tag: [t.keyword, t.typeName], color: 'var(--word)' }, { tag: [t.comment, t.processingInstruction], color: 'var(--soft)', fontStyle: 'italic' },
  ])
  const theme = EditorView.theme({
    '&': { height: '100%', fontSize: '12.5px', backgroundColor: 'var(--raise)', color: 'var(--ink)' }, '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--code)', lineHeight: '1.5' }, '.cm-cursor': { borderLeftColor: 'var(--ink)' },
    '.cm-gutters': { backgroundColor: 'var(--paper)', color: 'var(--soft)', border: 'none' }, '.cm-activeLine': { backgroundColor: 'transparent' },
    '&.cm-focused .cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--pick) 30%, transparent)' },
    '.cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': { backgroundColor: 'var(--pick)' },
    '.cm-panels': { backgroundColor: 'var(--board)', color: 'var(--ink)' }, '.cm-textfield, .cm-button': { backgroundImage: 'none', backgroundColor: 'var(--raise)', color: 'var(--ink)', border: '1px solid var(--line)' },
    '.cm-searchMatch': { backgroundColor: 'var(--warn)' }, '.cm-foldPlaceholder': { background: 'var(--board)', border: 'none', color: 'var(--soft)' },
  })
  const oracle = SQLDialect.define({ ...PLSQL.spec, builtin: '', doubleQuotedStrings: false, caseInsensitiveIdentifiers: true })
  // Oracle keeps plain names in capitals; they are offered in small letters.
  const small = (n: string) => (/^[A-Z][A-Z0-9_$#]*$/.test(n) ? n.toLowerCase() : n)
  const sqlExt = (n: Record<string, string[]>) => [sql({ dialect: oracle, schema: Object.fromEntries(Object.entries(n).map(([t, c]) => [small(t), c.map(small)])) }), autocompletion(), keymap.of(completionKeymap)]
  // Colouring very large answers would make typing and scrolling slow.
  const langExt = (l: string, n: number) => (n > 1_500_000 ? [] : l === 'sql' ? sqlExt(names) : l === 'xml' ? xml() : l === 'json' ? json() : l === 'groovy' ? StreamLanguage.define(groovy) : [])

  onMount(() => {
    mine = value
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: value,
        extensions: [
          lineNumbers(), foldGutter(), history(), drawSelection(), bracketMatching(), highlightActiveLine(), highlightSelectionMatches(), search({ top: true }),
          onrun ? Prec.highest(keymap.of([{ key: 'Ctrl-Enter', run: () => { onrun(false); return true } }])) : [],
          ondescribe ? Prec.highest(keymap.of([{ key: 'F4', run: () => { ondescribe(nameAt()); return true } }])) : [],
          keymap.of([...searchKeymap, ...historyKeymap, ...foldKeymap, ...defaultKeymap, indentWithTab]),
          syntaxHighlighting(colors), theme, langs.of(langExt(lang, value.length)), EditorState.readOnly.of(readonly), EditorState.tabSize.of(3),
          EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'false' }),
          EditorView.updateListener.of((u) => { if (u.docChanged && !setting) { mine = u.state.doc.toString(); value = mine; onedit?.() } }),
        ],
      }),
    })
    return () => view?.destroy()
  })
  let setting = false
  $effect(() => {
    const v = value
    if (view && v !== mine) {
      setting = true
      mine = v
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } })
      setting = false
    }
  })
  $effect(() => { const e = langExt(lang, value.length > 1_500_000 ? 2_000_000 : 0); view?.dispatch({ effects: langs.reconfigure(e) }) })
  function nameAt() {
    const s = view!.state.selection.main, l = view!.state.doc.lineAt(s.head), at = s.head - l.from
    for (const m of l.text.matchAll(/(?:[\p{L}\d_$#]+|"[^"]+")(?:\.(?:[\p{L}\d_$#]+|"[^"]+"))*/gu)) if (m.index <= at && at <= m.index + m[0].length) return m[0]
    return ''
  }
  export function selection() { const s = view!.state.selection.main; return { from: s.from, to: s.to, text: view!.state.sliceDoc(s.from, s.to) } }
  /** Replaces the selection when it is still the same text. */
  export function replace(old: string, text: string) {
    if (!view || selection().text !== old) return false
    view.dispatch(view.state.replaceSelection(text)); view.focus()
    return true
  }
  export const lineAt = (p: number) => view!.state.doc.lineAt(p).number
  export function goTo(p: number) {
    if (!view) return
    p = Math.min(p, view.state.doc.length)
    const w = view.state.wordAt(p)
    view.dispatch({ selection: w ? { anchor: w.from, head: w.to } : { anchor: p }, effects: EditorView.scrollIntoView(p, { y: 'center' }) })
    view.focus()
  }
  /** Adds text at the end and puts the cursor at its start. */
  export function append(gap: string, t: string) {
    if (!view) return 0
    const end = view.state.doc.length, at = end + gap.length
    view.dispatch({ changes: { from: end, insert: gap + t }, selection: { anchor: at } })
    view.dispatch({ effects: EditorView.scrollIntoView(at, { y: 'center' }) })
    view.focus()
    return at
  }
  export function goLine(n: number) {
    if (!view || n < 1) return
    const l = view.state.doc.line(Math.min(n, view.state.doc.lines))
    view.dispatch({ selection: { anchor: l.from, head: l.to }, effects: EditorView.scrollIntoView(l.from, { y: 'center' }) })
    view.focus()
  }
</script>

<div class="host" bind:this={host}></div>

<style>
  .host { flex: 1; min-height: 0; overflow: hidden; }
</style>
