import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Loader2, X } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, waitForMachineJob, type Machine } from '../lib/api'
import { GUIDE_STATE, GUIDE_SKIPPED } from '../lib/guide'
import { useI18n } from '../lib/i18n'
import { anySignedIn, readyBackends, signedOutRuntimes } from '../lib/runtimes'
import { cn } from '../lib/utils'
import { useWorkspace } from '../lib/workspace'
import { NewAgentDialog } from '../pages/agents'
import { ConnectMachineDialog } from './connect-machine-dialog'
import { CopyButton } from './copy-button'
import { Button } from './ui/button'

type StepID = 'machine' | 'runtime' | 'signin' | 'agent' | 'connect' | 'run'

const SIGN_IN: Record<string, string> = { claude: 'claude auth login', codex: 'codex login' }

const readSkipped = () => new Set((localStorage.getItem(GUIDE_SKIPPED) ?? '').split(',').filter(Boolean))

/**
 * The way to a first run, until there has been one or when asked for again
 * from Settings: each step ticks itself and only the next one offers its
 * action. Steps a first run can do without may be skipped.
 */
export function FirstRunGuide({ onNewTask }: { onNewTask: () => void }) {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const [state, setState] = useState(() => localStorage.getItem(GUIDE_STATE))
  const [skipped, setSkipped] = useState(readSkipped)
  const dismissed = state === '1'
  const { data: runs } = useQuery({
    queryKey: ['runs', 'any'],
    queryFn: () => api.runs('all'),
    enabled: !dismissed,
    refetchInterval: (query) => (query.state.data?.items.length === 0 ? 5000 : false),
  })
  const ran = Boolean(runs?.items.length)
  const fresh = !dismissed && runs !== undefined && (!ran || state === 'open')
  const live = { enabled: fresh, refetchInterval: 5000 }
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: api.machines, ...live })
  const { data: agents } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId), ...live })
  const { data: connections } = useQuery({
    queryKey: ['connections', workspaceId],
    queryFn: () => api.connections(workspaceId),
    ...live,
  })
  if (!fresh || !machines || !agents || !connections) return null

  const ready = readyBackends(machines.items)
  const signedOut = signedOutRuntimes(machines.items)
  const skip = (id: StepID) => {
    const next = new Set(skipped).add(id)
    localStorage.setItem(GUIDE_SKIPPED, [...next].join(','))
    setSkipped(next)
  }

  const steps: { id: StepID; done: boolean; optional?: boolean; action: ReactNode }[] = [
    { id: 'machine', done: machines.items.some((machine) => machine.status === 'online'), action: <ConnectMachineDialog /> },
    {
      id: 'runtime',
      done: ready.length > 0,
      action: (
        <Button asChild size="sm" variant="primary">
          <Link to="/machines/registry">{t('guide.installRuntime')}</Link>
        </Button>
      ),
    },
    // One agent known to be signed in is enough for a first run.
    {
      id: 'signin',
      done: signedOut.length === 0 || anySignedIn(machines.items),
      optional: true,
      action: <SignInCheck signedOut={signedOut} />,
    },
    {
      id: 'agent',
      done: agents.items.some((agent) => !agent.role),
      action: <NewAgentDialog trigger={<Button size="sm" variant="primary">{t('agents.new')}</Button>} />,
    },
    {
      id: 'connect',
      done: connections.items.length > 0,
      optional: true,
      action: (
        <Button asChild size="sm" variant="primary">
          <Link to="/providers">{t('guide.connectAction')}</Link>
        </Button>
      ),
    },
    { id: 'run', done: ran, action: <Button size="sm" variant="primary" onClick={onNewTask}>{t('tasks.newTask')}</Button> },
  ]
  const next = steps.findIndex((step) => !step.done && !skipped.has(step.id))

  return (
    <section aria-label={t('guide.title')} className="rounded-lg border border-line bg-panel/60 px-4 py-3">
      <div className="flex items-center justify-between">
        <h2 className="text-base font-medium">{t('guide.title')}</h2>
        <Button
          size="icon-xs"
          variant="ghost"
          title={t('guide.dismiss')}
          aria-label={t('guide.dismiss')}
          className="-my-0.5"
          onClick={() => {
            localStorage.setItem(GUIDE_STATE, '1')
            setState('1')
          }}
        >
          <X className="h-3.5 w-3.5" />
        </Button>
      </div>
      <ol className="mt-2 flex flex-col gap-1">
        {steps.map((step, index) => (
          <li key={step.id} aria-current={index === next ? 'step' : undefined} className="flex min-h-8 items-center gap-3">
            <span
              className={cn(
                'flex h-5 w-5 shrink-0 items-center justify-center rounded-full border text-xs',
                step.done ? 'border-ok/40 bg-ok/10 text-ok' : index === next ? 'border-accent text-fg' : 'border-line2 text-muted',
              )}
            >
              {step.done ? <Check aria-label={t('guide.done')} className="h-3 w-3" /> : index + 1}
            </span>
            <div className="min-w-0 flex-1">
              <p className={cn('text-base', index === next ? 'text-fg' : 'text-muted')}>{t(`guide.${step.id}`)}</p>
              {index === next && <p className="text-sm text-muted">{t(`guide.${step.id}Hint`)}</p>}
            </div>
            {index === next && step.optional && (
              <Button size="sm" onClick={() => skip(step.id)}>
                {t('guide.skip')}
              </Button>
            )}
            {index === next && step.action}
          </li>
        ))}
      </ol>
    </section>
  )
}

/** The commands that sign the installed agents in, and a button to look again. */
function SignInCheck({ signedOut }: { signedOut: { machine: Machine; id: string }[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const check = useMutation({
    mutationFn: async () => {
      const hosts = new Set(signedOut.map((entry) => entry.machine.id))
      await Promise.all([...hosts].map(async (id) => waitForMachineJob((await api.checkMachineRuntimes(id)).id)))
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ['machines'] }),
  })
  const commands = [...new Set(signedOut.map((entry) => SIGN_IN[entry.id]).filter(Boolean))]
  return (
    <>
      {commands.map((command) => (
        <code key={command} className="flex items-center gap-1.5 rounded bg-panel2 px-1.5 py-0.5 font-mono text-xs">
          {command}
          <CopyButton text={command} />
        </code>
      ))}
      <Button size="sm" variant="primary" disabled={check.isPending} title={check.error?.message} onClick={() => check.mutate()}>
        {check.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
        {t('guide.checkAgain')}
      </Button>
    </>
  )
}
