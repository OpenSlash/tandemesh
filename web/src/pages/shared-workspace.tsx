import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Eye, FileDiff, Play, ScrollText, Square } from 'lucide-react'
import { Ago } from '../components/ago'
import { sharedError, useSharedWorkspaces } from '../components/shared-workspaces'
import { Markdown } from '../components/markdown'
import { SourceIcon } from '../components/source'
import { StatusBadge, TaskStatusBadge } from '../components/status'
import { DiffFiles, parseDiff } from '../components/task-diff-panel'
import { TranscriptBlocks } from '../components/transcript'
import { Button } from '../components/ui/button'
import { Drawer } from '../components/ui/drawer'
import { Select } from '../components/ui/select'
import { Textarea } from '../components/ui/textarea'
import { sharedApi, type SharedRun } from '../lib/desktop'
import { useI18n } from '../lib/i18n'
import { transcriptEntries } from '../lib/transcript'
import { usePagedList } from '../lib/use-paged'

const REFRESH = 15_000

function ReadOnly() {
  const { t } = useI18n()
  return <span className="inline-flex shrink-0 items-center gap-1 rounded border border-line2 px-1.5 py-0.5 text-xs text-muted"><Eye className="h-3 w-3" /> {t('shared.viewOnly')}</span>
}

function Problem({ error }: { error: unknown }) {
  return <p className="mt-4 rounded-md border border-err/30 bg-err/5 p-3 text-sm text-err">{sharedError(error)}</p>
}

/** The tasks of a workspace on someone else's plane. */
export default function SharedWorkspacePage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const { data: joined } = useSharedWorkspaces()
  const workspace = joined?.items.find((item) => item.id === id)
  const { items, isLoading, error, hasMore, loadingMore, loadMore } = usePagedList(
    ['shared-tasks', id],
    (cursor) => sharedApi.tasks(id, cursor),
    { refetchInterval: REFRESH },
  )
  return (
    <div className="mx-auto max-w-[1000px] px-6 py-5">
      <div className="flex items-center gap-2">
        <h1 className="truncate text-xl font-semibold tracking-tight">{workspace?.workspaceName ?? t('shared.withMe')}</h1>
        {workspace?.role === 'viewer' && <ReadOnly />}
      </div>
      {workspace && <p className="mt-0.5 text-sm text-muted">{t('shared.from', { plane: new URL(workspace.plane).host })}</p>}
      {error && <Problem error={error} />}
      {isLoading && <p className="mt-4 text-sm text-muted">{t('common.loading')}</p>}
      {!isLoading && !error && items.length === 0 && <p className="mt-6 text-sm text-muted">{t('shared.noTasks')}</p>}
      {items.length > 0 && (
        <div className="mt-4 overflow-hidden rounded-lg border border-line">
          {items.map((task) => (
            <Link key={task.id} to={`/guest/${id}/tasks/${task.id}`} className="flex items-center gap-3 border-b border-line/60 px-3 py-2 last:border-0 hover:bg-panel2/60">
              <SourceIcon source={task.provider} className="h-4 w-4 shrink-0" />
              <span className="min-w-0 flex-1 truncate text-base">{task.title}</span>
              {task.activeRuns > 0 && <span className="shrink-0 text-xs text-accent2">{t('status.running')}</span>}
              <TaskStatusBadge status={task.status} />
              <Ago at={task.updatedAt} className="w-20 shrink-0 text-right text-xs text-dim" />
            </Link>
          ))}
        </div>
      )}
      {hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={loadMore} disabled={loadingMore}>{loadingMore ? t('common.loading') : t('common.loadMore')}</Button>
        </div>
      )}
    </div>
  )
}

/** Someone else's text may only load pictures from the web, never call this app's own addresses. */
const webImage = (src: string, alt?: string) =>
  src.startsWith('https://') ? null : <span className="text-xs text-muted">{alt}</span>

export function SharedTaskPage() {
  const { t } = useI18n()
  const { id = '', taskId = '' } = useParams()
  const qc = useQueryClient()
  const { data: joined } = useSharedWorkspaces()
  const role = joined?.items.find((item) => item.id === id)?.role
  const stop = useMutation({
    mutationFn: (run: string) => sharedApi.stop(id, run),
    onSettled: () => qc.invalidateQueries({ queryKey: ['shared-task', id, taskId] }),
  })
  const { data, error, isLoading } = useQuery({
    queryKey: ['shared-task', id, taskId],
    queryFn: () => sharedApi.task(id, taskId),
    refetchInterval: REFRESH,
  })
  const { data: comments } = useQuery({
    queryKey: ['shared-comments', id, taskId],
    queryFn: () => sharedApi.comments(id, taskId),
    refetchInterval: REFRESH,
  })
  const [shown, setShown] = useState<{ run: SharedRun; view: 'transcript' | 'diff' }>()
  const task = data?.task
  return (
    <div className="mx-auto max-w-[1000px] px-6 py-5">
      <Link to={`/guest/${id}`} className="inline-flex items-center gap-1 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('nav.tasks')}
      </Link>
      {isLoading && <p className="mt-4 text-sm text-muted">{t('common.loading')}</p>}
      {error && <Problem error={error} />}
      {task && (
        <>
          <div className="mt-3 flex items-start gap-2">
            <h1 className="min-w-0 select-text text-xl font-semibold tracking-tight">{task.title}</h1>
            <TaskStatusBadge status={task.status} className="mt-1" />
            {role === 'viewer' && <span className="mt-1"><ReadOnly /></span>}
          </div>
          {(task.instanceName || task.author) && <p className="mt-1 text-sm text-muted">{[task.instanceName, task.author].filter(Boolean).join(' · ')}</p>}
          {task.body && <Markdown className="mt-4" image={webImage}>{task.body}</Markdown>}

          <h2 className="mt-6 text-base font-medium">{t('shared.runs')}</h2>
          {role === 'collaborator' && <AskAgent id={id} taskId={taskId} busy={task.activeRuns > 0} />}
          {stop.error && <Problem error={stop.error} />}
          {data.runs.length === 0 && <p className="mt-2 text-sm text-muted">{t('shared.noRuns')}</p>}
          {data.runs.length > 0 && (
            <div className="mt-2 rounded-lg border border-line">
              {data.runs.map((run) => (
                <div key={run.id} className="flex items-center gap-3 border-b border-line/60 px-3 py-2 text-sm last:border-0">
                  <span className="min-w-0 truncate font-medium">{run.agentName || 'Agent'}</span>
                  <Ago at={run.createdAt} className="shrink-0 text-xs text-dim" />
                  {run.mine && <span className="shrink-0 text-xs text-dim">{t('task.startedBy', { who: t('task.commentByYou') })}</span>}
                  <span className="ml-auto flex shrink-0 items-center gap-2">
                    <StatusBadge status={run.status} />
                    {run.mine && !DONE.includes(run.status) && (
                      <Button size="sm" variant="ghost" disabled={stop.isPending} onClick={() => stop.mutate(run.id)}><Square className="h-3.5 w-3.5" /> {t('shared.stop')}</Button>
                    )}
                    <Button size="sm" variant="ghost" onClick={() => setShown({ run, view: 'transcript' })}><ScrollText className="h-3.5 w-3.5" /> {t('shared.transcript')}</Button>
                    <Button size="sm" variant="ghost" onClick={() => setShown({ run, view: 'diff' })}><FileDiff className="h-3.5 w-3.5" /> {t('diff.title')}</Button>
                  </span>
                </div>
              ))}
            </div>
          )}

          {(comments?.items.length ?? 0) > 0 && (
            <>
              <h2 className="mt-6 text-base font-medium">{t('shared.comments')}</h2>
              <div className="mt-2 space-y-2">
                {comments?.items.map((comment) => (
                  <div key={comment.id} className="rounded-lg border border-line px-3 py-2">
                    <p className="text-xs text-muted">{comment.author} · <Ago at={comment.createdAt} /></p>
                    <Markdown className="mt-1 text-sm" image={webImage}>{comment.body}</Markdown>
                  </div>
                ))}
              </div>
            </>
          )}
        </>
      )}
      {shown && (
        <Drawer open onOpenChange={() => setShown(undefined)} className="w-[920px]" title={shown.view === 'diff' ? t('diff.title') : t('shared.transcript')} description={shown.run.agentName}>
          {shown.view === 'diff' ? <SharedDiff id={id} run={shown.run} /> : <SharedTranscript id={id} run={shown.run} />}
        </Drawer>
      )}
    </div>
  )
}

/** Has one of the owner's agents work on the task, in a sandbox on their machine. */
function AskAgent({ id, taskId, busy }: { id: string; taskId: string; busy: boolean }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data, error } = useQuery({ queryKey: ['shared-agents', id], queryFn: () => sharedApi.agents(id) })
  const [chosen, setChosen] = useState('')
  const [prompt, setPrompt] = useState('')
  const agents = data?.items ?? []
  const agentId = agents.some((agent) => agent.id === chosen) ? chosen : (agents[0]?.id ?? '')
  const start = useMutation({
    mutationFn: () => sharedApi.start(id, taskId, { agentId, prompt: prompt.trim() }),
    onSuccess: () => setPrompt(''),
    onSettled: () => qc.invalidateQueries({ queryKey: ['shared-task', id, taskId] }),
  })
  if (error) return <Problem error={error} />
  if (!data) return null
  if (agents.length === 0) return <p className="mt-2 text-sm text-muted">{t('shared.noAgents')}</p>
  return (
    <form
      className="mt-2 rounded-lg border border-line p-3"
      onSubmit={(e) => {
        e.preventDefault()
        start.mutate()
      }}
    >
      <Textarea rows={2} value={prompt} disabled={start.isPending} maxLength={8000} placeholder={t('shared.instructions')} aria-label={t('shared.instructions')} onChange={(e) => setPrompt(e.target.value)} />
      <div className="mt-2 flex items-center gap-2">
        <Select className="w-48" value={agentId} onChange={setChosen}>
          {agents.map((agent) => <option key={agent.id} value={agent.id}>{agent.name}</option>)}
        </Select>
        <span className="min-w-0 flex-1 text-xs text-muted">{t('shared.agentHint')}</span>
        <Button type="submit" size="sm" variant="primary" disabled={busy || start.isPending}><Play className="h-3.5 w-3.5" /> {t('shared.start')}</Button>
      </div>
      {start.error && <p className="mt-2 text-xs text-err">{sharedError(start.error)}</p>}
    </form>
  )
}

const DONE = ['succeeded', 'failed', 'cancelled']
const live = (run: SharedRun) => (DONE.includes(run.status) ? false : 5000)

function SharedTranscript({ id, run }: { id: string; run: SharedRun }) {
  const { t } = useI18n()
  const { data, error } = useQuery({ queryKey: ['shared-transcript', id, run.id], queryFn: () => sharedApi.transcript(id, run.id), refetchInterval: live(run) })
  const entries = useMemo(
    () =>
      transcriptEntries((data?.items ?? []).map((block) => ({
        id: String(block.seq), runId: run.id, role: 'assistant', kind: block.kind, text: block.text, toolCallId: block.toolCallId, ts: block.tsMs,
      }))).filter((entry) => entry.kind !== 'status'),
    [data, run.id],
  )
  if (error) return <Problem error={error} />
  if (!data) return <p className="text-sm text-muted">{t('common.loading')}</p>
  return <TranscriptBlocks messages={entries} empty={t('shared.noTranscript')} agentName={run.agentName} busy={!DONE.includes(run.status)} />
}

function SharedDiff({ id, run }: { id: string; run: SharedRun }) {
  const { t } = useI18n()
  const { data, error } = useQuery({ queryKey: ['shared-diff', id, run.id], queryFn: () => sharedApi.diff(id, run.id), refetchInterval: live(run) })
  const files = useMemo(() => parseDiff(data?.diff ?? ''), [data?.diff])
  if (error) return <Problem error={error} />
  if (!data) return <p className="text-sm text-muted">{t('common.loading')}</p>
  return (
    <>
      {data.truncated && <p className="text-xs text-warn">{t('diff.truncated')}</p>}
      {files.length === 0 ? <p className="text-sm text-muted">{t('diff.empty')}</p> : <DiffFiles files={files} />}
    </>
  )
}
