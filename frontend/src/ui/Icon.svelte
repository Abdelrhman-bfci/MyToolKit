<script module lang="ts">
  import { ALIAS, ICONS } from './icons'
  export type IconName = keyof typeof ICONS | keyof typeof ALIAS
  /** Flowline's own glyph set: lucide's paths at lucide's 24 unit grid. */
  export const path = (name: string) => ICONS[name] ?? ICONS[ALIAS[name as keyof typeof ALIAS]] ?? ''
</script>

<script lang="ts">
  let { name, size = 17 }: { name: IconName; size?: number } = $props()
  const inner = $derived(path(name))
</script>

<svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{@html inner}</svg>
