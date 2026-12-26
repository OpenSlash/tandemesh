import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { cn } from '../../lib/utils'

/** shadcn's line tabs for pages: links, since each has its own address. */
export function NavTabs({ className, children }: { className?: string; children: ReactNode }) {
  return <nav data-slot="tabs-list" className={cn('flex gap-1 border-b border-line', className)}>{children}</nav>
}

/** One of them: a link, or a button where the views share an address. */
export function NavTab({ to, onSelect, active, className, children }: { active: boolean; className?: string; children: ReactNode } & ({ to: string; onSelect?: never } | { to?: never; onSelect: () => void })) {
  const props = {
    'data-slot': 'tabs-trigger',
    className: cn(
      '-mb-px flex items-center gap-1.5 rounded-t-md border-b-2 px-3 py-1.5 text-base outline-none transition-colors focus-visible:ring-[3px] focus-visible:ring-inset focus-visible:ring-ring/50',
      active ? 'border-accent text-fg' : 'border-transparent text-muted hover:text-fg',
      className,
    ),
  }
  return to === undefined ? (
    <button type="button" aria-pressed={active} onClick={onSelect} {...props}>{children}</button>
  ) : (
    <Link to={to} aria-current={active ? 'page' : undefined} {...props}>{children}</Link>
  )
}
