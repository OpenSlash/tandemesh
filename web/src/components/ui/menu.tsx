import { useEffect, useRef, useState, type ReactNode } from 'react'
import { cn } from '../../lib/utils'

export const menuRow = 'flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-sm text-muted hover:bg-panel2 hover:text-fg'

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
