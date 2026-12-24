import type { ReactNode } from 'react'
import { ToggleGroup } from 'radix-ui'
import { cn } from '../../lib/utils'

/** shadcn's toggle group with one choice: a few options side by side, such as the views of a list. */
export function Segmented<T extends string>({ value, options, onChange, clearable = false, size = 'md', label, className }: {
  value: T | ''
  options: readonly { value: T; label: ReactNode; title?: string }[]
  onChange: (value: T) => void
  /** Choosing the chosen one again gives '', which T must then include. */
  clearable?: boolean
  size?: 'md' | 'sm'
  /** What is chosen here, for screen readers. */
  label?: string
  className?: string
}) {
  return (
    <ToggleGroup.Root
      type="single"
      data-slot="toggle-group"
      aria-label={label}
      value={value}
      onValueChange={(next) => (next || clearable) && onChange(next as T)}
      className={cn('flex w-fit shrink-0 items-center gap-1 rounded-md border border-line bg-panel/60', size === 'sm' ? 'p-px' : 'p-0.5', className)}
    >
      {options.map((option) => (
        <ToggleGroup.Item
          key={option.value}
          value={option.value}
          title={option.title}
          aria-label={option.title}
          className={cn(
            'rounded text-sm text-muted outline-none transition-colors hover:text-fg focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=on]:bg-panel2 data-[state=on]:text-fg',
            size === 'sm' ? 'px-1.5 py-0.5' : typeof option.label === 'string' ? 'px-2 py-1' : 'px-1.5 py-1',
          )}
        >
          {option.label}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  )
}
