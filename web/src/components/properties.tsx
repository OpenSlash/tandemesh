import type { ReactNode } from 'react'
import { cn } from '../lib/utils'

/** What describes a thing, in one column beside it: groups of properties between lines. */
export function Properties({ children }: { children: ReactNode }) {
  return <aside className="divide-y divide-line rounded-lg border border-line bg-panel/40 text-sm">{children}</aside>
}

export function PropertyGroup({ title, action, children }: { title?: ReactNode; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="space-y-2 px-3 py-3">
      {(title || action) && (
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-xs font-medium text-muted">{title}</h2>
          {action}
        </div>
      )}
      {children}
    </section>
  )
}

export function Property({ label, mono, className, children }: { label: string; mono?: boolean; className?: string; children: ReactNode }) {
  return (
    <div className={cn('flex min-h-7 items-start gap-2', className)}>
      <span className="w-20 shrink-0 truncate leading-7 text-muted" title={label}>{label}</span>
      <div className={cn('flex min-h-7 min-w-0 flex-1 flex-wrap items-center gap-1 break-words text-fg/90', mono && 'font-mono text-xs')}>{children}</div>
    </div>
  )
}
