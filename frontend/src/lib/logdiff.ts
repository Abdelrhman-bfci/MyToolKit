export interface DiffLine { line: number; text: string }
export interface DiffPart { text: string; changed: boolean }
export interface DiffRow { a?: DiffLine; b?: DiffLine; different: boolean; marks?: [DiffPart[], DiffPart[]] }

/** Splits a log into numbered lines, keeping the text exactly as it was read. */
export function splitLines(text: string): DiffLine[] {
  return text.split(/\r\n|\r|\n/).map((line, i) => ({ line: i + 1, text: line }))
}

/** The part of a line that has to match for two lines to count as the same. */
export function key(line: string): string {
  return line
    .replace(/^\s*\d{4}-\d\d-\d\d[ T][\d:.,]+/, '')
    .replace(/^\s*\[\d{1,2}\/\d{1,2}\/\d{2,4} [^\]]*\]/, '')
    .replace(/^\s*\d\d?-[A-Za-z]{3}-\d{4} [\d:.]+/, '')
    .replace(/\b(?:worker|task|thread|pool|span)[- ]?[\w.-]*\d[\w.-]*/gi, '')
    .replace(/\b(?:rq|req|request|corr|correlation|trace|msg|message|txn|transaction)[-_]?[a-z0-9]*\d[a-z0-9-]*/gi, '')
    .replace(/\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/gi, '')
    .replace(/\b(?:elapsed|duration|took)[:=]?\s*\d+(?:\.\d+)?\s*(?:ms|s|seconds?|milliseconds?)\b/gi, '')
    .replace(/\s+/g, ' ')
    .trim()
}

const same = (x: DiffLine, y: DiffLine) => key(x.text) === key(y.text)

/** Marks the words that differ between two lines that are already known to differ. */
export function inlineDiff(a: string, b: string): [DiffPart[], DiffPart[]] {
  const x = a.split(/(\s+)/)
  const y = b.split(/(\s+)/)
  if (x.length * y.length > 400_000) return [[{ text: a, changed: true }], [{ text: b, changed: true }]]
  const table: Uint32Array[] = Array.from({ length: x.length + 1 }, () => new Uint32Array(y.length + 1))
  for (let i = x.length - 1; i >= 0; i--) {
    for (let j = y.length - 1; j >= 0; j--) {
      table[i][j] = x[i] === y[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1])
    }
  }
  const left: boolean[] = new Array(x.length).fill(true)
  const right: boolean[] = new Array(y.length).fill(true)
  let i = 0, j = 0
  while (i < x.length && j < y.length) {
    if (x[i] === y[j]) { left[i++] = false; right[j++] = false }
    else if (table[i + 1][j] >= table[i][j + 1]) i++
    else j++
  }
  const parts = (tokens: string[], flags: boolean[]) => {
    const out: DiffPart[] = []
    tokens.forEach((text, k) => {
      const changed = flags[k] && text.trim() !== ''
      const last = out[out.length - 1]
      if (last && last.changed === changed) last.text += text
      else out.push({ text, changed })
    })
    return out
  }
  return [parts(x, left), parts(y, right)]
}

/** Aligns two logs on their longest common subsequence, timestamps and IDs ignored. */
export function diffLines(a: DiffLine[], b: DiffLine[]): DiffRow[] {
  let head = 0
  while (head < a.length && head < b.length && same(a[head], b[head])) head++
  let tail = 0
  while (tail < a.length - head && tail < b.length - head && same(a[a.length - 1 - tail], b[b.length - 1 - tail])) tail++
  const left = a.slice(head, a.length - tail)
  const right = b.slice(head, b.length - tail)

  const pairs: [DiffLine | null, DiffLine | null][] = []
  if (left.length * right.length > 4_000_000) {
    // Too large for a full table: pair by position, which still lines both sides up.
    for (let i = 0; i < Math.max(left.length, right.length); i++) pairs.push([left[i] ?? null, right[i] ?? null])
  } else {
    const table: Uint32Array[] = Array.from({ length: left.length + 1 }, () => new Uint32Array(right.length + 1))
    for (let i = left.length - 1; i >= 0; i--) {
      for (let j = right.length - 1; j >= 0; j--) {
        table[i][j] = same(left[i], right[j]) ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1])
      }
    }
    const raw: [DiffLine | null, DiffLine | null][] = []
    let i = 0, j = 0
    while (i < left.length && j < right.length) {
      if (same(left[i], right[j])) raw.push([left[i++], right[j++]])
      else if (table[i + 1][j] >= table[i][j + 1]) raw.push([left[i++], null])
      else raw.push([null, right[j++]])
    }
    while (i < left.length) raw.push([left[i++], null])
    while (j < right.length) raw.push([null, right[j++]])
    // A replaced run reads better side by side than as a block of removals then additions.
    let k = 0
    while (k < raw.length) {
      if (raw[k][0] && raw[k][1]) { pairs.push(raw[k++]); continue }
      let end = k
      while (end < raw.length && !(raw[end][0] && raw[end][1])) end++
      const gone = raw.slice(k, end).map((r) => r[0]).filter((l): l is DiffLine => !!l)
      const added = raw.slice(k, end).map((r) => r[1]).filter((l): l is DiffLine => !!l)
      for (let q = 0; q < Math.max(gone.length, added.length); q++) pairs.push([gone[q] ?? null, added[q] ?? null])
      k = end
    }
  }

  const rows: DiffRow[] = []
  for (let i = 0; i < head; i++) rows.push({ a: a[i], b: b[i], different: false })
  for (const [x, y] of pairs) {
    const different = !x || !y || !same(x, y)
    rows.push(different && x && y ? { a: x, b: y, different, marks: inlineDiff(x.text, y.text) } : { a: x ?? undefined, b: y ?? undefined, different })
  }
  for (let i = 0; i < tail; i++) rows.push({ a: a[a.length - tail + i], b: b[b.length - tail + i], different: false })
  return rows
}
