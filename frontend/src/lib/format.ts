interface N { open: string; close: string; kids: (N | string)[] }
const TOK = /<!--[\s\S]*?-->|<!\[CDATA\[[\s\S]*?\]\]>|<\?[\s\S]*?\?>|<(?:[^>"']|"[^"]*"|'[^']*')*>|[^<]+/g

/** Indents XML, or puts it on one line. Text is never changed; an element that mixes text and elements stays as it is. */
export function formatXml(src: string, small = false): string {
  const root: N = { open: '', close: '', kids: [] }
  const stack = [root]
  let used = 0
  for (const m of src.matchAll(TOK)) {
    const t = m[0]
    if (m.index !== used) throw new Error('This is not valid XML')
    used += t.length
    const top = stack[stack.length - 1]
    if (t.startsWith('</')) {
      if (stack.length < 2 || top.open.match(/^<([^\s/>]+)/)![1] !== t.match(/^<\/([^\s>]+)/)?.[1]) throw new Error(`This is not valid XML: ${t} closes nothing`)
      top.close = t
      stack.pop()
    } else if (/^<[^!?]/.test(t) && !t.endsWith('/>')) {
      const n: N = { open: t, close: '', kids: [] }
      top.kids.push(n)
      stack.push(n)
    } else top.kids.push(t)
  }
  if (used !== src.length || stack.length > 1) throw new Error('This is not valid XML: ' + (stack.length > 1 ? stack[stack.length - 1].open + ' is not closed' : 'it ends too early'))
  const isText = (k: N | string) => typeof k === 'string' && (!k.startsWith('<') || k.startsWith('<![CDATA['))
  const raw = (k: N | string): string => (typeof k === 'string' ? k : k.open + k.kids.map(raw).join('') + k.close)
  const out: string[] = []
  const walk = (k: N | string, pad: string) => {
    if (typeof k === 'string') { if (k.trim()) out.push(pad + k.trim()); return }
    if (!k.kids.length || k.kids.every(isText) || k.kids.some((c) => isText(c) && (c as string).trim())) { out.push(pad + raw(k)); return }
    out.push(pad + k.open)
    for (const c of k.kids) walk(c, small ? '' : pad + '   ')
    out.push(pad + k.close)
  }
  for (const k of root.kids) walk(k, '')
  return out.join(small ? '' : '\n')
}

/** Indents JSON without parsing numbers, so long ids keep every digit. */
export function formatJson(src: string): string {
  const toks = src.match(/"(?:[^"\\]|\\.)*"|\$\{[^}]*\}|[{}[\],:]|[^\s{}[\],:"]+/g) ?? []
  if (toks.join('') !== src.replace(/"(?:[^"\\]|\\.)*"|\$\{[^}]*\}|\s+/g, (m) => (/^\s/.test(m) ? '' : m))) throw new Error('This is not valid JSON')
  let out = '', pad = ''
  toks.forEach((t, i) => {
    const prev = toks[i - 1], next = toks[i + 1]
    if (t === '{' || t === '[') {
      out += t
      if (next !== '}' && next !== ']') out += '\n' + (pad += '  ')
    } else if (t === '}' || t === ']') {
      if (prev !== '{' && prev !== '[') out += '\n' + (pad = pad.slice(2))
      out += t
    } else if (t === ',') out += ',\n' + pad
    else if (t === ':') out += ': '
    else out += t
  })
  return out
}
export const langOf = (s: string) => { const t = s.slice(0, 200).trimStart(); return t[0] === '<' ? 'xml' : t[0] === '{' || t[0] === '[' ? 'json' : 'text' }
export function pretty(s: string): string {
  const l = langOf(s)
  return l === 'xml' ? formatXml(s) : l === 'json' ? formatJson(s) : s
}
export const size = (n: number) => (n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KB' : (n / 1048576).toFixed(1) + ' MB')
export const took = (ms: number) => (ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(2) + ' s')
