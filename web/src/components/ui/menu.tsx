import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { cn } from '../../lib/utils'

export const menuRow = 'flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-sm text-muted outline-none hover:bg-panel2 hover:text-fg focus-visible:bg-panel2 focus-visible:text-fg'

/** A small list of actions under a button; choosing one, Escape or a click elsewhere closes it. */
export function Menu({
  trigger,
  children,
  align = 'right',
  className,
}: {
  trigger: (props: { onClick: () => void; 'aria-haspopup': 'menu'; 'aria-expanded': boolean }) => ReactNode
  children: ReactNode
  align?: 'left' | 'right'
  className?: string
}) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (event: MouseEvent) => {
      if (!ref.current?.contains(event.target as Node)) setOpen(false)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])
  return (
    <div ref={ref} className="relative shrink-0">
      {trigger({ onClick: () => setOpen((value) => !value), 'aria-haspopup': 'menu', 'aria-expanded': open })}
      {open && (
        <div
          role="menu"
          onClick={() => setOpen(false)}
          className={cn('absolute top-8 z-50 max-h-80 w-64 overflow-y-auto rounded-md border border-line bg-panel p-1 shadow-lg', align === 'right' ? 'right-0' : 'left-0', className)}
        >
          {children}
        </div>
      )}
    </div>
  )
}

/** The actions for what was right-clicked, at the pointer. */
export function ContextMenu({ at, onClose, children }: { at: { x: number; y: number }; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  const close = useRef(onClose)
  close.current = onClose
  const [place, setPlace] = useState(at)
  useLayoutEffect(() => {
    const box = ref.current?.getBoundingClientRect()
    if (!box) return
    // Kept inside the window near its edges.
    setPlace({
      x: Math.max(4, Math.min(at.x, window.innerWidth - box.width - 4)),
      y: Math.max(4, Math.min(at.y, window.innerHeight - box.height - 4)),
    })
    ref.current?.querySelector<HTMLElement>('[role=menuitem]')?.focus({ preventScroll: true })
  }, [at.x, at.y])
  useEffect(() => {
    const onDown = (event: MouseEvent) => {
      if (!ref.current?.contains(event.target as Node)) close.current()
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') close.current()
      if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
      event.preventDefault()
      const items = [...(ref.current?.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])]
      const now = items.indexOf(document.activeElement as HTMLElement)
      items[(now + (event.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus()
    }
    const onLeave = () => close.current()
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    window.addEventListener('blur', onLeave)
    window.addEventListener('resize', onLeave)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
      window.removeEventListener('blur', onLeave)
      window.removeEventListener('resize', onLeave)
    }
  }, [])
  return createPortal(
    <div
      ref={ref}
      role="menu"
      style={{ left: place.x, top: place.y }}
      onClick={onClose}
      onContextMenu={(event) => event.preventDefault()}
      className="fixed z-50 w-56 rounded-md border border-line bg-panel p-1 shadow-lg"
    >
      {children}
    </div>,
    document.body,
  )
}
