// The one message at the bottom of the window: what was just done, and how to take it back.
export interface Toast {
  text: string
  tone?: 'err'
  undo?: () => Promise<unknown>
}

const SHOWN_MS = 8000

let current: Toast | null = null
let timer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

export function showToast(next: Toast | null) {
  current = next
  clearTimeout(timer)
  if (next) timer = setTimeout(() => showToast(null), SHOWN_MS)
  listeners.forEach((listener) => listener())
}

export const currentToast = () => current

export function onToast(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}
