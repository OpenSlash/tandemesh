import { useState, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api, type UsageTotals } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { formatTokens, totalTokens } from '../lib/usage'
import { Select } from '../components/ui/select'
import { AgentName } from '../components/agent-name'
import { UsageTrend } from '../components/usage-trend'

export default function UsagePage() {
  const { workspaceId, workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const scope = searchParams.get('scope') === 'all' ? 'all' : workspaceId
  const { t } = useI18n()
  const [days, setDays] = useState(30)
  const { data, isLoading, error } = useQuery({ queryKey: ['usage', scope, days], queryFn: () => api.usage(scope, days) })
  // Tokens nobody reported are unknown, not zero.
  const reported = (data?.reportedRuns ?? 0) > 0
  const tokens = (value: number) => (reported ? formatTokens(value) : '—')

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

      {isLoading && <p className="mt-5 text-[12px] text-muted">{t('usage.loading')}</p>}
      {error && <p className="mt-5 text-[12px] text-err">{String(error.message)}</p>}
      {data && data.runs === 0 && <p className="mt-5 text-[12px] text-muted">{t('usage.empty')}</p>}
      {data && data.runs > 0 && (
        <>
          <div className="mt-5 grid grid-cols-2 gap-3 md:grid-cols-5">
            <Tile label={t('usage.total')} value={tokens(totalTokens(data))} />
            <Tile label={t('usage.input')} value={tokens(data.inputTokens)} />
            <Tile label={t('usage.output')} value={tokens(data.outputTokens)} />
            <Tile label={t('usage.cacheRead')} value={tokens(data.cacheReadTokens)} />
            <Tile label={t('usage.runs')} value={String(data.runs)} />
          </div>
          {data.reportedRuns < data.runs && (
            <p className="mt-2 text-[11.5px] text-muted">{t('usage.coverage', { reported: data.reportedRuns, runs: data.runs })}</p>
          )}

          {reported && (
            <div className="mt-5 rounded-lg border border-line bg-panel/40 p-3">
              <h2 className="text-[11px] uppercase tracking-wider text-muted">{t('usage.daily')}</h2>
              <UsageTrend points={data.points} className="mt-4 h-28" />
              <div className="mt-1 flex justify-between text-[10.5px] text-muted">
                <span>{data.points[0]?.date}</span>
                <span>{data.points.at(-1)?.date}</span>
              </div>
            </div>
          )}

          {data.tasks.length > 0 && (
            <UsageTable
              first={t('usage.topTasks')}
              second={scope === 'all' ? t('shell.workspaces') : undefined}
              rows={data.tasks.map((row) => ({
                key: row.taskId,
                first: <Link className="block max-w-[420px] truncate hover:underline" to={`/tasks/${row.taskId}`}>{row.title || row.taskId}</Link>,
                second: workspaces.find((w) => w.id === row.workspaceId)?.name ?? '—',
                usage: row,
              }))}
            />
          )}
          <UsageTable
            first={t('usage.agent')}
            second={t('usage.model')}
            rows={data.items.map((row) => ({
              key: `${row.agentId}-${row.model}`,
              first: row.agentId ? <AgentName id={row.agentId} /> : '—',
              second: row.model || '—',
              usage: row,
            }))}
          />
        </>
      )}
    </div>
  )
}

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-line bg-panel/40 p-3">
      <p className="text-[10px] uppercase tracking-wider text-muted">{label}</p>
      <p className="mt-1 text-[20px] font-semibold">{value}</p>
    </div>
  )
}

function UsageTable({
  first,
  second,
  rows,
}: {
  first: string
  second?: string
  rows: { key: string; first: ReactNode; second: ReactNode; usage: UsageTotals }[]
}) {
  const { t } = useI18n()
  const number = 'px-3 py-2 text-right tabular-nums'
  return (
    <div className="mt-5 overflow-x-auto rounded-lg border border-line">
      <table className="w-full whitespace-nowrap text-left text-[11.5px]">
        <thead className="bg-panel/80 text-[10px] uppercase tracking-wider text-muted">
          <tr>
            <th className="px-3 py-2 font-medium">{first}</th>
            {second && <th className="px-3 py-2 font-medium">{second}</th>}
            {['runs', 'total', 'input', 'output', 'cacheRead'].map((column) => (
              <th key={column} className="px-3 py-2 text-right font-medium">{t(`usage.${column}`)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map(({ key, usage, ...row }) => (
            <tr key={key} className="border-t border-line/60">
              <td className="px-3 py-2">{row.first}</td>
              {second && <td className="px-3 py-2 text-muted">{row.second}</td>}
              <td className={number}>{usage.runs}</td>
              {usage.reportedRuns > 0 ? (
                <>
                  <td className={number}>{formatTokens(totalTokens(usage))}</td>
                  <td className={number}>{formatTokens(usage.inputTokens)}</td>
                  <td className={number}>{formatTokens(usage.outputTokens)}</td>
                  <td className={number}>{formatTokens(usage.cacheReadTokens)}</td>
                </>
              ) : (
                <td colSpan={4} className="px-3 py-2 text-right text-muted">{t('usage.notReported')}</td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
