import type { ReactNode } from 'react'
import { ListFilter, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Popover, PopoverContent, PopoverTrigger } from './ui/popover'

export interface TaskFilter {
  key: string
  name: string
  /** What is chosen, in words; empty when the filter is off. */
  chosen: string
  clear: () => void
  control: ReactNode
}

/** The filters used now and then, behind one button. */
export function FilterButton({ filters }: { filters: readonly TaskFilter[] }) {
  const { t } = useI18n()
  const count = filters.filter((filter) => filter.chosen).length
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button size="sm" variant="outline" className="px-2 text-sm font-normal">
          <ListFilter className="h-3.5 w-3.5" />
          {t('tasks.filters')}
          {count > 0 && <span className="tabular-nums text-accent2">{count}</span>}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[300px] space-y-2 p-3">
        {filters.map((filter) => (
          <div key={filter.key} className="flex items-center gap-3 text-sm">
            <span className="w-16 shrink-0 text-muted">{filter.name}</span>
            <div className="min-w-0 flex-1">{filter.control}</div>
          </div>
        ))}
      </PopoverContent>
    </Popover>
  )
}

/** The filters in use, each with a button to drop it. */
export function FilterChips({ filters }: { filters: readonly TaskFilter[] }) {
  const { t } = useI18n()
  const active = filters.filter((filter) => filter.chosen)
  if (active.length === 0) return null
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {active.map((filter) => (
        <span key={filter.key} className="inline-flex h-6 max-w-[260px] items-center gap-1 rounded border border-accent/30 bg-accent/10 pl-2 pr-0.5 text-xs">
          <span className="text-muted">{filter.name}</span>
          <span className="truncate text-fg">{filter.chosen}</span>
          <button type="button" onClick={filter.clear} title={t('common.remove')} aria-label={`${t('common.remove')}: ${filter.name}`} className="flex h-5 w-5 items-center justify-center text-muted hover:text-fg">
            <X className="h-3 w-3" />
          </button>
        </span>
      ))}
      <Button size="xs" variant="ghost" onClick={() => active.forEach((filter) => filter.clear())}>{t('tasks.clearFilters')}</Button>
    </div>
  )
}
