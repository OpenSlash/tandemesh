import { useRef, useState, type ReactNode } from 'react'
import { ArrowLeft, RefreshCw, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { ResizeHandle } from './ui/resize-handle'

/**
 * A panel beside a conversation: a list, and what was chosen from it. The
 * choice shows beside the list, or in its place when the panel is too
 * narrow for both.
 */
export function SidePanel({ title, subtitle, hideLabel, onRefresh, onHide, actions, list, detail }: {
  title: string
  subtitle: string
  hideLabel: string
  onRefresh: () => void
  onHide: () => void
  /** What else can be done with what the panel shows, before refresh. */
  actions?: ReactNode
  list: ReactNode
  /** Starts with a DetailHeader, which leads back to the list. */
  detail?: ReactNode
}) {
  const { t } = useI18n()
  const listRef = useRef<HTMLDivElement>(null)
  const [listWidth, setListWidth] = useState(() => Number(localStorage.getItem('direct.filesTree')) || 240)
  const resizeList = (width: number) => {
    const next = Math.round(Math.max(160, Math.min(width, 520)))
    setListWidth(next)
    localStorage.setItem('direct.filesTree', String(next))
  }
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-line px-3">
        <div className="min-w-0 flex-1">
          <div className="text-base font-medium">{title}</div>
          <div className="truncate font-mono text-xs text-muted" title={subtitle}>{subtitle}</div>
        </div>
        {actions}
        <Button size="sm" variant="ghost" title={t('files.refresh')} aria-label={t('files.refresh')} onClick={onRefresh}>
          <RefreshCw className="h-3.5 w-3.5" />
        </Button>
        <Button size="sm" variant="ghost" title={hideLabel} aria-label={hideLabel} onClick={onHide}>
          <X className="h-3.5 w-3.5" />
        </Button>
      </div>
      <div className="@container flex min-h-0 flex-1">
        <div ref={listRef} style={detail ? { width: listWidth } : undefined}
          className={cn('min-h-0 overflow-auto py-1 text-sm', detail ? 'hidden max-w-1/2 shrink-0 @[30rem]:block' : 'flex-1')}>
          {list}
        </div>
        {detail && (
          <>
            <ResizeHandle edge="right" className="hidden @[30rem]:block" label={t('files.resizeTree')}
              measure={() => listRef.current?.getBoundingClientRect().width ?? listWidth} onResize={resizeList} />
            <div className="flex min-h-0 min-w-0 flex-1 flex-col">{detail}</div>
          </>
        )}
      </div>
    </div>
  )
}

/** Names what a SidePanel shows in detail and closes it; children sit between. */
export function DetailHeader({ path, onClose, children }: { path: string; onClose: () => void; children?: ReactNode }) {
  const { t } = useI18n()
  return (
    <div className="flex shrink-0 items-center gap-2 border-b border-line px-3 py-1 text-xs">
      <Button size="icon-inline" variant="ghost" className="@[30rem]:hidden" type="button" onClick={onClose} title={t('files.back')} aria-label={t('files.back')}>
        <ArrowLeft className="h-3.5 w-3.5" />
      </Button>
      <span className="min-w-0 flex-1 truncate font-mono" title={path}>{path}</span>
      {children}
      <Button size="icon-inline" variant="ghost" className="hidden @[30rem]:inline-flex" type="button" onClick={onClose} title={t('files.closePreview')} aria-label={t('files.closePreview')}>
        <X className="h-3.5 w-3.5" />
      </Button>
    </div>
  )
}
