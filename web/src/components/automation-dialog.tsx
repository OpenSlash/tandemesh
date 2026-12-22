import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, UserCheck, Zap } from 'lucide-react'
import { api, type AssignmentRule, type UnifiedAutomation } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { useWorkspace } from '../lib/workspace'
import { ExecutorSelect } from './executor-select'
import { AssignmentRuleForm } from './assignment-rule-form'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Switch } from './ui/switch'
import { Textarea } from './ui/textarea'
import { SkipCheckFields, skipCheck, skipText } from './skip-check-fields'

const TRIGGERS: Record<string, string> = {
  any: 'automations.triggerAny',
  created: 'automations.triggerCreated',
  updated: 'automations.triggerUpdated',
  label: 'automations.triggerLabel',
  assign: 'automations.triggerAssign',
  comment: 'automations.triggerComment',
  pull_request: 'automations.triggerPullRequest',
  pull_request_merged: 'automations.triggerPullRequestMerged',
  pipeline: 'automations.triggerPipeline',
  rule: 'automations.triggerRule',
}

/** The translation key of a trigger, if it is one people choose. */
export const triggerLabelKey = (kind: string): string | undefined => TRIGGERS[kind]

const KINDS = {
  schedule: { icon: CalendarClock, label: 'automations.typeSchedule' },
  event: { icon: Zap, label: 'automations.typeEvent' },
  assign: { icon: UserCheck, label: 'rules.title' },
}
/** What people can make: an automation of either kind, or a rule that assigns issues. */
export type NewKind = keyof typeof KINDS

/** Creates an automation or an assignment rule, or edits one. Keyed by its subject, so it opens with that one's values. */
export function AutomationDialog({ automation, rule, kind: startKind, onClose }: { automation?: UnifiedAutomation; rule?: AssignmentRule; kind: NewKind; onClose: () => void }) {
  const { t } = useI18n()
  const [chosen, setChosen] = useState(startKind)
  const kind: NewKind = rule ? 'assign' : (automation?.kind ?? chosen)
  const isNew = !automation && !rule
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        title={t(isNew ? 'automations.new' : rule ? 'rules.edit' : 'automations.edit')}
        description={automation ? automation.name : t(kind === 'assign' ? 'rules.hint' : 'automations.unifiedNewHint')}
      >
        {isNew && (
          <div className="mb-3 flex gap-1 rounded-md bg-panel2 p-1">
            {(Object.keys(KINDS) as NewKind[]).map((value) => {
              const { icon: Icon, label } = KINDS[value]
              return (
                <button
                  key={value}
                  type="button"
                  onClick={() => setChosen(value)}
                  className={cn(
                    'flex h-7 flex-1 items-center justify-center gap-1 rounded text-[11.5px]',
                    kind === value ? 'bg-panel text-fg shadow-sm' : 'text-muted hover:text-fg',
                  )}
                >
                  <Icon className="h-3.5 w-3.5" />
                  {t(label)}
                </button>
              )
            })}
          </div>
        )}
        {kind === 'assign' ? (
          <AssignmentRuleForm rule={rule} onClose={onClose} />
        ) : (
          <AutomationForm automation={automation} kind={kind} onClose={onClose} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function AutomationForm({ automation, kind, onClose }: { automation?: UnifiedAutomation; kind: UnifiedAutomation['kind']; onClose: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaceId } = useWorkspace()
  const wb = automation?.writeback ?? {}
  const [form, setForm] = useState({
    name: automation?.name ?? '',
    agentId: automation?.groupId ? '' : (automation?.agentId ?? 'claude'),
    groupId: automation?.groupId ?? '',
    prompt: automation?.prompt ?? '',
    schedule: automation?.schedule || '0 9 * * 1-5',
    repo: automation?.repo ?? '',
    precheck: automation?.precheck ?? '',
    missedGraceSeconds: automation?.missedGraceSeconds ?? 0,
    reuseSession: automation?.reuseSession ?? false,
    provider: automation?.provider || 'github',
    instance: automation?.instance ?? '',
    triggerKind: automation?.triggerKind || 'label',
    triggerValue: automation ? (automation.triggerValue ?? '') : 'agent:fix',
    status: wb.status === true,
    customFields: String(wb.customFields ?? ''),
    pipelineMaxRetries: Number(wb.pipelineMaxRetries ?? 3),
    pipelineCooldownSeconds: Number(wb.pipelineCooldownSeconds ?? 0),
    pipelineBranches: String(wb.pipelineBranches ?? ''),
    pipelineLabels: String(wb.pipelineLabels ?? ''),
    skipLabels: skipText(automation?.skip?.labels),
    skipWords: skipText(automation?.skip?.words),
  })
  const set = <K extends keyof typeof form>(key: K) => (value: (typeof form)[K]) => setForm((f) => ({ ...f, [key]: value }))
  const text = (key: 'name' | 'prompt' | 'schedule' | 'repo' | 'precheck' | 'instance' | 'triggerValue' | 'customFields' | 'pipelineBranches' | 'pipelineLabels') => ({
    value: form[key],
    onChange: (e: { target: { value: string } }) => set(key)(e.target.value),
  })
  const number = (key: 'missedGraceSeconds' | 'pipelineMaxRetries' | 'pipelineCooldownSeconds') => ({
    type: 'number',
    value: form[key],
    onChange: (e: { target: { value: string } }) => set(key)(Number(e.target.value)),
  })

  const { data: agents } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId) })
  const { data: groups } = useQuery({ queryKey: ['groups', workspaceId], queryFn: () => api.groups(workspaceId) })
  const { data: providers } = useQuery({ queryKey: ['providers'], queryFn: api.providers })

  const save = useMutation({
    mutationFn: () => {
      const { name, agentId, groupId, prompt, schedule, repo, precheck, missedGraceSeconds, reuseSession, provider, instance, triggerKind, triggerValue, skipLabels, skipWords, ...writeback } = form
      const body =
        kind === 'schedule'
          ? { name, agentId, groupId, prompt, schedule, repo, precheck, missedGraceSeconds, reuseSession: reuseSession && !groupId }
          : { name, agentId, groupId, prompt, provider, instance: instance.trim(), triggerKind, triggerValue, writeback, skip: skipCheck(skipLabels, skipWords) }
      return automation
        ? api.updateAutomation(automation.id, body)
        : api.createAutomation({ ...body, kind, workspaceId, enabled: true })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['automations', workspaceId] })
      onClose()
    },
  })
  // One that already answers to every repository may stay so.
  const complete =
    form.name.trim() !== '' &&
    (kind === 'schedule' ? form.prompt.trim() !== '' && form.schedule.trim() !== '' : form.instance.trim() !== '' || (!!automation && !automation.instance))

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate()
      }}
    >
      <Field label={t('common.name')}>
        <Input className="mt-1" {...text('name')} />
      </Field>
      <Field label={t('automations.executor')}>
        <ExecutorSelect
          className="mt-1"
          agents={agents?.items ?? []}
          groups={groups?.items ?? []}
          value={{ agentId: form.agentId || undefined, groupId: form.groupId || undefined }}
          onChange={(v) => setForm((f) => ({ ...f, agentId: v.groupId ? '' : (v.agentId ?? ''), groupId: v.groupId ?? '' }))}
        />
        {form.groupId && <p className="mt-1 text-[10.5px] text-muted/70">{t(kind === 'schedule' ? 'automations.groupHintSchedule' : 'automations.groupHintEvent')}</p>}
      </Field>

      {kind === 'schedule' ? (
        <>
          <Field label={t('automations.schedule')}>
            <Input className="mt-1 font-mono" {...text('schedule')} />
          </Field>
          <Field label={t('common.repository')}>
            <Input className="mt-1" placeholder="owner/repo" {...text('repo')} />
          </Field>
        </>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-2">
            <Field label={t('meta.provider')}>
              <Select className="mt-1" value={form.provider} onChange={set('provider')}>
                {(providers?.items ?? []).filter((p) => p.kind === 'task' || p.id === form.provider).map((p) => (
                  <option key={p.id} value={p.id}>{p.name}</option>
                ))}
              </Select>
            </Field>
            <Field label={t('automations.scope')}>
              <Input className="mt-1" placeholder="owner/repo" {...text('instance')} />
            </Field>
            <Field label={t('automations.trigger')}>
              <Select className="mt-1" value={form.triggerKind} onChange={set('triggerKind')}>
                {Object.entries(TRIGGERS).map(([value, key]) => (
                  <option key={value} value={value}>{t(key)}</option>
                ))}
              </Select>
            </Field>
            <Field label={t('automations.value')}>
              <Input className="mt-1" {...text('triggerValue')} />
            </Field>
          </div>
          <p className="text-[11px] text-muted">{t('automations.scopeHint')}</p>
          <SkipCheckFields labels={form.skipLabels} words={form.skipWords} onLabels={set('skipLabels')} onWords={set('skipWords')} />
        </>
      )}

      <Field label={t('common.prompt')}>
        <Textarea className="mt-1 min-h-28" {...text('prompt')} />
      </Field>

      {kind === 'schedule' ? (
        <>
          <Field label={t('automations.precheck')}>
            <Input className="mt-1 font-mono" placeholder="npm run precheck" {...text('precheck')} />
          </Field>
          <Field label={t('automations.missedGrace')}>
            <Input className="mt-1" {...number('missedGraceSeconds')} />
          </Field>
          {!form.groupId && (
            <label className="flex items-center gap-2 text-[12px] text-muted">
              <Switch checked={form.reuseSession} onChange={set('reuseSession')} />
              {t('automations.reuseSession')}
            </label>
          )}
        </>
      ) : (
        <>
          {form.triggerKind === 'pipeline' && (
            <div className="grid grid-cols-2 gap-2 rounded-md border border-line bg-panel/40 p-2">
              <Field label={t('automations.pipelineRetries')}>
                <Input className="mt-1" {...number('pipelineMaxRetries')} />
              </Field>
              <Field label={t('automations.pipelineCooldown')}>
                <Input className="mt-1" {...number('pipelineCooldownSeconds')} />
              </Field>
              <Field label={t('automations.pipelineBranches')}>
                <Input className="mt-1" placeholder="main,release/*" {...text('pipelineBranches')} />
              </Field>
              <Field label={t('automations.pipelineLabels')}>
                <Input className="mt-1" placeholder="bug,critical" {...text('pipelineLabels')} />
              </Field>
            </div>
          )}
          {form.provider === 'jira' && (
            <Field label={t('automations.customFields')}>
              <Input className="mt-1" placeholder="customfield_10010=Story Points" {...text('customFields')} />
            </Field>
          )}
          <label className="flex items-center gap-2 text-[12px] text-muted">
            <Switch checked={form.status} onChange={set('status')} />
            {t('automations.writebackStatus')}
          </label>
        </>
      )}

      {save.error && <p className="text-[12px] text-err">{String(save.error.message)}</p>}
      <div className="mt-1 flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>{t('common.cancel')}</Button>
        <Button type="submit" variant="primary" disabled={!complete || save.isPending}>
          {t(automation ? 'common.save' : 'common.create')}
        </Button>
      </div>
    </form>
  )
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="min-w-0 text-[12px] text-muted">
      {label}
      {children}
    </label>
  )
}
