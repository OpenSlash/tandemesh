import { useEffect, useRef, useState } from 'react'

/** The row a step away from the current one; the first or last when there is none yet. */
export function rowAt(ids: readonly string[], current: string, step: 1 | -1): string {
  const at = ids.indexOf(current)
  if (at < 0) return (step > 0 ? ids[0] : ids[ids.length - 1]) ?? ''
  return ids[at + step] ?? current
}

/** The row to stand on once the current one leaves the list. */
export function rowAfter(ids: readonly string[], current: string): string {
  const at = ids.indexOf(current)
  return ids[at + 1] ?? ids[at - 1] ?? ''
}

/** Whether a key press is text for a field or a terminal, or a shortcut of something else. */
export function isPlainKey(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey || e.isComposing || e.keyCode === 229) return false
  return !(e.target instanceof Element && e.target.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"]), .xterm'))
}

const LAYER = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]'

/** How the current row looks; for the element that `row` marks. */
export const CURRENT_ROW = 'data-[current]:bg-panel2/60 data-[current]:shadow-[inset_2px_0_var(--color-accent)]'

/**
 * Moves through a list with J and K and acts on the current row. No row is
 * current until J or K is pressed, so a stray key does nothing. `leave` holds
 * the keys that take the row out of the list: the next one becomes current,
 * unless the key does not apply to the row and returns false.
 */
export function useListKeys(ids: readonly string[], { open, leave = {} }: { open: (id: string) => void; leave?: Record<string, ((id: string) => void | false) | undefined> }) {
  const [current, setCurrent] = useState('')
  const latest = useRef({ ids, open, leave, current })
  latest.current = { ids, open, leave, current }
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const moving = e.key === 'j' || e.key === 'k'
      // Held down, J and K keep going; an action must not repeat.
      if (!isPlainKey(e) || (e.repeat && !moving)) return
      if (document.querySelector(LAYER)) return
      const { ids, open, leave, current } = latest.current
      const go = (id: string) => {
        latest.current.current = id
        setCurrent(id)
        document.querySelector(`[data-row="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' })
      }
      if (moving) {
        e.preventDefault()
        // Enter is for the row now, not for the button clicked last.
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur()
        go(rowAt(ids, current, e.key === 'j' ? 1 : -1))
        return
      }
      if (!ids.includes(current)) return
      if (e.key === 'Enter') {
        // A focused button or link answers Enter itself.
        if (e.target instanceof Element && e.target.closest('a, button')) return
        e.preventDefault()
        open(current)
        return
      }
      const act = leave[e.key]
      if (!act) return
      e.preventDefault()
      if (act(current) !== false) go(rowAfter(ids, current))
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])
  return (id: string) => ({ 'data-row': id, 'data-current': id === current ? '' : undefined })
}
