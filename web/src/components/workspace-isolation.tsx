import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Workspace } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { Experimental, Risks } from './experimental'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Switch } from './ui/switch'
import { Textarea } from './ui/textarea'

/** The agents a sandbox takes so far. */
const isolable: Record<string, string> = { codex: 'Codex', claude: 'Claude Code' }

const sites = (text: string) => text.split(/[\s,]+/).filter(Boolean)

/** Runs the workspace's agents inside a sandbox, and says where that works. */
export function WorkspaceIsolation({ workspace }: { workspace: Workspace }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const on = Boolean(workspace.isolation)
  const saved = (workspace.isolation?.domains ?? []).join('\n')
  const [asking, setAsking] = useState(false)
  const [text, setText] = useState(saved)
  useEffect(() => setText(saved), [saved])
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: api.machines, enabled: on || asking })
  const save = useMutation({
    mutationFn: (isolation: { enabled: boolean; domains: string[] }) => api.updateWorkspace(workspace.id, { isolation }),
    onSuccess: () => {
      setAsking(false)
      return qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
  const changed = sites(text).join('\n') !== saved

  const machineList = (machines?.items ?? []).map((machine) => ({
    id: machine.id,
    name: machine.name,
    agents: (machine.runtimeDetails ?? [])
      .filter((runtime) => Object.hasOwn(isolable, runtime.id) && runtime.status === 'ready')
      .map((runtime) => ({
        id: runtime.id,
        name: isolable[runtime.id],
        ready: Boolean(runtime.canIsolate),
        state: runtime.canIsolate ? t('isolation.ready') : (runtime.isolationError ?? t('isolation.tooOld')),
      })),
  }))
  const readiness = machineList.length > 0 && (
    <div>
      <p className="text-sm text-muted">{t('isolation.machines')}</p>
      <ul className="mt-1 space-y-1 text-xs">
        {machineList.map((machine) => (
          <li key={machine.id}>
            <span className="font-medium">{machine.name}</span>{' '}
            {machine.agents.length === 0 && <span className="text-muted">{t('isolation.noAgent')}</span>}
            {machine.agents.map((agent) => (
              <span key={agent.id} className="ml-3 block">
                {agent.name}: <span className={agent.ready ? 'text-ok' : 'text-muted'}>{agent.state}</span>
              </span>
            ))}
          </li>
        ))}
      </ul>
    </div>
  )

  return (
    <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 text-base font-medium">{t('isolation.title')} <Experimental /></h2>
          <p className="mt-1 text-sm text-muted">{t('isolation.hint')}</p>
        </div>
        <Switch
          className="mt-1"
          aria-label={t('isolation.title')}
          checked={on}
          disabled={save.isPending}
          onChange={(next) => {
            save.reset()
            if (next) setAsking(true)
            else save.mutate({ enabled: false, domains: [] })
          }}
        />
      </div>
      {on && (
        <div className="mt-3 flex flex-col gap-3">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (changed) save.mutate({ enabled: true, domains: sites(text) })
            }}
          >
            <label className="text-sm text-muted">
              {t('isolation.sites')}
              <Textarea
                className="mt-1 font-mono"
                rows={3}
                disabled={save.isPending}
                value={text}
                placeholder={'registry.npmjs.org\nproxy.golang.org'}
                onChange={(e) => {
                  setText(e.target.value)
                  save.reset()
                }}
              />
            </label>
            <div className="mt-1 flex items-start justify-between gap-3">
              <p className="text-xs text-muted">{t('isolation.sitesHint')}</p>
              <Button type="submit" variant="primary" disabled={!changed || save.isPending}>{t('common.save')}</Button>
            </div>
          </form>
          {readiness}
        </div>
      )}
      {!asking && save.error && <p className="mt-2 text-xs text-err">{errorMessage(save.error)}</p>}
      {asking && (
        <Dialog open onOpenChange={(next) => !next && setAsking(false)}>
          <DialogContent title={t('isolation.turnOn')} description={t('isolation.hint')}>
            <div className="flex flex-col gap-3">
              <Risks text={t('isolation.risks')} />
              {readiness}
              {save.error && <p className="text-xs text-err">{errorMessage(save.error)}</p>}
              <div className="flex justify-end">
                <Button variant="primary" disabled={save.isPending} onClick={() => save.mutate({ enabled: true, domains: [] })}>{t('isolation.turnOn')}</Button>
              </div>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </section>
  )
}
