import * as React from 'react'
import { X } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import { useI18n } from '../../lib/i18n'
import { cn } from '../../lib/utils'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger

export const overlay = 'fixed inset-0 z-50 bg-black/60 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0'

export function DialogContent({
  className,
  children,
  title,
  description,
}: {
  className?: string
  children: React.ReactNode
  title: string
  description?: string
}) {
  const { t } = useI18n()
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay data-slot="dialog-overlay" className={overlay} />
      <DialogPrimitive.Content
        data-slot="dialog-content"
        className={cn(
          // Centred by margins: a transform can land on half a pixel and blur the text.
          'fixed inset-0 z-50 m-auto h-fit w-[440px] max-w-[calc(100vw-2rem)]',
          // Tall content scrolls inside the dialog instead of leaving the window.
          'flex max-h-[calc(100dvh-2rem)] flex-col',
          'rounded-lg border border-line2 bg-panel p-5 shadow-lg outline-none duration-200',
          'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
          className,
        )}
      >
        <div className="mb-4 flex shrink-0 items-start justify-between">
          <div>
            <DialogPrimitive.Title className="text-base font-medium text-fg">
              {title}
            </DialogPrimitive.Title>
            {description && (
              <DialogPrimitive.Description className="mt-1 text-sm text-muted">
                {description}
              </DialogPrimitive.Description>
            )}
          </div>
          <DialogPrimitive.Close
            aria-label={t('common.close')}
            className="rounded-xs text-muted outline-none transition-colors hover:text-fg focus-visible:ring-[3px] focus-visible:ring-ring/50"
          >
            <X className="h-4 w-4" />
          </DialogPrimitive.Close>
        </div>
        {/* Not flex-1: in WebKit its zero basis leaves the dialog empty. */}
        <div className="-mx-5 -my-1 min-h-0 overflow-y-auto px-5 py-1">{children}</div>
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
}
