import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, Pencil, Plus, Trash2, UsersRound } from 'lucide-react'
import { api, type AssignmentRule } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { AgentName } from './agent-name'
import { ExecutorSelect, type Executor } from './executor-select'
import { SourceIcon, useSourceName } from './source'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { Picker, type PickerOption } from './ui/select'
import { Switch } from './ui/switch'

/** The rules that hand synced issues to an agent or a group. */
export function AssignmentRulesPanel() {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const qc = useQueryClient()
  const sourceName = useSourceName()
  const [editing, setEditing] = useState<AssignmentRule | 'new'>()

  const { data } = useQuery({ queryKey: ['assignment-rules', workspaceId], queryFn: () => api.assignmentRules(workspaceId) })
  const { data: groups } = useQuery({ queryKey: ['groups', workspaceId], queryFn: () => api.groups(workspaceId) })
  const rules = data?.items ?? []

  const invalidate = () => qc.invalidateQueries({ queryKey: ['assignment-rules', workspaceId] })
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) => api.updateAssignmentRule(id, { enabled }),
    onSuccess: invalidate,
  })
  const remove = useMutation({ mutationFn: (id: string) => api.deleteAssignmentRule(id), onSuccess: invalidate })

  return (
    <section className="mt-8">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-[13px] font-medium">{t('rules.title')}</h2>
          <p className="mt-0.5 text-[11.5px] text-muted">{t('rules.hint')}</p>
        </div>
        <Button size="sm" onClick={() => setEditing('new')}>
          <Plus className="h-3.5 w-3.5" /> {t('rules.new')}
        </Button>
      </div>
      <div className="mt-2 space-y-2">
        {rules.map((rule) => (
          <div key={rule.id} className="flex items-center gap-3 rounded-lg border border-line bg-panel/40 px-3 py-2.5">
            <div className="min-w-0 flex-1">
              {rule.name && <p className="truncate text-[12.5px]" title={rule.name}>{rule.name}</p>}
              <div className="mt-0.5 flex min-w-0 flex-wrap items-center gap-1.5 text-[11.5px] text-muted">
                {rule.provider && <SourceIcon source={rule.provider} />}
                <span className="truncate">{rule.instance || (rule.provider ? sourceName(rule.provider) : t('rules.anySource'))}</span>
                {rule.label && <span className="rounded bg-panel2 px-1.5 py-0.5 text-[10px]">{rule.label}</span>}
                <ArrowRight aria-hidden className="h-3 w-3 shrink-0" />
                {rule.groupId ? (
                  <span className="inline-flex items-center gap-1.5 text-fg/90">
                    <UsersRound aria-hidden className="h-3.5 w-3.5 shrink-0" />
                    {groups?.items.find((g) => g.id === rule.groupId)?.name ?? rule.groupId}
                  </span>
                ) : (
                  <AgentName id={rule.agentId} className="text-fg/90" />
                )}
                <span>· {t(rule.autoDispatch ? 'rules.startsNow' : 'rules.onlyAssigns')}</span>
              </div>
            </div>
            <Switch
              aria-label={t('automations.active', { name: rule.name || t('rules.title') })}
              checked={rule.enabled}
              disabled={toggle.isPending}
              onChange={(enabled) => toggle.mutate({ id: rule.id, enabled })}
            />
            <button className="text-muted hover:text-fg" onClick={() => setEditing(rule)} title={t('common.edit')} aria-label={t('common.edit')}>
              <Pencil className="h-3.5 w-3.5" />
            </button>
            <button className="text-muted hover:text-err" onClick={() => remove.mutate(rule.id)} title={t('common.delete')} aria-label={t('common.delete')}>
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
        {rules.length === 0 && <p className="text-[11.5px] text-muted">{t('rules.empty')}</p>}
      </div>
      {editing && (
        <RuleDialog key={editing === 'new' ? 'new' : editing.id} rule={editing === 'new' ? undefined : editing} onClose={() => setEditing(undefined)} />
      )}
    </section>
  )
}

const sourceKey = (provider: string, instance: string) => (provider || instance ? `${provider} ${instance}` : '')

function RuleDialog({ rule, onClose }: { rule?: AssignmentRule; onClose: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaceId } = useWorkspace()
  const sourceName = useSourceName()
  const [name, setName] = useState(rule?.name ?? '')
  const [source, setSource] = useState(sourceKey(rule?.provider ?? '', rule?.instance ?? ''))
  const [label, setLabel] = useState(rule?.label ?? '')
  const [executor, setExecutor] = useState<Executor>({ agentId: rule?.agentId, groupId: rule?.groupId })
  const [repo, setRepo] = useState(rule?.repo ?? '')
  const [autoDispatch, setAutoDispatch] = useState(rule?.autoDispatch ?? false)

  const { data: agents } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId) })
  const { data: groups } = useQuery({ queryKey: ['groups', workspaceId], queryFn: () => api.groups(workspaceId) })
  const { data: connections } = useQuery({ queryKey: ['connections', workspaceId], queryFn: () => api.connections(workspaceId) })

  // What is bound here, and what the rule already names though it is not.
  const sources: PickerOption[] = [{ value: '', label: t('rules.anySource') }]
  const offer = (provider: string, instance: string, label: string) => {
    const value = sourceKey(provider, instance)
    if (!sources.some((s) => s.value === value)) sources.push({ value, label, icon: <SourceIcon source={provider} /> })
  }
  for (const c of connections?.items ?? []) {
    for (const b of c.bindings ?? []) {
      // A repository's id is its full name; a project's is not for reading.
      offer(c.provider, b.externalId, b.kind === 'repo' ? b.externalId : b.name || b.externalId)
    }
  }
  if (rule?.provider || rule?.instance) offer(rule.provider, rule.instance, rule.instance || sourceName(rule.provider))

  const save = useMutation({
    mutationFn: () => {
      const cut = source.indexOf(' ')
      const body = {
        name: name.trim(),
        provider: source.slice(0, Math.max(cut, 0)),
        instance: source.slice(cut + 1),
        label: label.trim(),
        agentId: executor.agentId ?? '',
        groupId: executor.groupId ?? '',
        repo: repo.trim(),
        autoDispatch,
      }
      return rule ? api.updateAssignmentRule(rule.id, body) : api.createAssignmentRule({ ...body, workspaceId })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['assignment-rules', workspaceId] })
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent title={t(rule ? 'rules.edit' : 'rules.new')} description={t('rules.hint')}>
        <form
          className="flex flex-col gap-3 [&>label]:text-[12px] [&>label]:text-muted"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate()
          }}
        >
          <label>
            {t('rules.source')}
            <Picker className="mt-1" value={source} onChange={setSource} options={sources} ariaLabel={t('rules.source')} />
          </label>
          <label>
            {t('rules.label')}
            <Input className="mt-1" value={label} placeholder="bug" onChange={(e) => setLabel(e.target.value)} />
          </label>
          <label>
            {t('rules.assignTo')}
            <ExecutorSelect className="mt-1" agents={agents?.items ?? []} groups={groups?.items ?? []} value={executor} onChange={setExecutor} emptyLabel={t('rules.choose')} />
          </label>
          <label>
            {t('rules.repo')}
            <Input className="mt-1" value={repo} placeholder="owner/repo" onChange={(e) => setRepo(e.target.value)} />
          </label>
          <label>
            {t('rules.name')}
            <Input className="mt-1" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="flex items-center gap-2">
            <Switch checked={autoDispatch} onChange={setAutoDispatch} />
            {t('rules.startNow')}
          </label>
          {save.error && <p className="text-[12px] text-err">{String(save.error.message)}</p>}
          <div className="mt-1 flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" variant="primary" disabled={(!executor.agentId && !executor.groupId) || save.isPending}>
              {t(rule ? 'common.save' : 'common.create')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
