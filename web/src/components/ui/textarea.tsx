import * as React from 'react'
import { cn } from '../../lib/utils'

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <textarea
      ref={ref}
      className={cn(
        'w-full rounded-md border border-line2 bg-panel px-2.5 py-1.5 text-[13px] leading-5 text-fg placeholder:text-muted/70',
        'focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent/40',
        className,
      )}
      {...props}
    />
  ),
)
Textarea.displayName = 'Textarea'
