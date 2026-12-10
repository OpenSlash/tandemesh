import type { ReactNode } from 'react'
import { ChevronRight } from 'lucide-react'

/**
 * Fold keeps panels most visits never need out of the way: a one-line
 * summary that says what is inside, opened on demand.
 */
export function Fold({ title, hint, children, defaultOpen }: { title: string; hint?: string; children: ReactNode; defaultOpen?: boolean }) {
  return (
    <details open={defaultOpen} className="group rounded-lg border border-line/70">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-2 text-[12px] [&::-webkit-details-marker]:hidden">
        <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted transition-transform group-open:rotate-90" />
        <span className="font-medium text-fg/85">{title}</span>
        {hint && <span className="min-w-0 truncate text-[11px] text-muted">{hint}</span>}
      </summary>
      <div className="space-y-4 border-t border-line/60 p-3">{children}</div>
    </details>
  )
}
