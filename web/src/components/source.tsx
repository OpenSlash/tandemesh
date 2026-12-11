import { useQuery } from '@tanstack/react-query'
import { ListTodo, MessageSquare, UsersRound, Zap } from 'lucide-react'
import { api } from '../lib/api'
import { providerName } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { ProviderIcon } from './provider-icon'

// What did not come from a platform: made in Tandemesh, by a person or by itself.
const OWN = {
  local: { Icon: ListTodo, label: 'tasks.typeLocal' },
  manual: { Icon: ListTodo, label: 'tasks.sourceManual' },
  automation: { Icon: Zap, label: 'tasks.sourceAutomation' },
  session: { Icon: MessageSquare, label: 'runs.fromSession' },
  'group-flow': { Icon: UsersRound, label: 'groupFlow.title' },
} as const

const ownOf = (source: string) => OWN[source as keyof typeof OWN]

/** The source of a run's work; for Tandemesh's own work, the kind says more. */
export function sourceOf(work: { provider: string; type?: string }): string {
  return (work.provider === 'tandemesh' && work.type) || work.provider
}

/** The icon of where work comes from: its platform's, or one for work made here. */
export function SourceIcon({ source, className }: { source: string; className?: string }) {
  const own = ownOf(source)
  if (own) return <own.Icon aria-hidden className={cn('h-3.5 w-3.5 shrink-0', className)} />
  return <ProviderIcon id={source} className={cn('h-3.5 w-3.5 shrink-0', className)} />
}

/** Names where work comes from, as its platform calls itself. */
export function useSourceName(): (source: string) => string {
  const { t } = useI18n()
  const { data } = useQuery({ queryKey: ['providers'], queryFn: api.providers })
  return (source) => {
    const own = ownOf(source)
    return own ? t(own.label) : (data?.items.find((p) => p.id === source)?.name ?? providerName(source))
  }
}

/** Where work comes from, as every list shows it: icon and name. */
export function SourceName({ source, className }: { source: string; className?: string }) {
  const sourceName = useSourceName()
  return (
    <span className={cn('inline-flex min-w-0 max-w-full items-center gap-1.5 align-bottom', className)}>
      <SourceIcon source={source} className="h-[1.15em] w-[1.15em]" />
      <span className="truncate">{sourceName(source)}</span>
    </span>
  )
}
