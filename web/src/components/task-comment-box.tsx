import { useRef, useState, type KeyboardEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type Agent, type Task } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { AgentRuntimeIcon } from './agent-name'
import { cn } from '../lib/utils'
import { Composer } from './composer'
import { SourceName } from './source'
import { Checkbox } from './ui/checkbox'

/** The @-word being typed at the cursor, if any. */
function typedMention(text: string, cursor: number): { start: number; query: string } | null {
  const match = /(^|\s)@([^\s@]*)$/.exec(text.slice(0, cursor))
  return match ? { start: cursor - match[2].length - 1, query: match[2].toLowerCase() } : null
}

/** The first agent the text mentions, longest names first so "@Dev 2" wins over "@Dev". */
function mentionedAgent(text: string, agents: Agent[]): Agent | undefined {
  const hits = agents
    .filter((agent) => text.includes(`@${agent.name}`))
    .sort((a, b) => b.name.length - a.name.length || text.indexOf(`@${a.name}`) - text.indexOf(`@${b.name}`))
  return hits[0]
}

/**
 * The comment box of a task. A comment stays in Tandemesh; mentioning an
 * agent hands it to that agent, and an external task can also post it on its
 * platform.
 */
export function TaskCommentBox({ task, className }: { task: Task; className?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const [body, setBody] = useState('')
  const [toPlatform, setToPlatform] = useState(false)
  const [cursor, setCursor] = useState(0)
  const [highlight, setHighlight] = useState(0)
  const [dismissed, setDismissed] = useState(false)
  const { data: agentsData } = useQuery({
    queryKey: ['agents', task.workspaceId],
    queryFn: () => api.agents(task.workspaceId),
  })
  // Tandemesh's own agents (the assistant) do not take tasks.
  const agents = (agentsData?.items ?? []).filter((agent) => !agent.role)
  const isLocal = task.origin === 'local' || task.provider === 'local'
  const target = mentionedAgent(body, agents)
  const busy = Boolean(target) && task.activeRuns > 0
  const typing = dismissed ? null : typedMention(body, cursor)
  const suggestions = typing
    ? agents.filter((agent) => agent.name.toLowerCase().includes(typing.query)).slice(0, 8)
    : []

  const pick = (agent: Agent) => {
    if (!typing) return
    const next = `${body.slice(0, typing.start)}@${agent.name} ${body.slice(cursor).replace(/^\s+/, '')}`
    const at = typing.start + agent.name.length + 2
    setBody(next)
    setCursor(at)
    requestAnimationFrame(() => {
      inputRef.current?.focus()
      inputRef.current?.setSelectionRange(at, at)
    })
  }
  const completionKeys = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (suggestions.length === 0) return false
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      const step = event.key === 'ArrowDown' ? 1 : -1
      setHighlight((highlight + step + suggestions.length) % suggestions.length)
      return true
    }
    if (event.key === 'Enter' || event.key === 'Tab') {
      pick(suggestions[Math.min(highlight, suggestions.length - 1)])
      return true
    }
    if (event.key === 'Escape') {
      setDismissed(true)
      return true
    }
    return false
  }

  const send = useMutation({
    mutationFn: async () => {
      const platform = !isLocal && toPlatform
      if (target) await api.commentAndStart(task.id, body, platform, target.id)
      else if (platform) await api.addPlatformComment(task.id, body)
      else await api.addTaskComment(task.id, body)
    },
    onSuccess: () => {
      setBody('')
      for (const key of ['task', 'drawer-task', 'task-platform-comments', 'task-activity']) {
        qc.invalidateQueries({ queryKey: [key, task.id] })
      }
    },
  })
  return (
    <div className={className}>
      <Composer
        value={body}
        onChange={(value) => {
          setBody(value)
          setCursor(inputRef.current?.selectionStart ?? value.length)
          setHighlight(0)
          setDismissed(false)
        }}
        inputRef={inputRef}
        onKeyDown={completionKeys}
        onSubmit={() => send.mutate()}
        canSend={Boolean(body.trim()) && !busy}
        sending={send.isPending}
        minRows={1}
        placeholder={t('task.commentPlaceholder')}
        sendTitle={target ? t('task.handTo', { agent: target.name }) : t('task.send')}
        tools={
          <>
            {target && (
              <span
                className={cn(
                  'flex h-7 items-center gap-1 rounded-full border px-2.5 text-xs',
                  busy ? 'border-line2 text-muted' : 'border-accent2/60 bg-accent2/10 text-accent2',
                )}
                title={busy ? t('task.commentAgentBusy') : undefined}
              >
                <AgentRuntimeIcon id={target.id} className="h-3.5 w-3.5" />
                {t('task.handTo', { agent: target.name })}
              </span>
            )}
            {!isLocal && (
              <label className="flex h-7 items-center gap-1.5 px-1.5 text-xs text-muted">
                <Checkbox checked={toPlatform} onChange={setToPlatform} />
                {t('task.alsoPostTo')} <SourceName source={task.provider} />
              </label>
            )}
          </>
        }
        popup={
          suggestions.length > 0 ? (
            <div
              role="listbox"
              className="absolute bottom-full left-0 right-0 z-30 mb-1 max-h-64 overflow-y-auto rounded-md border border-line2 bg-panel py-1 shadow-lg"
            >
              {suggestions.map((agent, index) => (
                <button
                  key={agent.id}
                  type="button"
                  role="option"
                  aria-selected={index === highlight}
                  onMouseDown={(event) => event.preventDefault()}
                  onMouseEnter={() => setHighlight(index)}
                  onClick={() => pick(agent)}
                  className={cn(
                    'flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-sm',
                    index === highlight ? 'bg-panel2 text-fg' : 'text-fg/90',
                  )}
                >
                  <AgentRuntimeIcon id={agent.id} className="h-3.5 w-3.5" />
                  <span className="shrink-0">{agent.name}</span>
                </button>
              ))}
            </div>
          ) : undefined
        }
      />
      {busy && <p className="mt-1 text-sm text-muted">{t('task.commentAgentBusy')}</p>}
      {send.error && <p className="mt-1 text-sm text-err">{String(send.error.message)}</p>}
    </div>
  )
}
