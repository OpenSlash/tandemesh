import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Pencil, Play, Plus, Trash2, UserCheck, UsersRound, Zap } from 'lucide-react'
import { api, type AssignmentRule, type UnifiedAutomation } from '../lib/api'
import { useI18n, formatDateTime } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Select } from '../components/ui/select'
import { Switch } from '../components/ui/switch'
import { AutomationDialog, triggerLabelKey } from '../components/automation-dialog'
import { SourceIcon, useSourceName } from '../components/source'
import { AgentName } from '../components/agent-name'

const TABS = { all: 'automations.tabAll', scheduled: 'automations.tabScheduled', event: 'automations.tabEvent', assign: 'rules.title' }
type Tab = keyof typeof TABS

/** A line of the table: an automation or an assignment rule. */
interface Row {
  id: string
  type: Exclude<Tab, 'all'>
  name: string
  enabled: boolean
  provider: string
  agentId?: string
  /** The group's name, when one does the work rather than an agent. */
  group?: string
  trigger: string
  timing: string
  detail: string
  status: string
  automation?: UnifiedAutomation
  rule?: AssignmentRule
}

const TYPE_ICONS = { scheduled: CalendarClock, event: Zap, assign: UserCheck }
const TYPE_LABELS = { scheduled: 'automations.typeSchedule', event: 'automations.typeEvent', assign: 'rules.title' }

export default function AutomationsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { scope, workspaceId, setWorkspaceId, workspaces } = useWorkspace()
  const [searchParams, setSearchParams] = useSearchParams()
  const type = searchParams.get('type') ?? ''
  const tab = Object.hasOwn(TABS, type) ? (type as Tab) : 'all'

  const { data, isLoading, error } = useQuery({
    queryKey: ['automations', workspaceId],
    queryFn: () => api.automations(workspaceId),
  })
  const rules = useQuery({ queryKey: ['assignment-rules', workspaceId], queryFn: () => api.assignmentRules(workspaceId) })
  const { data: groups } = useQuery({ queryKey: ['groups', workspaceId], queryFn: () => api.groups(workspaceId) })
  const sourceName = useSourceName()
  // What the dialog is open on: one to edit, or a new one.
  const [editing, setEditing] = useState<UnifiedAutomation>()
  const [editingRule, setEditingRule] = useState<AssignmentRule>()
  const [creating, setCreating] = useState(false)
  // The search opens the dialog with a link, once what it names is here.
  const wantsNew = searchParams.has('new')
  const wanted = searchParams.get('edit')
  const wantedAutomation = data?.items?.find((a) => a.id === wanted)
  const wantedRule = rules.data?.items?.find((r) => r.id === wanted)
  useEffect(() => {
    if (!wantsNew && !wantedAutomation && !wantedRule) return
    setCreating(wantsNew)
    setEditing(wantedAutomation)
    setEditingRule(wantedRule)
    setSearchParams((params) => {
      params.delete('new')
      params.delete('edit')
      return params
    }, { replace: true })
  }, [wantsNew, wantedAutomation, wantedRule, setSearchParams])

  const closeDialog = () => {
    setCreating(false)
    setEditing(undefined)
    setEditingRule(undefined)
  }

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['automations', workspaceId] })
    qc.invalidateQueries({ queryKey: ['assignment-rules', workspaceId] })
  }
  const toggle = useMutation({
    mutationFn: async ({ row, enabled }: { row: Row; enabled: boolean }) => {
      await (row.rule ? api.updateAssignmentRule(row.id, { enabled }) : api.updateAutomation(row.id, { enabled }))
    },
    onSuccess: invalidate,
  })
  const runNow = useMutation({ mutationFn: (id: string) => api.runAutomation(id), onSuccess: invalidate })
  const remove = useMutation({
    mutationFn: (row: Row) => (row.rule ? api.deleteAssignmentRule(row.id) : api.deleteAutomation(row.id)),
    onSuccess: invalidate,
  })

  const triggerName = (kind: string) => {
    const key = triggerLabelKey(kind)
    return key ? t(key) : kind
  }
  const automationRow = (row: UnifiedAutomation): Row => ({
    id: row.id,
    type: row.kind === 'schedule' ? 'scheduled' : 'event',
    name: row.name,
    enabled: row.enabled,
    provider: row.provider ?? '',
    agentId: row.agentId,
    group: row.groupId && (groups?.items.find((g) => g.id === row.groupId)?.name ?? row.groupId),
    trigger:
      row.kind === 'schedule'
        ? row.schedule ?? ''
        : [triggerName(row.triggerKind), row.triggerValue].filter(Boolean).join(': '),
    timing:
      row.kind === 'schedule'
        ? row.enabled && row.nextRun
          ? formatDateTime(row.nextRun)
          : t('common.paused')
        : row.instance || t('automations.anyInstance'),
    detail: row.prompt ?? '',
    status: row.lastStatus ?? '',
    automation: row,
  })
  const ruleRow = (rule: AssignmentRule): Row => {
    const source = rule.instance || (rule.provider ? sourceName(rule.provider) : t('rules.anySource'))
    return {
      id: rule.id,
      type: 'assign',
      name: rule.name || source,
      enabled: rule.enabled,
      provider: rule.provider,
      agentId: rule.agentId,
      group: rule.groupId && (groups?.items.find((g) => g.id === rule.groupId)?.name ?? rule.groupId),
      trigger: [t('rules.newIssue'), rule.label].filter(Boolean).join(': '),
      timing: source,
      detail: t(rule.autoDispatch ? 'rules.startsNow' : 'rules.onlyAssigns'),
      status: '',
      rule,
    }
  }
  const rows = [...(data?.items ?? []).map(automationRow), ...(rules.data?.items ?? []).map(ruleRow)].filter(
    (row) => tab === 'all' || row.type === tab,
  )
  const loading = isLoading || rules.isLoading
  const failure = error ?? rules.error ?? toggle.error ?? remove.error

  return (
    <div className="px-6 py-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('page.automations')}</h1>
          <p className="mt-0.5 text-sm text-muted">{t('automations.unifiedSubtitle')}</p>
        </div>
        <div className="flex items-center gap-2">
          {/* They are kept by workspace; with all of them shown, say whose these are. */}
          {scope === 'all' && (
            <Select value={workspaceId} onChange={setWorkspaceId} title={t('shell.workspaces')}>
              {workspaces.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </Select>
          )}
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus className="h-3.5 w-3.5" /> {t('automations.new')}
          </Button>
        </div>
        {(creating || editing || editingRule) && (
          <AutomationDialog
            key={editing?.id ?? editingRule?.id ?? 'new'}
            automation={editing}
            rule={editingRule}
            kind={tab === 'assign' || tab === 'event' ? tab : 'schedule'}
            onClose={closeDialog}
          />
        )}
      </div>

      <div className="mt-3 flex gap-1 border-b border-line">
        {(Object.keys(TABS) as Tab[]).map((value) => (
          <button
            key={value}
            onClick={() => setSearchParams(value === 'all' ? {} : { type: value })}
            className={cn(
              'px-2 py-1.5 text-sm',
              tab === value ? 'border-b-2 border-fg font-medium text-fg' : 'text-muted hover:text-fg',
            )}
          >
            {t(TABS[value])}
          </button>
        ))}
      </div>

      {failure && <p className="mt-4 text-sm text-err">{String(failure.message)}</p>}
      {loading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

      <div className="mt-4 overflow-hidden rounded-lg border border-line">
        <table className="w-full table-fixed text-left">
          <thead>
            <tr className="bg-panel/80 text-xs uppercase tracking-wider text-dim">
              <th className="px-3 py-2 font-medium">{t('common.name')}</th>
              <th className="w-[190px] px-3 py-2 font-medium">{t('automations.colTrigger')}</th>
              <th className="w-[170px] px-3 py-2 font-medium">{t('tasks.executor')}</th>
              <th className="w-[170px] px-3 py-2 font-medium">{t('automations.colTiming')}</th>
              <th className="w-[140px] px-3 py-2 font-medium">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => {
              const Icon = TYPE_ICONS[row.type]
              return (
                <tr key={row.id} className="border-t border-line text-base">
                  <td className="px-3 py-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <Icon className={cn('h-3.5 w-3.5 shrink-0', row.enabled ? 'text-accent2' : 'text-muted')} />
                      <span className="truncate" title={row.name}>{row.name}</span>
                      <span className="shrink-0 rounded bg-panel2 px-1 text-xs text-muted">
                        {t(TYPE_LABELS[row.type])}
                      </span>
                    </div>
                    <div className="mt-0.5 truncate text-xs text-muted" title={row.detail}>{row.detail}</div>
                    {row.status && <div className="mt-0.5 text-xs text-muted">{row.status}</div>}
                  </td>
                  <td className="px-3 py-2 text-sm text-muted">
                    {row.type === 'scheduled' ? (
                      <span className="font-mono">{row.trigger}</span>
                    ) : (
                      <span className="flex items-center gap-1.5">
                        <SourceIcon source={row.provider} /> {row.trigger}
                      </span>
                    )}
                  </td>
                  <td className="px-3 py-2 text-muted">
                    {row.group ? (
                      <span className="flex min-w-0 items-center gap-1.5">
                        <UsersRound aria-hidden className="h-3.5 w-3.5 shrink-0" />
                        <span className="truncate">{row.group}</span>
                      </span>
                    ) : (
                      <AgentName id={row.agentId} />
                    )}
                  </td>
                  <td className="break-words px-3 py-2 text-sm text-muted">{row.timing}</td>
                  <td className="px-3 py-2">
                    <div className="flex items-center gap-3">
                      <Switch
                        aria-label={t('automations.active', { name: row.name })}
                        checked={row.enabled}
                        disabled={toggle.isPending}
                        onChange={(enabled) => toggle.mutate({ row, enabled })}
                      />
                      <button className="text-muted hover:text-fg" onClick={() => (row.rule ? setEditingRule(row.rule) : setEditing(row.automation))} title={t('common.edit')} aria-label={t('common.edit')}>
                        <Pencil className="h-3.5 w-3.5" />
                      </button>
                      {row.type === 'scheduled' && (
                        <button className="text-muted hover:text-fg" onClick={() => runNow.mutate(row.id)} title={t('automations.runNow')} aria-label={t('automations.runNow')}>
                          <Play className="h-3.5 w-3.5" />
                        </button>
                      )}
                      <button className="text-muted hover:text-err" onClick={() => remove.mutate(row)} title={t('common.delete')} aria-label={t('common.delete')}>
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
        {!loading && rows.length === 0 && (
          <p className="px-3 py-10 text-center text-sm text-muted">{t('automations.emptyUnified')}</p>
        )}
      </div>
    </div>
  )
}
