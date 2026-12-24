import * as React from 'react'
import { cn } from '../../lib/utils'

/** The edge, focus ring and disabled look every field shares. */
export const field = cn(
  'w-full min-w-0 rounded-md border border-line2 bg-panel px-2.5 text-base text-fg outline-none transition-[color,box-shadow] placeholder:text-dim',
  'focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-err',
)

export function Input({ className, ...props }: React.ComponentProps<'input'>) {
  return <input data-slot="input" className={cn(field, 'h-8', className)} {...props} />
}
