import { Children, Fragment, isValidElement, type CSSProperties, type ReactNode } from 'react'
import { Check, ChevronDown } from 'lucide-react'
import { Select as SelectPrimitive } from 'radix-ui'
import { cn } from '../../lib/utils'

export interface PickerOption {
  value: string
  label: string
  icon?: ReactNode
  hint?: string
  /** Shown after the label while the list is closed. */
  detail?: string
  trailing?: ReactNode
  disabled?: boolean
  /** Set apart from the options before it by a line. */
  divided?: boolean
  /** Consecutive options of one group share a heading. */
  group?: { id: string; label: ReactNode }
}

interface PickerProps {
  value: string
  options: PickerOption[]
  onChange: (value: string) => void
  className?: string
  style?: CSSProperties
  placeholder?: string
  /**
   * For filters: what is chosen here. The button always says it, followed by
   * the choice unless that is the empty one, which stands for no filter.
   */
  name?: string
  /** For toolbars: an icon that stands for what is chosen here, before the choice. */
  leading?: ReactNode
  ariaLabel?: string
  title?: string
  /** md for forms, sm for filters and toolbars. */
  size?: 'md' | 'sm'
  /** A borderless button for toolbars. */
  compact?: boolean
  disabled?: boolean
  autoFocus?: boolean
}

// Radix keeps the empty value for "nothing chosen"; here it is a choice, such as "All".
const PREFIX = 'v:'

/**
 * The app's dropdown: shadcn's select, for options given as data, which may
 * have icons, hints and headings.
 */
export function Picker({
  value,
  options,
  onChange,
  className,
  style,
  placeholder,
  name,
  leading,
  ariaLabel,
  title,
  size = 'md',
  compact = false,
  disabled = false,
  autoFocus,
}: PickerProps) {
  const selected = options.find((option) => option.value === value)
  return (
    <SelectPrimitive.Root value={PREFIX + value} onValueChange={(next) => onChange(next.slice(PREFIX.length))} disabled={disabled}>
      <span style={style} className={cn('relative block min-w-0', size === 'sm' && 'w-fit max-w-[260px]', className)}>
        <SelectPrimitive.Trigger
          data-slot="select-trigger"
          aria-label={ariaLabel}
          title={title}
          autoFocus={autoFocus}
          className={cn(
            'flex w-full min-w-0 items-center gap-2 rounded-md px-2 text-left text-sm font-normal text-fg outline-none transition-[color,box-shadow]',
            'focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50',
            size === 'sm' ? 'h-7' : 'h-8',
            compact ? 'h-7 text-muted hover:bg-panel2 hover:text-fg' : 'border border-line2 bg-panel',
          )}
        >
          {leading}
          {name && <span className={cn('shrink-0', value && 'text-muted')}>{name}</span>}
          {selected?.icon}
          {(!name || value) && <span className="truncate">{selected?.label ?? placeholder ?? ''}</span>}
          {/* A compact one sits in a toolbar: its list explains the choices. */}
          {!compact && (selected?.detail || selected?.hint) && (
            <span className="truncate text-xs text-muted">{selected.detail ?? selected.hint}</span>
          )}
          {selected?.trailing}
          <ChevronDown className="ml-auto h-3.5 w-3.5 shrink-0 text-muted" />
        </SelectPrimitive.Trigger>
      </span>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content
          data-slot="select-content"
          position="popper"
          sideOffset={4}
          collisionPadding={8}
          // React hands a portal's clicks to its parents, which may be a clickable row.
          onClick={(event) => event.stopPropagation()}
          className={cn(
            'z-50 max-h-[min(18rem,var(--radix-select-content-available-height))] min-w-(--radix-select-trigger-width) max-w-[max(var(--radix-select-trigger-width),min(480px,100vw-16px))] origin-(--radix-select-content-transform-origin) overflow-hidden rounded-md border border-line2 bg-panel text-fg shadow-md',
            'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
          )}
        >
          <SelectPrimitive.Viewport className="p-1">
            {groupsOf(options).map(({ group, options: items }, index) => (
              <SelectPrimitive.Group key={`${group?.id ?? ''}:${index}`}>
                {group && (
                  <SelectPrimitive.Label className="flex items-center gap-1.5 px-2 pb-0.5 pt-1.5 text-xs uppercase tracking-wider text-dim">
                    {group.label}
                  </SelectPrimitive.Label>
                )}
                {items.map((option) => (
                  <Fragment key={option.value}>
                    {option.divided && <SelectPrimitive.Separator className="-mx-1 my-1 h-px bg-line" />}
                    <SelectPrimitive.Item
                      data-slot="select-item"
                      value={PREFIX + option.value}
                      textValue={option.label}
                      disabled={option.disabled}
                      className="relative flex cursor-default select-none items-center gap-2 whitespace-nowrap rounded-sm py-1.5 pl-2 pr-8 text-sm text-fg/90 outline-none focus:bg-panel2 data-[disabled]:text-dim data-[state=checked]:text-fg"
                    >
                      {option.icon}
                      <span className="truncate"><SelectPrimitive.ItemText>{option.label || ' '}</SelectPrimitive.ItemText></span>
                      {option.hint && <span className="truncate text-xs text-muted">{option.hint}</span>}
                      {option.trailing}
                      <SelectPrimitive.ItemIndicator className="absolute right-2">
                        <Check className="h-3.5 w-3.5 text-accent2" />
                      </SelectPrimitive.ItemIndicator>
                    </SelectPrimitive.Item>
                  </Fragment>
                ))}
              </SelectPrimitive.Group>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}

/** Runs of options under one heading. */
function groupsOf(options: PickerOption[]) {
  const groups: { group?: PickerOption['group']; options: PickerOption[] }[] = []
  for (const option of options) {
    const last = groups.at(-1)
    if (last && last.group?.id === option.group?.id) last.options.push(option)
    else groups.push({ group: option.group, options: [option] })
  }
  return groups
}

function textOf(node: ReactNode): string {
  return Children.toArray(node)
    .map((child) => (typeof child === 'string' || typeof child === 'number' ? String(child) : ''))
    .join('')
}

function optionsOf(children: ReactNode, group?: PickerOption['group']): PickerOption[] {
  return Children.toArray(children).flatMap((child): PickerOption[] => {
    if (!isValidElement<{ value?: string | number; label?: string; disabled?: boolean; children?: ReactNode }>(child)) return []
    const { props } = child
    if (child.type === Fragment) return optionsOf(props.children, group)
    if (child.type === 'optgroup') return optionsOf(props.children, { id: props.label ?? '', label: props.label })
    if (child.type !== 'option') return []
    const label = textOf(props.children)
    return [{ value: String(props.value ?? label), label, disabled: props.disabled, group }]
  })
}

/**
 * The app's dropdown, its choices written as `option` and `optgroup` as in a
 * native select. Those hold text only, so `icon` gives the icon of a value.
 */
export function Select({
  value,
  onChange,
  children,
  icon,
  ...rest
}: Omit<PickerProps, 'value' | 'options' | 'placeholder'> & {
  value: string | number
  children: ReactNode
  icon?: (value: string) => ReactNode
}) {
  const options = optionsOf(children).map((option) => (icon ? { ...option, icon: icon(option.value) } : option))
  const current = String(value)
  // As in a native select, a value no longer listed shows the first choice.
  const shown = options.some((option) => option.value === current) ? current : options[0]?.value ?? ''
  return (
    <Picker {...rest} value={shown} options={options} onChange={(next) => next !== current && onChange(next)} />
  )
}
