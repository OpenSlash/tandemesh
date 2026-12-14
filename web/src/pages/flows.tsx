import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Copy, Trash2, Workflow } from 'lucide-react'
import { api, type Flow } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Textarea } from '../components/ui/textarea'
import { confirmAction } from '../components/ui/ask'
import { AgentTabs } from '../components/agent-tabs'
import { FlowLine, FlowStepsEditor, useFlowDraft, useFlowName } from '../components/flow-editor'
import { FlowGraph } from '../components/flow-graph'

/** A workspace's flows, and the templates new ones start from. */
export default function FlowsPage() {
  const { t } = useI18n()
  const { workspaceId, workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const all = searchParams.get('scope') === 'all'
  const scope = all ? 'all' : workspaceId
  const qc = useQueryClient()
  const navigate = useNavigate()
  const flowName = useFlowName()
  const { data, isLoading } = useQuery({ queryKey: ['flows', scope], queryFn: () => api.flows(scope) })
  const { data: templates } = useQuery({ queryKey: ['flow-templates'], queryFn: api.flowTemplates })
  const flows = data?.items ?? []
  const copy = useMutation({
    mutationFn: (template: Flow) =>
      api.createFlow({ workspaceId, name: flowName(template), description: t(`flows.template.${template.id}.description`), steps: template.steps }),
    onSuccess: (flow) => {
      qc.invalidateQueries({ queryKey: ['flows'] })
      navigate(`/flows/${flow.id}`)
    },
  })

  return (
    <div className="px-6 py-5">
      <AgentTabs all={all} />
      <h1 className="text-[18px] font-semibold tracking-tight">{t('page.flows')}</h1>
      <p className="mt-0.5 max-w-[720px] text-[12px] text-muted">{t('flows.subtitle')}</p>

      {!all && (
        <section className="mt-4">
          <h2 className="text-[12px] font-medium text-fg/80">{t('flows.templates')}</h2>
          <div className="mt-2 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
            {(templates?.items ?? []).map((template) => (
              <div key={template.id} className="rounded-lg border border-dashed border-line2 p-3">
                <div className="flex items-center gap-2">
                  <Workflow className="h-3.5 w-3.5 text-muted" />
                  <span className="text-[13px] font-medium">{flowName(template)}</span>
                  <Button size="sm" variant="ghost" className="ml-auto" disabled={copy.isPending} onClick={() => copy.mutate(template)}>
                    <Copy className="h-3 w-3" /> {t('flows.use')}
                  </Button>
                </div>
                <p className="mt-1 text-[11px] text-muted">{t(`flows.template.${template.id}.description`)}</p>
                <div className="mt-2">
                  <FlowLine steps={template.steps} />
                </div>
              </div>
            ))}
          </div>
          {copy.error && <p className="mt-2 text-[12px] text-err">{String(copy.error.message)}</p>}
        </section>
      )}

      <section className="mt-6">
        <h2 className="text-[12px] font-medium text-fg/80">{t('flows.saved')}</h2>
        {isLoading && <p className="mt-2 text-[12px] text-muted">{t('common.loading')}</p>}
        {!isLoading && flows.length === 0 && <p className="mt-2 text-[12px] text-muted">{t('flows.empty')}</p>}
        <div className="mt-2 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {flows.map((flow) => (
            <div
              key={flow.id}
              onClick={() => navigate(`/flows/${flow.id}`)}
              className="cursor-pointer rounded-lg border border-line bg-panel/40 p-3 hover:border-line2"
            >
              <div className="flex items-center gap-2">
                <Workflow className="h-3.5 w-3.5 text-accent2" />
                <span className="text-[13px] font-medium">{flow.name}</span>
                <span className="ml-auto text-[10.5px] text-muted">{t('flows.stepCount', { count: flow.steps.length })}</span>
              </div>
              {all && (
                <p className="mt-1 text-[10.5px] text-muted">
                  {t('groups.workspace', { name: workspaces.find((w) => w.id === flow.workspaceId)?.name ?? flow.workspaceId ?? '' })}
                </p>
              )}
              {flow.description && <p className="mt-1 line-clamp-2 text-[11px] text-muted">{flow.description}</p>}
              <div className="mt-2">
                <FlowLine steps={flow.steps} />
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

/** One flow: its name, what it is for, and its steps. */
export function FlowDetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { data: flow, error } = useQuery({ queryKey: ['flow', id], queryFn: () => api.flow(id) })
  const { steps, setSteps, dirty: stepsChanged } = useFlowDraft(flow?.steps)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  useEffect(() => {
    if (!flow) return
    setName(flow.name)
    setDescription(flow.description ?? '')
  }, [flow])
  const save = useMutation({
    mutationFn: () => api.updateFlow(id, { name, description, steps }),
    onSuccess: (saved) => {
      qc.setQueryData(['flow', id], saved)
      qc.invalidateQueries({ queryKey: ['flows'] })
    },
  })
  const remove = useMutation({
    mutationFn: () => api.deleteFlow(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['flows'] })
      navigate('/flows')
    },
  })
  const dirty = !!flow && (stepsChanged || name !== flow.name || description !== (flow.description ?? ''))
  const problems = save.error ? String(save.error.message).split('\n') : []

  return (
    <div className="mx-auto max-w-[900px] px-6 py-5">
      <Link to="/flows" className="inline-flex items-center gap-1 text-[12px] text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('page.flows')}
      </Link>
      {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
      {flow && (
        <div className="mt-3 space-y-3">
          <div className="flex items-center gap-2">
            <Input className="text-[15px] font-semibold" value={name} onChange={(e) => setName(e.target.value)} aria-label={t('common.name')} />
            <Button
              size="sm"
              variant="ghost"
              className="text-err"
              disabled={remove.isPending}
              onClick={async () => {
                if (await confirmAction({ action: t('common.delete'), message: t('flows.deleteConfirm', { name: flow.name }), danger: true })) remove.mutate()
              }}
            >
              <Trash2 className="h-3.5 w-3.5" /> {t('common.delete')}
            </Button>
          </div>
          <Textarea rows={2} value={description} placeholder={t('flows.descriptionPlaceholder')} onChange={(e) => setDescription(e.target.value)} />
          <p className="text-[10.5px] text-muted/70">{t('flows.hint')}</p>
          <FlowGraph steps={steps} />
          <FlowStepsEditor steps={steps} onChange={setSteps} />
          {problems.length > 0 && (
            <ul className="space-y-0.5 rounded border border-err/40 bg-err/5 px-2 py-1.5 text-[11.5px] text-err">
              {problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          )}
          <div className="flex justify-end">
            <Button size="sm" variant="primary" disabled={!dirty || !name.trim() || save.isPending} onClick={() => save.mutate()}>
              {t('common.save')}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
