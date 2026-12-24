import type { ReactNode } from 'react'
import { ToggleGroup } from 'radix-ui'
import { cn } from '../../lib/utils'

/** shadcn's toggle group with one choice: a few options side by side, such as the views of a list. */
export function Segmented<T extends string>({ value, options, onChange, clearable = false, size = 'md', fill = false, label, className }: {
  value: T | ''
  options: readonly { value: T; label: ReactNode; title?: string }[]
  onChange: (value: T) => void
  /** Choosing the chosen one again gives '', which T must then include. */
  clearable?: boolean
  size?: 'md' | 'sm'
  /** Shares the whole width among the options. */
  fill?: boolean
  /** What is chosen here, for screen readers. */
  label?: string
  className?: string
}) {
  return (
    <ToggleGroup.Root
      type="single"
      data-slot="toggle-group"
      aria-label={label}
      // Radix takes '' for no choice, but here it may be an option, such as All.
      value={clearable && !value ? '' : `v:${value}`}
      onValueChange={(next) => (next || clearable) && onChange(next.slice(2) as T)}
      className={cn('flex w-fit shrink-0 items-center gap-1 rounded-md border border-line bg-panel/60', size === 'sm' ? 'p-px' : 'p-0.5', fill && 'w-full', className)}
    >
      {options.map((option) => (
        <ToggleGroup.Item
          key={option.value}
          value={`v:${option.value}`}
          title={option.title}
          aria-label={option.title}
          className={cn(
            'inline-flex items-center justify-center gap-1.5 rounded text-sm text-muted outline-none transition-colors hover:text-fg focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=on]:bg-panel2 data-[state=on]:text-fg',
            fill && 'h-7 flex-1',
            size === 'sm' ? 'px-1.5 py-0.5' : typeof option.label === 'string' ? 'px-2 py-1' : 'px-1.5 py-1',
          )}
        >
          {option.label}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  )
}
