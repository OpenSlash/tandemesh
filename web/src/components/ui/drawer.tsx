import type { ReactNode } from 'react'
import { X } from 'lucide-react'
import { Dialog as SheetPrimitive } from 'radix-ui'
import { useI18n } from '../../lib/i18n'
import { cn } from '../../lib/utils'
import { Button } from './button'
import { overlay } from './dialog'

/** shadcn's sheet: a panel from the right edge, over the page. */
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
  return (
    <SheetPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <SheetPrimitive.Portal>
        <SheetPrimitive.Overlay data-slot="sheet-overlay" className={overlay} />
        <SheetPrimitive.Content
          data-slot="sheet-content"
          aria-describedby={undefined}
          // It is read before it is used: no button starts out focused.
          onOpenAutoFocus={(event) => {
            event.preventDefault()
            ;(event.currentTarget as HTMLElement).focus()
          }}
          // Radix sees the key first, but some fields use it to put away what they opened.
          onEscapeKeyDown={(event) => {
            if ((event.target as Element).closest('[data-own-escape]')) event.preventDefault()
          }}
          className={cn(
            'fixed inset-y-0 right-0 z-50 flex h-full w-[640px] max-w-[95vw] flex-col border-l border-line bg-panel shadow-lg outline-none duration-200',
            'data-[state=closed]:animate-out data-[state=closed]:slide-out-to-right data-[state=open]:animate-in data-[state=open]:slide-in-from-right',
            className,
          )}
        >
          <header className="flex shrink-0 items-start justify-between gap-3 border-b border-line px-5 py-3">
            <div className="min-w-0">
              <SheetPrimitive.Title className="flex items-center gap-2 text-base font-semibold tracking-tight">{title}</SheetPrimitive.Title>
              {description && <div className="mt-1 text-sm text-muted">{description}</div>}
            </div>
            <div className="flex shrink-0 items-center gap-1">
              {actions}
              <SheetPrimitive.Close asChild>
                <Button size="icon" variant="ghost" title={t('common.close')} aria-label={t('common.close')}>
                  <X className="h-4 w-4" />
                </Button>
              </SheetPrimitive.Close>
            </div>
          </header>
          <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{children}</div>
          {footer && <footer className="shrink-0 border-t border-line px-5 py-3">{footer}</footer>}
        </SheetPrimitive.Content>
      </SheetPrimitive.Portal>
    </SheetPrimitive.Root>
  )
}
