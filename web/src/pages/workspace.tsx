import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, Check, Plus, RotateCcw, Settings2, Trash2 } from 'lucide-react'
import { api, type Workspace } from '../lib/api'
import { ApiError, errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'

export default function WorkspacePage() {
  const { t } = useI18n()
  const { workspaceId, setWorkspaceId, workspaces } = useWorkspace()
  const qc = useQueryClient()
  const [wsNameInput, setWsNameInput] = useState('')
  const [wsOpen, setWsOpen] = useState(false)

  const { data: stopped } = useQuery({ queryKey: ['workspaces', 'stopped'], queryFn: api.stoppedWorkspaces })
  const [deleting, setDeleting] = useState<Workspace | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: ['workspaces'] })
  const stop = useMutation({ mutationFn: (id: string) => api.stopWorkspace(id), onSuccess: refresh })
  const restore = useMutation({ mutationFn: (id: string) => api.restoreWorkspace(id), onSuccess: refresh })
  const lifecycleError = (error: unknown) =>
    error instanceof ApiError && error.code === 'E_BUSY'
      ? t('workspace.busy')
      : error instanceof ApiError && error.code === 'E_KEPT'
        ? t('workspace.kept')
        : errorMessage(error)

  const createWorkspace = useMutation({
    mutationFn: () => api.createWorkspace({ name: wsNameInput }),
    onSuccess: (ws) => {
      setWsOpen(false)
      setWsNameInput('')
      setWorkspaceId(ws.id)
      qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })

  return (
    <div className="mx-auto max-w-[900px] px-6 py-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.workspace')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('shell.workspaces')}</p>
        </div>
        <Dialog open={wsOpen} onOpenChange={setWsOpen}>
          <DialogTrigger asChild>
            <Button variant="primary" size="sm">
              <Plus className="h-3.5 w-3.5" /> {t('workspace.workspaceButton')}
            </Button>
          </DialogTrigger>
          <DialogContent title={t('workspace.newWorkspace')}>
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault()
                createWorkspace.mutate()
              }}
            >
              <Input
                autoFocus
                value={wsNameInput}
                onChange={(e) => setWsNameInput(e.target.value)}
                placeholder={t('workspace.wsNamePlaceholder')}
              />
              {createWorkspace.error && (
                <p className="text-[12px] text-err">{String(createWorkspace.error.message)}</p>
              )}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" onClick={() => setWsOpen(false)}>
                  {t('common.cancel')}
                </Button>
                <Button type="submit" variant="primary" disabled={!wsNameInput || createWorkspace.isPending}>
                  {t('common.create')}
                </Button>
              </div>
            </form>
          </DialogContent>
        </Dialog>
      </div>

      <div className="mt-4 overflow-hidden rounded-lg border border-line">
        {workspaces.map((w) => (
          <div
            key={w.id}
            className="flex items-center justify-between border-b border-line/60 px-3 py-2 last:border-0"
          >
            <button
              type="button"
              onClick={() => setWorkspaceId(w.id)}
              className="flex min-w-0 items-center gap-2 text-left"
            >
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-panel2 text-[10px] uppercase text-muted">
                {w.name.slice(0, 1)}
              </span>
              <span className="truncate text-[12.5px]">{w.name}</span>
              {w.id === workspaceId && <Check className="h-3.5 w-3.5 text-accent2" />}
            </button>
            <div className="flex shrink-0 items-center gap-3">
              <Link
                to={`/workspaces/${w.id}/settings`}
                className="inline-flex items-center gap-1 text-[11.5px] text-muted hover:text-fg"
              >
                <Settings2 className="h-3.5 w-3.5" />
                {t('workspaceSettings.menu')}
              </Link>
              {w.id !== 'ws_default' && workspaces.length > 1 && (
                <button
                  type="button"
                  title={t('workspace.stopHint')}
                  disabled={stop.isPending}
                  onClick={() => stop.mutate(w.id)}
                  className="inline-flex items-center gap-1 text-[11.5px] text-muted hover:text-fg disabled:opacity-50"
                >
                  <Archive className="h-3.5 w-3.5" />
                  {t('workspace.stop')}
                </button>
              )}
            </div>
          </div>
        ))}
        {workspaces.length === 0 && (
          <p className="px-3 py-6 text-[12px] text-muted">{t('common.loading')}</p>
        )}
      </div>
      {stop.error && <p className="mt-2 text-[12px] text-err">{lifecycleError(stop.error)}</p>}

      {(stopped?.items.length ?? 0) > 0 && (
        <section className="mt-6">
          <h2 className="text-[13px] font-medium">{t('workspace.stopped')}</h2>
          <p className="mt-1 text-[11.5px] text-muted">{t('workspace.stoppedHint')}</p>
          <div className="mt-2 overflow-hidden rounded-lg border border-line">
            {stopped?.items.map((w) => (
              <div
                key={w.id}
                className="flex items-center justify-between border-b border-line/60 px-3 py-2 last:border-0"
              >
                <span className="flex min-w-0 items-center gap-2 text-muted">
                  <span className="flex h-5 w-5 items-center justify-center rounded-full bg-panel2 text-[10px] uppercase">
                    {w.name.slice(0, 1)}
                  </span>
                  <span className="truncate text-[12.5px]">{w.name}</span>
                </span>
                <div className="flex shrink-0 items-center gap-3">
                  <button
                    type="button"
                    disabled={restore.isPending}
                    onClick={() => restore.mutate(w.id)}
                    className="inline-flex items-center gap-1 text-[11.5px] text-muted hover:text-fg disabled:opacity-50"
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    {t('workspace.restore')}
                  </button>
                  <button
                    type="button"
                    onClick={() => setDeleting(w)}
                    className="inline-flex items-center gap-1 text-[11.5px] text-err/80 hover:text-err"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    {t('workspace.delete')}
                  </button>
                </div>
              </div>
            ))}
          </div>
          {restore.error && <p className="mt-2 text-[12px] text-err">{errorMessage(restore.error)}</p>}
        </section>
      )}
      {deleting && (
        <DeleteWorkspaceDialog
          workspace={deleting}
          onClose={() => setDeleting(null)}
          onDeleted={() => {
            setDeleting(null)
            refresh()
          }}
          errorText={lifecycleError}
        />
      )}
    </div>
  )
}

/** Deleting for good shows what goes with the workspace and asks for its name. */
function DeleteWorkspaceDialog({
  workspace,
  onClose,
  onDeleted,
  errorText,
}: {
  workspace: Workspace
  onClose: () => void
  onDeleted: () => void
  errorText: (error: unknown) => string
}) {
  const { t } = useI18n()
  const [confirm, setConfirm] = useState('')
  const { data: contents } = useQuery({
    queryKey: ['workspace-contents', workspace.id],
    queryFn: () => api.workspaceContents(workspace.id),
  })
  const remove = useMutation({ mutationFn: () => api.deleteWorkspace(workspace.id, confirm), onSuccess: onDeleted })
  const counts = contents
    ? (
        [
          ['tasks', contents.tasks],
          ['runs', contents.runs],
          ['agents', contents.agents],
          ['groups', contents.groups],
          ['automations', contents.automations],
          ['projects', contents.projects],
          ['documents', contents.documents],
          ['skills', contents.skills],
        ] as const
      ).filter(([, n]) => n > 0)
    : []
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent title={t('workspace.deleteTitle', { name: workspace.name })}>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            remove.mutate()
          }}
        >
          <p className="text-[12px] text-muted">{t('workspace.deleteHint')}</p>
          {contents && (
            <p className="text-[12px]">
              {counts.length === 0
                ? t('workspace.deleteEmpty')
                : counts.map(([key, n]) => t(`workspace.count.${key}`, { count: n })).join(' · ')}
            </p>
          )}
          <p className="text-[11.5px] text-muted">{t('workspace.deleteKeeps')}</p>
          <label className="flex flex-col gap-1 text-[12px]">
            {t('workspace.deleteConfirm', { name: workspace.name })}
            <Input autoFocus value={confirm} onChange={(e) => setConfirm(e.target.value)} placeholder={workspace.name} />
          </label>
          {remove.error && <p className="text-[12px] text-err">{errorText(remove.error)}</p>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="danger" disabled={confirm !== workspace.name || remove.isPending}>
              {t('workspace.deleteForGood')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
