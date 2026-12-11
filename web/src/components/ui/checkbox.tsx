import { Check } from 'lucide-react'
import { cn } from '../../lib/utils'

/** A native checkbox, drawn in the app's colours. See Switch for when to use which. */
export function Checkbox({
  checked,
  onChange,
  disabled,
  className,
  'aria-label': ariaLabel,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  disabled?: boolean
  className?: string
  'aria-label'?: string
}) {
  return (
    <span className={cn('relative inline-flex h-3.5 w-3.5 shrink-0', className)}>
      <input
        type="checkbox"
        aria-label={ariaLabel}
        checked={checked}
        disabled={disabled}
        onChange={(event) => onChange(event.target.checked)}
        className="peer m-0 h-full w-full cursor-pointer appearance-none rounded-[4px] border border-muted/60 bg-panel checked:border-fg checked:bg-fg hover:border-fg focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50"
      />
      <Check strokeWidth={3} className="pointer-events-none absolute inset-0.5 hidden h-2.5 w-2.5 text-bg peer-checked:block" />
    </span>
  )
}
