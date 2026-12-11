import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '../../lib/utils'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger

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
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/60" />
      <DialogPrimitive.Content
        className={cn(
          // Centred by margins: a transform can land on half a pixel and blur the text.
          'fixed inset-0 z-50 m-auto h-fit w-[440px] max-w-[calc(100vw-2rem)]',
          // Tall content scrolls inside the dialog instead of leaving the window.
          'flex max-h-[calc(100dvh-2rem)] flex-col',
          'rounded-lg border border-line2 bg-panel p-5 shadow-2xl focus:outline-none',
          className,
        )}
      >
        <div className="mb-4 flex shrink-0 items-start justify-between">
          <div>
            <DialogPrimitive.Title className="text-[14px] font-medium text-fg">
              {title}
            </DialogPrimitive.Title>
            {description && (
              <DialogPrimitive.Description className="mt-1 text-[12px] text-muted">
                {description}
              </DialogPrimitive.Description>
            )}
          </div>
          <DialogPrimitive.Close className="text-muted hover:text-fg">
            <X className="h-4 w-4" />
          </DialogPrimitive.Close>
        </div>
        {/* Not flex-1: in WebKit its zero basis leaves the dialog empty. */}
        <div className="-mx-5 min-h-0 overflow-y-auto px-5">{children}</div>
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
}
