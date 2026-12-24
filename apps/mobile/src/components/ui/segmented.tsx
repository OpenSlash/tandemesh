import * as ToggleGroup from '@rn-primitives/toggle-group'
import { cn } from '../../lib/utils'
import { Text } from './text'

/** A few options side by side, such as the views of a list; wraps when they do not fit. */
export function Segmented<T extends string>({ value, options, onChange, label }: {
  value: T
  options: readonly { value: T; label: string }[]
  onChange: (value: T) => void
  /** What is chosen here, for screen readers. */
  label?: string
}) {
  return (
    <ToggleGroup.Root
      type="single"
      accessibilityLabel={label}
      value={value}
      // Pressing the chosen one again gives nothing, but one is always chosen.
      onValueChange={(next) => next !== undefined && onChange(next as T)}
      className="flex-row flex-wrap gap-0.5 self-start rounded-md border border-line2 p-0.5"
    >
      {options.map((option) => (
        <ToggleGroup.Item key={option.value} value={option.value} className={cn('min-h-8 justify-center rounded px-3', option.value === value && 'bg-panel2')}>
          <Text numberOfLines={1} className={cn('text-sm', option.value === value ? 'font-medium' : 'text-muted')}>{option.label}</Text>
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  )
}
