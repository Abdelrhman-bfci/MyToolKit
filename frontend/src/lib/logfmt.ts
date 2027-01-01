import type { LogFlow } from './api'

export const clock = (ms?: number) => (ms == null ? '—' : new Date(ms).toLocaleTimeString('en-GB'))

export const dateTime = (ms?: number) => (ms == null ? 'Unknown time' : new Date(ms).toLocaleString('en-GB', { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', second: '2-digit' }))

export const took = (ms?: number) => {
  if (ms == null || ms < 0) return '—'
  if (ms < 1000) return Math.round(ms) + ' ms'
  if (ms < 10000) return (ms / 1000).toFixed(2) + ' s'
  if (ms < 60000) return (ms / 1000).toFixed(1) + ' s'
  const rounded = Math.round(ms / 1000), minutes = Math.floor(rounded / 60), seconds = rounded % 60
  return seconds ? `${minutes} min ${seconds} s` : `${minutes} min`
}

export const stateTone = (f: LogFlow) => (f.state === 'error' ? 'bad' : f.state === 'success' || f.state === 'ok' ? 'ok' : 'warn')

export const stateName = (f: LogFlow) => (f.state === 'error' ? 'Failed' : f.state === 'success' || f.state === 'ok' ? 'Complete' : 'Partial')

export const shortService = (name?: string) => {
  const text = (name ?? '').trim()
  if (!text) return 'Unknown'
  return text.replace(/\s*\(.*?\)\s*$/, '') || text
}

export const threadLabel = (f: LogFlow) => (f.threads?.length ? `${f.threads.length} threads` : f.thread ?? '')

/** What a comparison row calls one side, the way the compare screen names it. */
export const sideLabel = (side: any) => {
  if (!side) return '—'
  const parts = [side.caller ?? side.kind, side.service ?? side.code ?? side.name]
  return parts.filter(Boolean).join(' · ')
}
/** The values a comparison row shows for one side. */
export const sideValue = (side: any) => {
  if (!side) return ''
  const bits = [side.code, side.status, side.duration != null ? took(side.duration) : side.value, side.offset != null ? '+' + took(side.offset) : '']
  return bits.filter((x) => x != null && x !== '').join(' · ')
}
