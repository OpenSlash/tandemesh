import { useEffect, useRef, type KeyboardEvent, type PointerEvent } from 'react'
import { cn } from '../../lib/utils'

/**
 * A vertical bar that resizes the pane on its `edge` side: drag it, or
 * focus it and use the arrow keys. Callers clamp and keep the width.
 */
export function ResizeHandle({
  measure,
  onResize,
  edge,
  label,
  className,
}: {
  /** The pane's width when a drag starts. */
  measure: () => number
  onResize: (width: number) => void
  /** Which side of the pane the bar sits on. */
  edge: 'left' | 'right'
  label: string
  className?: string
}) {
  const drag = useRef<{ x: number; width: number } | null>(null)
  const sign = edge === 'right' ? 1 : -1
  const up = () => {
    drag.current = null
    document.body.style.userSelect = ''
    document.body.style.cursor = ''
  }
  const down = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    e.preventDefault()
    e.currentTarget.setPointerCapture(e.pointerId)
    drag.current = { x: e.clientX, width: measure() }
    document.body.style.userSelect = 'none'
    document.body.style.cursor = 'col-resize'
  }
  // Hiding the panel mid-drag removes the bar before it hears the pointer lift.
  useEffect(() => () => {
    if (drag.current) up()
  }, [])
  const move = (e: PointerEvent<HTMLDivElement>) => {
    if (drag.current) onResize(drag.current.width + sign * (e.clientX - drag.current.x))
  }
  const key = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.key === 'ArrowRight' ? 16 : e.key === 'ArrowLeft' ? -16 : 0
    if (!step) return
    e.preventDefault()
    onResize(measure() + sign * step)
  }
  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      title={label}
      tabIndex={0}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
      onLostPointerCapture={up}
      onKeyDown={key}
      className={cn(
        'relative z-10 w-px shrink-0 cursor-col-resize bg-line transition-colors hover:bg-accent2/60 focus-visible:bg-accent2/60 focus-visible:outline-none',
        // A wider invisible grip than the visible line.
        'before:absolute before:inset-y-0 before:-left-1.5 before:-right-1.5 before:content-[""]',
        className,
      )}
    />
  )
}
