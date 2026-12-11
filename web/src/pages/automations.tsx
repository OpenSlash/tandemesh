import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Pencil, Play, Plus, Trash2, Zap } from 'lucide-react'
import { api, type UnifiedAutomation } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { AssignmentRulesPanel } from '../components/assignment-rules-panel'
import { Switch } from '../components/ui/switch'
import { AutomationDialog, triggerLabelKey } from '../components/automation-dialog'
import { SourceIcon } from '../components/source'
import { AgentName } from '../components/agent-name'

const TABS = { all: 'automations.tabAll', scheduled: 'automations.tabScheduled', event: 'automations.tabEvent', assign: 'rules.title' }
type Tab = keyof typeof TABS

export default function AutomationsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaceId } = useWorkspace()
  const [searchParams, setSearchParams] = useSearchParams()
  const type = searchParams.get('type') ?? ''
  const tab = Object.hasOwn(TABS, type) ? (type as Tab) : 'all'

  const { data, isLoading, error } = useQuery({
    queryKey: ['automations', workspaceId],
    queryFn: () => api.automations(workspaceId),
  })
  // What the dialog is open on: one to edit, or a new one.
  const [editing, setEditing] = useState<UnifiedAutomation>()
  const [creating, setCreating] = useState(false)

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['automations', workspaceId] })
  }
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) => api.updateAutomation(id, { enabled }),
    onSuccess: invalidate,
  })
  const runNow = useMutation({ mutationFn: (id: string) => api.runAutomation(id), onSuccess: invalidate })
  const remove = useMutation({ mutationFn: (id: string) => api.deleteAutomation(id), onSuccess: invalidate })

  const triggerName = (kind: string) => {
    const key = triggerLabelKey(kind)
    return key ? t(key) : kind
  }
  const rows = (data?.items ?? [])
    .filter((row: UnifiedAutomation) =>
      tab === 'all' ? true : tab === 'scheduled' ? row.kind === 'schedule' : row.kind === 'event',
    )
    .map((row: UnifiedAutomation) => ({
      ...row,
      trigger:
        row.kind === 'schedule'
          ? row.schedule ?? ''
          : [triggerName(row.triggerKind), row.triggerValue].filter(Boolean).join(': '),
      timing:
        row.kind === 'schedule'
          ? row.enabled && row.nextRun
            ? new Date(row.nextRun).toLocaleString()
            : t('common.paused')
          : row.instance || t('automations.anyInstance'),
      detail: row.prompt ?? '',
      status: row.lastStatus ?? '',
    }))

  return (
    <div className="px-6 py-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.automations')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('automations.unifiedSubtitle')}</p>
        </div>
        <Button variant="primary" onClick={() => setCreating(true)}>
          <Plus className="h-3.5 w-3.5" /> {t(tab === 'assign' ? 'rules.new' : 'automations.new')}
        </Button>
        {tab !== 'assign' && (creating || editing) && (
          <AutomationDialog
            key={editing?.id ?? 'new'}
            automation={editing}
            kind={tab === 'event' ? 'event' : 'schedule'}
            onClose={() => {
              setCreating(false)
              setEditing(undefined)
            }}
          />
        )}
      </div>

      <div className="mt-3 flex gap-1 border-b border-line">
        {(Object.keys(TABS) as Tab[]).map((value) => (
          <button
            key={value}
            onClick={() => setSearchParams(value === 'all' ? {} : { type: value })}
            className={cn(
              'px-2 py-1.5 text-[12px]',
              tab === value ? 'border-b-2 border-fg font-medium text-fg' : 'text-muted hover:text-fg',
            )}
          >
            {t(TABS[value])}
          </button>
        ))}
      </div>

      {tab === 'assign' ? (
        <AssignmentRulesPanel creating={creating} onDone={() => setCreating(false)} />
      ) : (
        <>
          {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
          {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

          <div className="mt-4 overflow-hidden rounded-lg border border-line">
            <table className="w-full table-fixed text-left">
              <thead>
                <tr className="bg-panel/80 text-[11px] uppercase tracking-wider text-muted/80">
                  <th className="px-3 py-2 font-medium">{t('common.name')}</th>
                  <th className="w-[190px] px-3 py-2 font-medium">{t('automations.colTrigger')}</th>
                  <th className="w-[170px] px-3 py-2 font-medium">{t('common.agent')}</th>
                  <th className="w-[170px] px-3 py-2 font-medium">{t('automations.colTiming')}</th>
                  <th className="w-[140px] px-3 py-2 font-medium">{t('common.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={`${row.kind}-${row.id}`} className="border-t border-line text-[12.5px]">
                    <td className="px-3 py-2">
                      <div className="flex min-w-0 items-center gap-2">
                        {row.kind === 'schedule' ? (
                          <CalendarClock className={cn('h-3.5 w-3.5 shrink-0', row.enabled ? 'text-accent2' : 'text-muted')} />
                        ) : (
                          <Zap className={cn('h-3.5 w-3.5 shrink-0', row.enabled ? 'text-accent2' : 'text-muted')} />
                        )}
                        <span className="truncate" title={row.name}>{row.name}</span>
                        <span className="shrink-0 rounded bg-panel2 px-1 text-[10px] text-muted">
                          {row.kind === 'schedule' ? t('automations.typeSchedule') : t('automations.typeEvent')}
                        </span>
                      </div>
                      <div className="mt-0.5 truncate text-[11px] text-muted" title={row.detail}>{row.detail}</div>
                      {row.status && <div className="mt-0.5 text-[10px] text-muted">{row.status}</div>}
                    </td>
                    <td className="px-3 py-2 text-[11.5px] text-muted">
                      {row.kind === 'schedule' ? (
                        <span className="font-mono">{row.trigger}</span>
                      ) : (
                        <span className="flex items-center gap-1.5">
                          <SourceIcon source={row.provider ?? ''} /> {row.trigger}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2 text-muted"><AgentName id={row.agentId} /></td>
                    <td className="break-words px-3 py-2 text-[11.5px] text-muted">{row.timing}</td>
                    <td className="px-3 py-2">
                      <div className="flex items-center gap-3">
                        <Switch
                          aria-label={t('automations.active', { name: row.name })}
                          checked={row.enabled}
                          disabled={toggle.isPending}
                          onChange={(enabled) => toggle.mutate({ id: row.id, enabled })}
                        />
                        <button className="text-muted hover:text-fg" onClick={() => setEditing(row)} title={t('common.edit')} aria-label={t('common.edit')}>
                          <Pencil className="h-3.5 w-3.5" />
                        </button>
                        {row.kind === 'schedule' && (
                          <button className="text-muted hover:text-fg" onClick={() => runNow.mutate(row.id)} title={t('automations.runNow')} aria-label={t('automations.runNow')}>
                            <Play className="h-3.5 w-3.5" />
                          </button>
                        )}
                        <button className="text-muted hover:text-err" onClick={() => remove.mutate(row.id)} title={t('common.delete')} aria-label={t('common.delete')}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!isLoading && rows.length === 0 && (
              <p className="px-3 py-10 text-center text-[12px] text-muted">{t('automations.emptyUnified')}</p>
            )}
          </div>
        </>
      )}
    </div>
  )
}
