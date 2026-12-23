import {
  Children,
  Fragment,
  isValidElement,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { createPortal } from 'react-dom'
import { Check, ChevronDown } from 'lucide-react'
import { cn, isComposing } from '../../lib/utils'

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

const TYPEAHEAD_MS = 600

/**
 * The app's dropdown. It is drawn here because a native select looks
 * different on every platform and cannot hold icons. It closes on a click
 * outside, Escape, Tab or when what it hangs on scrolls.
 *
 * The list is rendered on the dialog it sits in, or on the page, so a
 * scrolling container such as a dialog body cannot clip it. Focus stays on
 * the button, so a dialog's focus trap does not see the list.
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
  const [open, setOpen] = useState(false)
  const [highlight, setHighlight] = useState(-1)
  const [layer, setLayer] = useState<{ host: HTMLElement; style: CSSProperties } | null>(null)
  const rootRef = useRef<HTMLSpanElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const typed = useRef({ text: '', at: 0 })
  const id = useId()
  const selected = options.find((option) => option.value === value)

  const show = () => {
    const button = buttonRef.current
    if (!button) return
    const rect = button.getBoundingClientRect()
    const dialog = button.closest<HTMLElement>('[role="dialog"]')
    const below = window.innerHeight - rect.bottom - 12
    const above = rect.top - 12
    const up = below < 160 && above > below
    // A dialog is fixed, so it positions what it contains, from inside its border.
    const box = dialog?.getBoundingClientRect()
    const origin = box
      ? { top: box.top + dialog!.clientTop, left: box.left + dialog!.clientLeft, bottom: box.bottom - dialog!.clientTop }
      : { top: 0, left: 0, bottom: window.innerHeight }
    setLayer({
      host: dialog ?? document.body,
      style: {
        position: dialog ? 'absolute' : 'fixed',
        left: rect.left - origin.left,
        minWidth: rect.width,
        maxWidth: Math.max(rect.width, Math.min(480, window.innerWidth - 16)),
        maxHeight: Math.min(288, up ? above : below),
        ...(up ? { bottom: origin.bottom - rect.top + 4 } : { top: rect.bottom - origin.top + 4 }),
      },
    })
    setHighlight(options.findIndex((option) => option.value === value))
    setOpen(true)
  }

  const choose = (option: PickerOption) => {
    if (option.disabled) return
    onChange(option.value)
    setOpen(false)
  }

  /** Moves the highlight, over the options that can be chosen. */
  const move = (from: number, step: 1 | -1) => {
    for (let i = from; i >= 0 && i < options.length; i += step) {
      if (!options[i].disabled) {
        setHighlight(i)
        return
      }
    }
  }

  const onKeyDown = (event: KeyboardEvent) => {
    const { key } = event
    if (isComposing(event)) return
    if (!open) {
      if (key === 'ArrowDown' || key === 'ArrowUp' || key === 'Enter' || key === ' ') {
        event.preventDefault()
        show()
      }
      return
    }
    if (key === 'ArrowDown') move(highlight + 1, 1)
    else if (key === 'ArrowUp') move(highlight < 0 ? options.length - 1 : highlight - 1, -1)
    else if (key === 'Home') move(0, 1)
    else if (key === 'End') move(options.length - 1, -1)
    else if (key === 'Enter' || (key === ' ' && Date.now() - typed.current.at > TYPEAHEAD_MS)) {
      if (options[highlight]) choose(options[highlight])
      else setOpen(false)
    } else if (key === 'Tab') {
      setOpen(false)
      return
    } else if (key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) {
      const now = Date.now()
      const fresh = now - typed.current.at > TYPEAHEAD_MS
      const text = (fresh ? '' : typed.current.text) + key.toLowerCase()
      typed.current = { text, at: now }
      // The same letter again goes to the next option starting with it.
      const repeat = [...text].every((letter) => letter === text[0])
      const prefix = repeat ? text[0] : text
      const start = repeat ? highlight + 1 : Math.max(highlight, 0)
      for (let n = 0; n < options.length; n++) {
        const i = (start + n) % options.length
        if (!options[i].disabled && options[i].label.toLowerCase().startsWith(prefix)) {
          setHighlight(i)
          break
        }
      }
    } else return
    event.preventDefault()
  }

  useEffect(() => {
    if (!open) return
    const close = (event: MouseEvent) => {
      const target = event.target as Node
      if (!rootRef.current?.contains(target) && !listRef.current?.contains(target)) setOpen(false)
    }
    // Only when the button moves with it: elsewhere may scroll by itself, as a chat does.
    const scroll = (event: Event) => {
      if (event.target instanceof Node && event.target.contains(buttonRef.current)) setOpen(false)
    }
    const resize = () => setOpen(false)
    const escape = (event: globalThis.KeyboardEvent) => {
      if (event.key !== 'Escape') return
      // Keep a surrounding dialog open; only the list closes. It listens on
      // the document, so this must be on the window to come first.
      event.stopPropagation()
      setOpen(false)
    }
    document.addEventListener('mousedown', close)
    window.addEventListener('keydown', escape, true)
    window.addEventListener('scroll', scroll, true)
    window.addEventListener('resize', resize)
    return () => {
      document.removeEventListener('mousedown', close)
      window.removeEventListener('keydown', escape, true)
      window.removeEventListener('scroll', scroll, true)
      window.removeEventListener('resize', resize)
    }
  }, [open])

  // A list wider than its button can pass the window's right edge.
  useLayoutEffect(() => {
    const list = listRef.current
    if (!open || !list) return
    const over = list.getBoundingClientRect().right - (window.innerWidth - 8)
    if (over > 0) list.style.left = `${parseFloat(list.style.left) - over}px`
  }, [open, layer])

  useLayoutEffect(() => {
    if (open) listRef.current?.querySelector(`[data-index="${highlight}"]`)?.scrollIntoView({ block: 'nearest' })
  }, [open, highlight])

  return (
    <span
      ref={rootRef}
      style={style}
      className={cn('relative block min-w-0', size === 'sm' && 'w-fit max-w-[260px]', className)}
    >
      <button
        ref={buttonRef}
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-activedescendant={open && highlight >= 0 ? `${id}-${highlight}` : undefined}
        aria-label={ariaLabel}
        title={title}
        disabled={disabled}
        autoFocus={autoFocus}
        onClick={() => {
          // WebKit does not focus a clicked button, and the keys need it.
          buttonRef.current?.focus()
          if (open) setOpen(false)
          else show()
        }}
        onKeyDown={onKeyDown}
        className={cn(
          'flex w-full min-w-0 items-center gap-2 rounded-md px-2 text-left font-normal text-fg',
          'focus:outline-none focus-visible:border-accent focus-visible:ring-1 focus-visible:ring-accent/40',
          'disabled:cursor-not-allowed disabled:opacity-50',
          size === 'sm' ? 'h-7 text-[11.5px]' : 'h-8 text-[12px]',
          compact ? 'h-7 text-muted hover:bg-panel2 hover:text-fg' : 'border border-line2 bg-panel',
        )}
      >
        {leading}
        {name && <span className={cn('shrink-0', value && 'text-muted')}>{name}</span>}
        {selected?.icon}
        {(!name || value) && <span className="truncate">{selected?.label ?? placeholder ?? ''}</span>}
        {/* A compact one sits in a toolbar: its list explains the choices. */}
        {!compact && (selected?.detail || selected?.hint) && (
          <span className="truncate text-[11px] text-muted">{selected.detail ?? selected.hint}</span>
        )}
        {selected?.trailing}
        <ChevronDown className="ml-auto h-3.5 w-3.5 shrink-0 text-muted" />
      </button>
      {open && layer && createPortal(
        <div
          ref={listRef}
          id={id}
          role="listbox"
          style={layer.style}
          // React hands a portal's clicks to its parents, which may be a clickable row.
          onClick={(event) => event.stopPropagation()}
          className="z-[60] overflow-y-auto rounded-md border border-line2 bg-panel py-1 text-fg shadow-lg"
        >
          {options.map((option, index) => {
            const active = option.value === value
            return (
              <Fragment key={`${option.group?.id ?? ''}:${option.value}`}>
                {option.group && option.group.id !== options[index - 1]?.group?.id && (
                  <div className="flex items-center gap-1.5 px-2 pb-0.5 pt-1.5 text-[10px] uppercase tracking-wider text-muted/70">
                    {option.group.label}
                  </div>
                )}
                {option.divided && <div className="my-1 border-t border-line" />}
                <div
                  id={`${id}-${index}`}
                  data-index={index}
                  role="option"
                  aria-selected={active}
                  aria-disabled={option.disabled || undefined}
                  onMouseDown={(event) => event.preventDefault()}
                  onMouseMove={() => !option.disabled && highlight !== index && setHighlight(index)}
                  onClick={() => choose(option)}
                  className={cn(
                    'flex w-full cursor-default items-center gap-2 whitespace-nowrap px-2 py-1.5 text-[12px]',
                    highlight === index && 'bg-panel2',
                    option.disabled ? 'text-muted/50' : active ? 'text-fg' : 'text-fg/90',
                  )}
                >
                  {option.icon}
                  <span className="truncate">{option.label || ' '}</span>
                  {option.hint && <span className="truncate text-[11px] text-muted">{option.hint}</span>}
                  {option.trailing}
                  {active ? <Check className="ml-auto h-3.5 w-3.5 shrink-0 text-accent2" /> : <span className="ml-auto w-3.5 shrink-0" />}
                </div>
              </Fragment>
            )
          })}
        </div>,
        layer.host,
      )}
    </span>
  )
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
