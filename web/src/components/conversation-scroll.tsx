import { useEffect, useRef, type ReactNode } from 'react'
import { ArrowDown } from 'lucide-react'
import { useStickToBottom } from 'use-stick-to-bottom'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

// How close to the top reads as reaching it.
const TOP = 48

/**
 * The scrolling part of a conversation. It opens at the end and follows what
 * is written, until the reader scrolls up; then it stays put and offers a way
 * back to the latest.
 */
export function ConversationScroll({ children, className, sent, onReachTop }: {
  children: ReactNode
  /** Classes of the scrolling element, such as its padding. */
  className?: string
  /** Changes when the reader sends something, which returns to the end. */
  sent?: string | number
  /** The reader scrolled up to the start of what is loaded. */
  onReachTop?: () => void
}) {
  const { t } = useI18n()
  const { scrollRef, contentRef, scrollToBottom, isAtBottom, state } = useStickToBottom({ initial: 'instant', resize: 'instant' })
  const lastSent = useRef(sent)
  useEffect(() => {
    const before = lastSent.current
    lastSent.current = sent
    // Paging back can bring the first one into view: nothing was sent then.
    if (before === undefined || before === sent) return
    void scrollToBottom('instant')
  }, [sent, scrollToBottom])
  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={scrollRef}
        className={cn('min-h-0 flex-1 overflow-y-auto', className)}
        onScroll={(event) => {
          // Only someone reading back reaches the top; opening passes it too.
          if (event.currentTarget.scrollTop < TOP && state.escapedFromLock) onReachTop?.()
        }}
      >
        <div ref={contentRef}>{children}</div>
      </div>
      {!isAtBottom && (
        <button
          type="button"
          className="absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1.5 rounded-full border border-line2 bg-panel2 px-3 py-1 text-xs text-fg shadow-lg hover:bg-panel"
          onClick={() => void scrollToBottom()}
        >
          <ArrowDown className="h-3 w-3" /> {t('session.jumpToLatest')}
        </button>
      )}
    </div>
  )
}
