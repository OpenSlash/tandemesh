import { useEffect, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { useI18n } from '../../lib/i18n'
import { cn } from '../../lib/utils'

// Open drawers, newest last: Escape closes only the one on top, so a drawer
// opened from another leaves the first open.
const openDrawers: object[] = []

export function Drawer({
  open,
  onOpenChange,
  title,
  description,
  actions,
  className,
  footer,
  children,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  description?: ReactNode
  /** Icon buttons beside the close button. */
  actions?: ReactNode
  className?: string
  /** Stays at the bottom while the content scrolls, such as an input. */
  footer?: ReactNode
  children: ReactNode
}) {
  const { t } = useI18n()
  const close = useRef(onOpenChange)
  close.current = onOpenChange
  useEffect(() => {
    if (!open) return
    const self = {}
    openDrawers.push(self)
    const onKey = (event: KeyboardEvent) => {
      // A dialog above the drawer takes the key first.
      if (event.key === 'Escape' && !event.defaultPrevented && openDrawers.at(-1) === self) close.current(false)
    }
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('keydown', onKey)
      openDrawers.splice(openDrawers.indexOf(self), 1)
    }
  }, [open])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/60" onClick={() => onOpenChange(false)}>
      <aside
        className={cn('flex h-full w-[640px] max-w-[95vw] flex-col border-l border-line bg-panel shadow-2xl', className)}
        onClick={(event) => event.stopPropagation()}
      >
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-line px-5 py-3">
          <div className="min-w-0">
            <h2 className="flex items-center gap-2 text-[14px] font-semibold tracking-tight">{title}</h2>
            {description && <div className="mt-1 text-[11.5px] text-muted">{description}</div>}
          </div>
          <div className="flex shrink-0 items-center gap-1">
            {actions}
            <button
              type="button"
              title={t('common.close')}
              aria-label={t('common.close')}
              className="flex h-7 w-7 items-center justify-center rounded-md text-muted hover:bg-panel2 hover:text-fg"
              onClick={() => onOpenChange(false)}
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{children}</div>
        {footer && <footer className="shrink-0 border-t border-line px-5 py-3">{footer}</footer>}
      </aside>
    </div>
  )
}
