import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, FolderOpen, Settings2, Trash2, Plug } from 'lucide-react'
import { api } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { isDesktopRuntime } from '../components/app-topbar'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { WorkspaceGuests } from '../components/workspace-guests'
import { WorkspaceIsolation } from '../components/workspace-isolation'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { WorkspaceAddProject } from '../components/workspace-add-project'
import { BindingStateMapping } from '../components/binding-state-mapping'
import { ExternalIdentitiesPanel } from '../components/external-identities-panel'

export default function WorkspaceSettingsPage() {
  const { t } = useI18n()
  const { data: capabilities } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities })
  const { id = '' } = useParams()
  const qc = useQueryClient()
  const { workspaceId, setWorkspaceId, workspaces } = useWorkspace()
  const workspace = workspaces.find((w) => w.id === id)
  const [name, setName] = useState(workspace?.name ?? '')
  const [workdir, setWorkdir] = useState(workspace?.workdir ?? '')
  const [addOpen, setAddOpen] = useState(false)
  const [mappingFor, setMappingFor] = useState('')
  const { data: connectionsData } = useQuery({
    queryKey: ['connections', id],
    queryFn: () => api.connections(id),
    enabled: Boolean(id),
  })

  useEffect(() => {
    if (workspace) {
      setName(workspace.name)
      setWorkdir(workspace.workdir ?? '')
    }
  }, [workspace])

  useEffect(() => {
    if (id && id !== workspaceId) setWorkspaceId(id)
  }, [id, workspaceId, setWorkspaceId])

  const removeBinding = useMutation({
    mutationFn: (bindingId: string) => api.deleteBinding(bindingId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['connections', id] }),
  })

  const rename = useMutation({
    mutationFn: () => api.updateWorkspace(id, { name: name.trim() }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })

  const saveWorkdir = useMutation({
    mutationFn: () => api.updateWorkspace(id, { workdir: workdir.trim() }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
  const workdirChanged = workdir.trim() !== (workspace?.workdir ?? '')
  const pickWorkdir = useMutation({
    mutationFn: () => desktopApi.pickDirectory({ title: t('workspaceSettings.workdir'), current: workdir }),
    onSuccess: ({ path }) => {
      if (!path) return
      setWorkdir(path)
      saveWorkdir.reset()
    },
  })

  return (
    <div className="mx-auto max-w-[900px] px-6 py-5">
      <Link to="/tasks" className="inline-flex items-center gap-1 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('workspaceSettings.back')}
      </Link>

      <div className="mt-3 flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('workspaceSettings.title')}</h1>
          <p className="mt-0.5 text-sm text-muted">{workspace?.name ?? id}</p>
        </div>
        <Link
          to="/workspace"
          className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line2 px-2.5 text-sm text-muted hover:text-fg"
        >
          <Settings2 className="h-3.5 w-3.5" />
          {t('workspaceSettings.manage')}
        </Link>
      </div>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('workspaceSettings.name')}</h2>
        <p className="mt-1 text-sm text-muted">{t('workspaceSettings.nameHint')}</p>
        <form
          className="mt-3 flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim() && name.trim() !== workspace?.name) rename.mutate()
          }}
        >
          <Input
            value={name}
            maxLength={80}
            onChange={(e) => {
              setName(e.target.value)
              if (rename.isSuccess || rename.isError) rename.reset()
            }}
            placeholder={t('workspaceSettings.namePlaceholder')}
          />
          <Button
            type="submit"
            variant="primary"
            disabled={!name.trim() || name.trim() === workspace?.name || rename.isPending}
          >
            {t('common.save')}
          </Button>
        </form>
        <p className="mt-1 text-xs text-dim">
          {id}
          {workspace?.slug ? ` · ${workspace.slug}` : ''}
        </p>
        {rename.isSuccess && <p className="mt-1 text-xs text-ok">{t('workspaceSettings.saved')}</p>}
        {rename.isError && <p className="mt-1 text-xs text-err">{rename.error.message}</p>}
      </section>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('workspaceSettings.workdir')}</h2>
        <p className="mt-1 text-sm text-muted">{t('workspaceSettings.workdirHint')}</p>
        <form
          className="mt-3 flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (workdirChanged) saveWorkdir.mutate()
          }}
        >
          <Input
            value={workdir}
            maxLength={1024}
            className="font-mono"
            onChange={(e) => {
              setWorkdir(e.target.value)
              if (saveWorkdir.isSuccess || saveWorkdir.isError) saveWorkdir.reset()
            }}
            placeholder={t('workspaceSettings.workdirPlaceholder')}
          />
          {isDesktopRuntime() && (
            <Button type="button" variant="secondary" disabled={pickWorkdir.isPending} onClick={() => pickWorkdir.mutate()}>
              <FolderOpen className="h-3.5 w-3.5" /> {t('workspaceSettings.workdirPick')}
            </Button>
          )}
          <Button type="submit" variant="primary" disabled={!workdirChanged || saveWorkdir.isPending}>
            {t('common.save')}
          </Button>
        </form>
        {saveWorkdir.isSuccess && <p className="mt-1 text-xs text-ok">{t('workspaceSettings.saved')}</p>}
        {saveWorkdir.isError && <p className="mt-1 text-xs text-err">{saveWorkdir.error.message}</p>}
        {pickWorkdir.isError && <p className="mt-1 text-xs text-err">{pickWorkdir.error.message}</p>}
      </section>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="text-base font-medium">{t('workspaceSettings.bindings')}</h2>
            <p className="mt-1 text-sm text-muted">
              {t('workspaceSettings.bindingsHint')}
            </p>
          </div>
          <Button variant="secondary" size="sm" onClick={() => setAddOpen(true)}>
            <Plug className="h-3.5 w-3.5" /> {t('addProject.title')}
          </Button>
        </div>
        <div className="mt-3 space-y-2">
          {(connectionsData?.items ?? []).map((connection) => (
            <div key={connection.id} className="rounded-md border border-line2 bg-panel px-3 py-2">
              <div className="flex items-center gap-2 text-sm">
                <span className="font-medium">{connection.name || connection.provider}</span>
                <span className="text-xs uppercase tracking-wide text-muted">{connection.provider}</span>
                <span className="ml-auto text-xs text-muted">
                  {t('workspaceSettings.projectCount', { count: connection.bindings?.length ?? 0 })}
                </span>
              </div>
              {(connection.bindings ?? []).map((binding) => (
                <div key={binding.id}>
                <div className="mt-1 flex items-center gap-2 text-xs text-muted">
                  <span className="min-w-0 flex-1 truncate" title={binding.externalId}>
                    {binding.name || binding.externalId}
                  </span>
                  <button
                    className="text-xs text-accent2 hover:underline"
                    onClick={() => setMappingFor((current) => (current === binding.id ? '' : binding.id))}
                  >
                    {t('stateMap.title')}
                  </button>
                  <Button
                    size="icon-inline"
                    variant="ghost"
                    className="hover:text-err"
                    title={t('workspaceSettings.removeBinding')}
                    aria-label={t('workspaceSettings.removeBinding')}
                    disabled={removeBinding.isPending}
                    onClick={() => removeBinding.mutate(binding.id)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
                {mappingFor === binding.id && <BindingStateMapping binding={binding} />}
                </div>
              ))}
              {(connection.bindings?.length ?? 0) === 0 && (
                <p className="mt-1 text-xs text-dim">{t('workspaceSettings.noBindings')}</p>
              )}
            </div>
          ))}
          {(connectionsData?.items ?? []).length === 0 && (
            <p className="text-xs text-muted">No connections yet.</p>
          )}
        </div>
      </section>
      {workspace && <WorkspaceIsolation key={workspace.id} workspace={workspace} />}
      <WorkspaceGuests workspaceId={id} />
      {/* One person runs a local install; mapping platform users to members only matters for a shared server. */}
      {capabilities?.profile === 'public' && <ExternalIdentitiesPanel workspaceId={id} />}
      <WorkspaceAddProject
        workspaceId={id}
        connections={connectionsData?.items ?? []}
        open={addOpen}
        onOpenChange={setAddOpen}
      />
    </div>
  )
}
