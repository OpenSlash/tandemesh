import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity } from 'lucide-react'
import { api } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Select } from '../components/ui/select'
import { useAgentName } from '../lib/agent-label'

function formatTokens(value: number) {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M`
  if (value >= 1_000) return `${(value / 1_000).toFixed(1)}k`
  return String(value)
}

export default function UsagePage() {
  const { workspaceId } = useWorkspace()
  const agentName = useAgentName()
  const { t } = useI18n()
  const [days, setDays] = useState(30)
  const { data, isLoading } = useQuery({ queryKey: ['usage', workspaceId, days], queryFn: () => api.usage(workspaceId, days) })
  const items = data?.items ?? []

  return (
    <div className="px-6 py-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('usage.title')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('usage.subtitle')}</p>
        </div>
        <Select size="sm" value={days} onChange={(chosen) => setDays(Number(chosen))}>
          <option value={7}>{t('usage.days7')}</option>
          <option value={30}>{t('usage.days30')}</option>
          <option value={90}>{t('usage.days90')}</option>
        </Select>
      </div>

      <div className="mt-5 grid grid-cols-2 gap-3 md:grid-cols-4">
        {[
          [t('usage.runs'), data?.runs ?? 0],
          [t('usage.input'), data?.inputTokens ?? 0],
          [t('usage.output'), data?.outputTokens ?? 0],
          [t('usage.cacheRead'), data?.cacheReadTokens ?? 0],
        ].map(([label, value]) => (
          <div key={String(label)} className="rounded-lg border border-line bg-panel/40 p-3">
            <p className="text-[10px] uppercase tracking-wider text-muted">{label}</p>
            <p className="mt-1 text-[20px] font-semibold tabular-nums">{formatTokens(Number(value))}</p>
          </div>
        ))}
      </div>

      <div className="mt-5 overflow-hidden rounded-lg border border-line">
        <table className="w-full text-left text-[11.5px]">
          <thead className="bg-panel/80 text-[10px] uppercase tracking-wider text-muted">
            <tr>
              <th className="px-3 py-2 font-medium">{t('usage.agent')}</th>
              <th className="px-3 py-2 font-medium">{t('usage.model')}</th>
              <th className="px-3 py-2 font-medium">{t('usage.runs')}</th>
              <th className="px-3 py-2 font-medium">{t('usage.input')}</th>
              <th className="px-3 py-2 font-medium">{t('usage.output')}</th>
              <th className="px-3 py-2 font-medium">{t('usage.cacheRead')}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((row) => (
              <tr key={`${row.agentId}-${row.model}`} className="border-t border-line/60">
                <td className="px-3 py-2">{agentName(row.agentId) || '-'}</td>
                <td className="px-3 py-2 text-muted">{row.model || '-'}</td>
                <td className="px-3 py-2">{row.runs}</td>
                <td className={cn('px-3 py-2', row.inputTokens > 0 && 'text-fg')}>{formatTokens(row.inputTokens)}</td>
                <td className="px-3 py-2">{formatTokens(row.outputTokens)}</td>
                <td className="px-3 py-2 text-muted">{formatTokens(row.cacheReadTokens)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {isLoading && <p className="p-4 text-[11.5px] text-muted">{t('usage.loading')}</p>}
        {!isLoading && items.length === 0 && <p className="p-4 text-[11.5px] text-muted">{t('usage.empty')}</p>}
      </div>
    </div>
  )
}
