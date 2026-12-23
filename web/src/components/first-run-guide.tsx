import { useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, X } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { readyBackends } from '../lib/runtimes'
import { cn } from '../lib/utils'
import { useWorkspace } from '../lib/workspace'
import { NewAgentDialog } from '../pages/agents'
import { ConnectMachineDialog } from './connect-machine-dialog'
import { Button } from './ui/button'

const DISMISSED = 'tandemesh.guide.dismissed'

/**
 * The way to a first run, until there has been one: each step ticks itself
 * and only the next one offers its action.
 */
export function FirstRunGuide({ onNewTask }: { onNewTask: () => void }) {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const [dismissed, setDismissed] = useState(() => localStorage.getItem(DISMISSED) === '1')
  const { data: runs } = useQuery({
    queryKey: ['runs', 'any'],
    queryFn: () => api.runs('all'),
    enabled: !dismissed,
    refetchInterval: (query) => (query.state.data?.items.length === 0 ? 5000 : false),
  })
  const fresh = !dismissed && runs?.items.length === 0
  const live = { enabled: fresh, refetchInterval: 5000 }
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: api.machines, ...live })
  const { data: agents } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId), ...live })
  if (!fresh || !machines || !agents) return null

  const steps: { id: 'machine' | 'runtime' | 'agent' | 'run'; done: boolean; action: ReactNode }[] = [
    { id: 'machine', done: machines.items.some((machine) => machine.status === 'online'), action: <ConnectMachineDialog /> },
    {
      id: 'runtime',
      done: readyBackends(machines.items).length > 0,
      action: (
        <Button asChild size="sm" variant="primary">
          <Link to="/machines/registry">{t('guide.installRuntime')}</Link>
        </Button>
      ),
    },
    {
      id: 'agent',
      done: agents.items.some((agent) => !agent.role),
      action: <NewAgentDialog trigger={<Button size="sm" variant="primary">{t('agents.new')}</Button>} />,
    },
    { id: 'run', done: false, action: <Button size="sm" variant="primary" onClick={onNewTask}>{t('tasks.newTask')}</Button> },
  ]
  const next = steps.findIndex((step) => !step.done)

  return (
    <section aria-label={t('guide.title')} className="rounded-lg border border-line bg-panel/60 px-4 py-3">
      <div className="flex items-center justify-between">
        <h2 className="text-[13px] font-medium">{t('guide.title')}</h2>
        <button
          type="button"
          title={t('guide.dismiss')}
          aria-label={t('guide.dismiss')}
          className="text-muted hover:text-fg"
          onClick={() => {
            localStorage.setItem(DISMISSED, '1')
            setDismissed(true)
          }}
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>
      <ol className="mt-2 flex flex-col gap-1">
        {steps.map((step, index) => (
          <li key={step.id} aria-current={index === next ? 'step' : undefined} className="flex min-h-8 items-center gap-3">
            <span
              className={cn(
                'flex h-5 w-5 shrink-0 items-center justify-center rounded-full border text-[11px]',
                step.done ? 'border-ok/40 bg-ok/10 text-ok' : index === next ? 'border-accent text-fg' : 'border-line2 text-muted',
              )}
            >
              {step.done ? <Check aria-label={t('guide.done')} className="h-3 w-3" /> : index + 1}
            </span>
            <div className="min-w-0 flex-1">
              <p className={cn('text-[12.5px]', index === next ? 'text-fg' : 'text-muted')}>{t(`guide.${step.id}`)}</p>
              {index === next && <p className="text-[11.5px] text-muted">{t(`guide.${step.id}Hint`)}</p>}
            </div>
            {index === next && step.action}
          </li>
        ))}
      </ol>
    </section>
  )
}
