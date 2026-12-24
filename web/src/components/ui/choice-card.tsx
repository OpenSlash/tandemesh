import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

/** One of a few options laid out as cards, for a choice that needs more than a word to explain. */
export function ChoiceCard({ active, className, ...props }: ComponentProps<'button'> & { active: boolean }) {
  return (
    <button
      type="button"
      data-slot="choice-card"
      aria-pressed={active}
      className={cn(
        'rounded-md border p-3 text-left outline-none transition-colors focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50',
        active ? 'border-accent2/60 bg-panel2 text-fg' : 'border-line2 text-muted hover:text-fg',
        className,
      )}
      {...props}
    />
  )
}
