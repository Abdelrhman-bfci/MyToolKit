import { PARTS } from './page.js'

// The properties Flowline's design is held to. Font family is left out on
// purpose: the two apps ship different font stacks and only the metrics matter.
const PROPERTIES = [
  'font-size', 'font-weight', 'letter-spacing', 'color', 'background-color',
  'border-top-width', 'border-top-style', 'border-top-color',
  'border-bottom-width', 'border-radius', 'padding-top', 'padding-right',
  'padding-bottom', 'padding-left', 'height', 'column-gap', 'row-gap',
]

// Values that are allowed to differ, with the reason, in one place. Everything
// else has to match Flowline.
const EXEMPT = [
  { part: 'rail row', property: 'height', why: 'the row grows with its contents and each app names them differently' },
]

const loaded = (frame) => new Promise((resolve) => {
  if (frame.contentDocument?.readyState === 'complete' && frame.contentDocument.querySelector('.fl')) return resolve()
  frame.addEventListener('load', () => setTimeout(resolve, 120))
})

const read = (doc, selector) => {
  const el = doc.querySelector(selector)
  if (!el) return { missing: true }
  const style = doc.defaultView.getComputedStyle(el)
  const out = {}
  for (const name of PROPERTIES) out[name] = style.getPropertyValue(name)
  return out
}

const run = async () => {
  const a = document.getElementById('flowline')
  const b = document.getElementById('toolkit')
  await Promise.all([loaded(a), loaded(b)])
  const results = []
  for (const part of PARTS) {
    const left = read(a.contentDocument, part.flowline)
    const right = read(b.contentDocument, part.toolkit)
    if (left.missing || right.missing) {
      results.push({ part: part.label, property: 'element', flowline: left.missing ? 'missing' : 'found', toolkit: right.missing ? 'missing' : 'found', ok: false })
      continue
    }
    for (const name of PROPERTIES) {
      results.push({ part: part.label, property: name, flowline: left[name], toolkit: right[name], ok: left[name] === right[name] })
    }
  }
  const exempt = (row) => EXEMPT.some((e) => e.part === row.part && e.property === row.property)
  const kept = results.filter((row) => !exempt(row))
  document.getElementById('parity-result').textContent = JSON.stringify({ results: kept, exempt: EXEMPT })
  document.title = results.every((r) => r.ok) ? 'PARITY OK' : 'PARITY FAIL'
}
run()
