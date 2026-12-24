import { Switch as SwitchPrimitive } from 'radix-ui'
import { cn } from '../../lib/utils'

/**
 * Turns a feature or setting on and off. Picking items from a list, and
 * one-off options of a form or filter, stay checkboxes.
 */
export function Switch({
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
    <SwitchPrimitive.Root
      data-slot="switch"
      aria-label={ariaLabel}
      checked={checked}
      disabled={disabled}
      onCheckedChange={onChange}
      className={cn(
        'inline-flex h-4 w-7 shrink-0 items-center rounded-full px-0.5 outline-none transition-all',
        'data-[state=checked]:bg-ok data-[state=unchecked]:bg-line2',
        'focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50',
        className,
      )}
    >
      <SwitchPrimitive.Thumb className="pointer-events-none block size-3 rounded-full bg-white transition-transform data-[state=checked]:translate-x-3 data-[state=unchecked]:translate-x-0" />
    </SwitchPrimitive.Root>
  )
}
