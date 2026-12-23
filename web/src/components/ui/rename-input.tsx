import { useRef, useState } from 'react'
import { cn, isComposing } from '../../lib/utils'

/** Edits a name where it stands. Enter or leaving it saves, Escape does not. */
export function RenameInput({ value, label, onDone, className }: {
  value: string
  label: string
  /** The new name, or null when nothing is to change. */
  onDone: (name: string | null) => void
  className?: string
}) {
  const [text, setText] = useState(value)
  const done = useRef(false)
  const finish = (save: boolean) => {
    // Taking the field away also makes it lose focus.
    if (done.current) return
    done.current = true
    const name = text.trim()
    onDone(save && name !== value ? name : null)
  }
  return (
    <input
      autoFocus
      aria-label={label}
      value={text}
      maxLength={80}
      onFocus={(event) => event.target.select()}
      onChange={(event) => setText(event.target.value)}
      onBlur={() => finish(true)}
      onKeyDown={(event) => {
        event.stopPropagation()
        if (isComposing(event)) return
        if (event.key === 'Enter') finish(true)
        if (event.key === 'Escape') finish(false)
      }}
      className={cn('min-w-0 flex-1 rounded border border-line2 bg-bg px-1 text-sm text-fg outline-none focus:border-fg', className)}
    />
  )
}
