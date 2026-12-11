import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type AssignmentRule } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { ExecutorSelect, type Executor } from './executor-select'
import { SourceIcon, useSourceName } from './source'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { Picker, type PickerOption } from './ui/select'
import { Switch } from './ui/switch'

const sourceKey = (provider: string, instance: string) => (provider || instance ? `${provider} ${instance}` : '')

/** Makes or edits a rule that hands synced issues to an agent or a group. */
export function AssignmentRuleDialog({ rule, onClose }: { rule?: AssignmentRule; onClose: () => void }) {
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
