import { useRef, useState, type ComponentType, type ReactNode } from 'react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { ResizeHandle } from './ui/resize-handle'

const WIDTHS = 'direct.sideWidth'

function savedWidths(): Record<string, number> {
  try {
    return JSON.parse(localStorage.getItem(WIDTHS) ?? '{}') as Record<string, number>
  } catch {
    return {}
  }
}

/**
 * The place beside a conversation where one panel shows: its changes, files,
 * a preview or a shell. It sits in a `@container/section` row next to the
 * conversation, and covers it where there is no room for both.
 */
export function SideDock({ kind, half, children }: {
  /** Which panel shows; each keeps its own dragged width on this device. */
  kind: string
  /** Starts at half the room instead of a little more. */
  half?: boolean
  children: ReactNode
}) {
  const { t } = useI18n()
  const ref = useRef<HTMLDivElement>(null)
  const [widths, setWidths] = useState(savedWidths)
  const resize = (width: number) => {
    // The conversation keeps room for its header and composer.
    const room = (ref.current?.parentElement?.getBoundingClientRect().width ?? width) - 320
    const next = { ...widths, [kind]: Math.round(Math.max(280, Math.min(width, room))) }
    setWidths(next)
    localStorage.setItem(WIDTHS, JSON.stringify(next))
  }
  return (
    <div ref={ref} style={widths[kind] ? { width: widths[kind] } : undefined}
      // A remembered width gives way in a smaller window instead of running off it.
      className={cn('flex min-w-[280px] grow @[40rem]/section:grow-0', !widths[kind] && (half ? 'w-1/2' : 'w-[55%]'))}>
      <ResizeHandle edge="left" className="hidden @[40rem]/section:block" label={t('live.resizeSide')}
        measure={() => ref.current?.getBoundingClientRect().width ?? 0} onResize={resize} />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}

/** A header button that shows or hides something beside or over the conversation: a side panel, the search bar. */
export function SideToggle({ icon: Icon, label, hideLabel, active, onClick }: {
  icon: ComponentType<{ className?: string }>
  label: string
  hideLabel: string
  active: boolean
  onClick: () => void
}) {
  return (
    <Button size="icon" variant="ghost" aria-pressed={active} aria-label={label} title={active ? hideLabel : label}
      className={active ? 'bg-panel2 text-fg' : undefined} onClick={onClick}>
      <Icon className="h-3.5 w-3.5" />
    </Button>
  )
}
