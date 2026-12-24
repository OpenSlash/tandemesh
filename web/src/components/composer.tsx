import { useLayoutEffect, useRef, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { Loader2, Send, Square } from 'lucide-react'
import { cn, isComposing } from '../lib/utils'

/**
 * The chat input shared by live sessions, agent sessions and the assistant:
 * one rounded box with the text on top and a toolbar below it, the send
 * button sitting inside the box at the right, as on the mobile app.
 */
export function Composer({
  value,
  onChange,
  onSubmit,
  canSend,
  sending = false,
  placeholder,
  sendTitle,
  tools,
  actions,
  stop,
  modEnter = false,
  minRows = 2,
  className,
  inputRef,
  onKeyDown,
  popup,
}: {
  value: string
  onChange: (value: string) => void
  onSubmit: () => void
  canSend: boolean
  sending?: boolean
  placeholder?: string
  sendTitle?: string
  /** Buttons at the left of the toolbar, such as attach. */
  tools?: ReactNode
  /** Buttons just before send, such as interrupt. */
  actions?: ReactNode
  /** When given, a stop button takes the send button's place. */
  stop?: { onClick: () => void; title?: string }
  /** Send on Cmd/Ctrl+Enter instead of Enter. */
  modEnter?: boolean
  minRows?: number
  className?: string
  inputRef?: RefObject<HTMLTextAreaElement | null>
  /** Sees keys first; returning true keeps them from sending. */
  onKeyDown?: (event: KeyboardEvent<HTMLTextAreaElement>) => boolean
  /** Shown above the box, such as completions for what is being typed. */
  popup?: ReactNode
}) {
  const ownRef = useRef<HTMLTextAreaElement>(null)
  const ref = inputRef ?? ownRef

  // Grow with the text up to the max height, then scroll.
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }, [value])

  return (
    <div
      className={cn(
        'relative rounded-2xl border border-line2 bg-panel px-3 pb-2 pt-2.5 transition-colors focus-within:border-accent2',
        className,
      )}
    >
      {popup}
      <textarea
        ref={ref}
        data-own-escape={popup ? '' : undefined}
        value={value}
        rows={minRows}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (isComposing(e)) return
          if (onKeyDown?.(e)) {
            e.preventDefault()
            return
          }
          if (e.key !== 'Enter') return
          const wanted = modEnter ? e.metaKey || e.ctrlKey : !e.shiftKey
          if (!wanted) return
          e.preventDefault()
          if (canSend && !sending) onSubmit()
        }}
        placeholder={placeholder}
        className="block max-h-48 w-full resize-none bg-transparent text-base leading-5 text-fg outline-none placeholder:text-dim"
      />
      <div className="mt-1.5 flex flex-wrap items-center gap-1">
        {tools}
        <div className="flex-1" />
        {actions}
        {stop ? (
          <button
            type="button"
            title={stop.title}
            onClick={stop.onClick}
            className="flex h-8 w-8 items-center justify-center rounded-full border border-line2 text-muted hover:text-fg"
          >
            <Square className="h-3.5 w-3.5" />
          </button>
        ) : (
          <button
            type="button"
            title={sendTitle}
            disabled={!canSend || sending}
            onClick={onSubmit}
            className="flex h-8 w-8 items-center justify-center rounded-full bg-action text-action-fg hover:bg-action-hover disabled:opacity-40"
          >
            {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
          </button>
        )}
      </div>
    </div>
  )
}
