import type { ReactNode } from 'react'
import { cn } from '../lib/utils'

/** The bar over a conversation: what it is, how it is doing, and what can be done to it. */
export function ChatHeader({ live, title, subtitle, status, actions }: {
  /** Whether the agent can hear the conversation now. */
  live: boolean
  title: ReactNode
  subtitle: ReactNode
  status?: ReactNode
  actions?: ReactNode
}) {
  return (
    <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line px-3">
      <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', live ? 'bg-ok' : 'bg-muted/40')} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-base font-medium">{title}</div>
        <div className="truncate text-xs text-muted">{subtitle}</div>
      </div>
      {status}
      {actions}
    </div>
  )
}
