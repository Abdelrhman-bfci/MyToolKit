// Design parity: renders the same components against Flowline's stylesheet and
// against the toolkit's, then compares their computed styles. Any difference
// fails with the component and the property named.
//
//   node parity/check.mjs            run the check
//   CHROME_BIN=/path/to/chrome ...   point it at a browser
//   PARITY_SKIP=1 npm run build      bypass it (prints that it was skipped)

import { createServer } from 'node:http'
import { readFile } from 'node:fs/promises'
import { spawn } from 'node:child_process'
import { existsSync } from 'node:fs'
import { extname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = fileURLToPath(new URL('.', import.meta.url))
const root = resolve(here, '..')

if (process.env.PARITY_SKIP === '1') {
  console.log('design parity: skipped (PARITY_SKIP=1)')
  process.exit(0)
}

const BROWSERS = [
  process.env.CHROME_BIN,
  'google-chrome', 'chromium', 'chromium-browser', 'chrome', 'msedge',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
].filter(Boolean)

const TYPES = {
  '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css',
  '.woff2': 'font/woff2', '.json': 'application/json', '.svg': 'image/svg+xml',
}

const serve = () => new Promise((done) => {
  const server = createServer(async (req, res) => {
    const path = decodeURIComponent((req.url || '/').split('?')[0])
    const file = join(root, path === '/' ? '/parity/index.html' : path)
    if (!file.startsWith(root)) { res.writeHead(403).end(); return }
    try {
      const body = await readFile(file)
      res.writeHead(200, { 'content-type': TYPES[extname(file)] || 'application/octet-stream' })
      res.end(body)
    } catch {
      res.writeHead(404).end('not found')
    }
  })
  server.listen(0, '127.0.0.1', () => done(server))
})

const dump = (binary, url) => new Promise((done) => {
  const child = spawn(binary, [
    '--headless=new', '--disable-gpu', '--hide-scrollbars', '--no-sandbox',
    '--virtual-time-budget=8000', '--dump-dom', url,
  ], { stdio: ['ignore', 'pipe', 'ignore'] })
  let out = ''
  child.stdout.on('data', (chunk) => { out += chunk })
  child.on('error', () => done(null))
  child.on('close', (code) => done(code === 0 ? out : null))
})

const server = await serve()
const url = `http://127.0.0.1:${server.address().port}/parity/index.html`
let html = null
for (const binary of BROWSERS) {
  if (binary.includes('/') && !existsSync(binary)) continue
  html = await dump(binary, url)
  if (html) break
}
server.close()
if (!html) {
  console.error('design parity: no browser was found. Set CHROME_BIN to Chrome or Edge, or run with PARITY_SKIP=1.')
  process.exit(1)
}
const match = /<pre id="parity-result">([\s\S]*?)<\/pre>/.exec(html)
if (!match) {
  console.error('design parity: the page did not report a result.')
  process.exit(1)
}
let results = []
let exempt = []
try {
  const text = match[1].replace(/&quot;/g, '"').replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>')
  const parsed = JSON.parse(text)
  results = parsed.results ?? parsed
  exempt = parsed.exempt ?? []
} catch {
  console.error('design parity: the result could not be read:', match[1].slice(0, 200))
  process.exit(1)
}
const bad = results.filter((r) => !r.ok)
const parts = [...new Set(results.map((r) => r.part))]
if (!bad.length) {
  console.log(`design parity: ${parts.length} components match Flowline (${results.length} values compared)`)
  for (const e of exempt) console.log(`  exempt: ${e.part} ${e.property} - ${e.why}`)
  process.exit(0)
}
console.error(`design parity: ${bad.length} of ${results.length} values differ from Flowline`)
for (const row of bad) console.error(`  ${row.part} · ${row.property}: flowline ${row.flowline} · toolkit ${row.toolkit}`)
process.exit(1)
