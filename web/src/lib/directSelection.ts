import type { DirectTransport } from './api'

// Pin Auto to its visible preview. A legacy machine without a preview still
// delegates selection to the plane by omitting the field.
export function directSelection(protocols: DirectTransport[], requested: DirectTransport | 'auto') {
  const mode = requested !== 'auto' && protocols.includes(requested) ? requested : 'auto'
  return { mode, resolved: mode === 'auto' ? protocols[0] : mode } as const
}
