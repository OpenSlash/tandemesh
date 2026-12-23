import { useState } from 'react'
import { useIsMutating, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { api, type Task } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Textarea } from './ui/textarea'

const CREATE = ['create-task']

/** Creates a local task and, when someone is chosen to do it, can start them. */
export function NewTaskDialog({ open, onOpenChange, chooseWorkspace }: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Offers the workspace, for a page that shows every one. */
  chooseWorkspace: boolean
}) {
  const { t } = useI18n()
  // Closing midway would lose the word that the task exists but did not start.
  const busy = useIsMutating({ mutationKey: CREATE }) > 0
  return (
    <Dialog open={open} onOpenChange={(next) => (next || !busy) && onOpenChange(next)}>
      <DialogContent title={t('tasks.newTask')} description={t('tasks.newTaskHint')}>
        <NewTaskForm chooseWorkspace={chooseWorkspace} onClose={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function NewTaskForm({ chooseWorkspace, onClose }: { chooseWorkspace: boolean; onClose: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { workspaceId, workspaces } = useWorkspace()
  const [chosenWorkspace, setWorkspace] = useState('')
  const workspace = chosenWorkspace || workspaceId
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [labels, setLabels] = useState('')
  // '' leaves it for later; else 'agent:<id>' or 'group:<id>'.
  const [worker, setWorker] = useState('')
  const [repo, setRepo] = useState('')
  // The task exists but its worker did not start; creating again would double it.
  const [stuck, setStuck] = useState<{ task: Task; message: string } | null>(null)
  const { data: agents } = useQuery({ queryKey: ['agents', workspace], queryFn: () => api.agents(workspace) })
  const { data: groups } = useQuery({ queryKey: ['groups', workspace], queryFn: () => api.groups(workspace) })
  const workers = (agents?.items ?? []).filter((agent) => !agent.role)

  const create = useMutation({
    mutationKey: CREATE,
    mutationFn: async (start: boolean) => {
      const at = worker.indexOf(':')
      const kind = worker.slice(0, at)
      const id = worker.slice(at + 1)
      const task = await api.createTask({
        title: title.trim(),
        body,
        workspaceId: workspace,
        labels: labels.split(/[,，]/).map((v) => v.trim()).filter(Boolean),
      })
      try {
        if (kind === 'agent') await api.assignTask(task.id, { agentId: id })
        if (kind === 'group') await api.assignTask(task.id, { groupId: id })
        if (start && kind === 'group') await api.startGroupRun(task.id, { groupId: id, repo: repo.trim() })
        if (start && kind === 'agent') await api.startTaskRun(task.id, { agentId: id, repo: repo.trim(), role: 'lead' })
      } catch (error) {
        return { task, message: errorMessage(error) }
      }
      return { task, message: '' }
    },
    onSuccess: ({ task, message }) => {
      void qc.invalidateQueries({ queryKey: ['tasks'] })
      if (message) {
        setStuck({ task, message })
        return
      }
      onClose()
      navigate(`/tasks/${task.id}`)
    },
  })

  if (stuck) {
    return (
      <div className="flex flex-col gap-3 text-[12px]">
        <p role="alert" className="text-err">{t('tasks.startFailed', { error: stuck.message })}</p>
        <div className="flex justify-end">
          <Button asChild variant="primary">
            <Link to={`/tasks/${stuck.task.id}`} onClick={onClose}>{t('tasks.openFull')}</Link>
          </Button>
        </div>
      </div>
    )
  }

  const blocked = !title.trim() || create.isPending
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (!blocked) create.mutate(Boolean(worker))
      }}
    >
      {chooseWorkspace && (
        <label className="text-[12px] text-muted">
          {t('tasks.newTaskWorkspace')}
          <Select
            className="mt-1"
            value={workspace}
            onChange={(id) => {
              setWorkspace(id)
              setWorker('')
            }}
          >
            {workspaces.map((w) => (
              <option key={w.id} value={w.id}>
                {w.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="text-[12px] text-muted">
        {t('tasks.newTaskTitle')}
        <Input className="mt-1" autoFocus value={title} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label className="text-[12px] text-muted">
        {t('common.description')}
        <Textarea className="mt-1" rows={5} value={body} onChange={(e) => setBody(e.target.value)} />
      </label>
      <label className="text-[12px] text-muted">
        {t('common.labels')}
        <Input className="mt-1" value={labels} onChange={(e) => setLabels(e.target.value)} placeholder={t('tasks.newTaskLabels')} />
      </label>
      <label className="text-[12px] text-muted">
        {t('tasks.worker')}
        <Select className="mt-1" value={worker} onChange={setWorker}>
          <option value="">{t('tasks.workerLater')}</option>
          {workers.length > 0 && (
            <optgroup label={t('tasks.agent')}>
              {workers.map((agent) => (
                <option key={agent.id} value={`agent:${agent.id}`}>
                  {agent.name}
                </option>
              ))}
            </optgroup>
          )}
          {(groups?.items ?? []).length > 0 && (
            <optgroup label={t('tasks.group')}>
              {groups?.items.map((group) => (
                <option key={group.id} value={`group:${group.id}`}>
                  {group.name}
                </option>
              ))}
            </optgroup>
          )}
        </Select>
      </label>
      {worker && (
        <label className="text-[12px] text-muted">
          {t('common.repository')}
          <Input className="mt-1" value={repo} onChange={(e) => setRepo(e.target.value)} placeholder={t('task.repoPlaceholder')} />
          <p className="mt-1 text-[10.5px] text-muted/60">{t('tasks.repoHint')}</p>
        </label>
      )}
      {create.error && <p className="text-[12px] text-err">{errorMessage(create.error)}</p>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" disabled={create.isPending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        {worker && (
          <Button type="button" disabled={blocked} onClick={() => create.mutate(false)}>
            {t('common.create')}
          </Button>
        )}
        <Button type="submit" variant="primary" disabled={blocked}>
          {t(worker ? 'tasks.createAndStart' : 'common.create')}
        </Button>
      </div>
    </form>
  )
}
