import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ellipsis, GitBranch, MessageSquarePlus, RefreshCw, Send, Upload } from 'lucide-react'
import { api, type AgentSession, type PRState, type SessionComment } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { ChangeStatus } from './direct-changes'
import { DetailHeader, SidePanel } from './side-panel'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from './ui/dropdown-menu'
import { Input } from './ui/input'
import { Textarea } from './ui/textarea'

type DiffRow = { kind: 'hunk' | 'add' | 'del' | 'ctx'; text: string; line: number; side: 'new' | 'old' }
type DiffFile = { path: string; status: string; rows: DiffRow[] }

/** A unified diff, file by file, with the line each row is on. */
function parseDiff(diff: string): DiffFile[] {
  const files: DiffFile[] = []
  let file: DiffFile | undefined
  let oldLine = 0
  let newLine = 0
  for (const text of diff.split('\n')) {
    if (text.startsWith('diff --git ')) {
      file = { path: text.match(/ b\/(.+)$/)?.[1] ?? '', status: 'M', rows: [] }
      files.push(file)
      continue
    }
    if (!file) continue
    if (text.startsWith('new file mode')) file.status = 'A'
    else if (text.startsWith('deleted file mode')) file.status = 'D'
    else if (text.startsWith('+++ b/')) file.path = text.slice(6)
    if (/^(index |new file|deleted file|similarity|rename |old mode|new mode|--- |\+\+\+ )/.test(text)) continue
    const hunk = text.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/)
    if (hunk) {
      oldLine = Number(hunk[1])
      newLine = Number(hunk[2])
      file.rows.push({ kind: 'hunk', text, line: 0, side: 'new' })
    } else if (text.startsWith('+')) {
      file.rows.push({ kind: 'add', text, line: newLine++, side: 'new' })
    } else if (text.startsWith('-')) {
      file.rows.push({ kind: 'del', text, line: oldLine++, side: 'old' })
    } else if (text) {
      file.rows.push({ kind: 'ctx', text, line: newLine, side: 'new' })
      oldLine++
      newLine++
    }
  }
  return files
}

/**
 * What an agent session changed in its worktree, beside the conversation:
 * the diff file by file, comments on its lines to send back to the agent,
 * and committing, pushing and opening a pull request.
 */
export function SessionChanges({ session, onHide }: { session: AgentSession; onHide: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const id = session.id
  const [chosen, choose] = useState('')
  const [shipOpen, setShipOpen] = useState(false)
  const diff = useQuery({ queryKey: ['session-diff', id], queryFn: () => api.sessionDiff(id), refetchInterval: 5000 })
  const git = useQuery({ queryKey: ['session-git', id], queryFn: () => api.sessionGit(id), retry: false })
  const { data: commentsData } = useQuery({ queryKey: ['session-comments', id], queryFn: () => api.sessionComments(id) })
  const comments = commentsData?.items ?? []
  const open = comments.filter((comment) => comment.status === 'open')
  const files = useMemo(() => parseDiff(diff.data?.diff ?? ''), [diff.data?.diff])
  const file = files.find((item) => item.path === chosen)
  const sendComments = useMutation({
    mutationFn: () => api.sendSessionComments(id),
    onSuccess: () => {
      for (const key of ['session-comments', 'session-messages', 'session']) void qc.invalidateQueries({ queryKey: [key, id] })
    },
  })

  const list = diff.isPending ? (
    <p role="status" className="px-3 py-1 text-muted">{t('common.loading')}</p>
  ) : diff.error && !diff.data ? (
    <p role="alert" className="px-3 py-1 text-err">{errorMessage(diff.error)}</p>
  ) : (
    <>
      <WorktreeRow sessionId={id} branch={git.data?.branch} commit={git.data?.lastCommit} />
      {diff.data?.truncated && <p className="px-3 py-1 text-warn">{t('session.diffTruncated')}</p>}
      {files.length === 0 && <p className="px-3 py-1 text-muted">{t('session.noChangesYet')}</p>}
      {files.map(({ path, status }) => {
        const slash = path.lastIndexOf('/') + 1
        const notes = open.filter((comment) => comment.file === path).length
        return (
          <button key={path} type="button" title={path} aria-pressed={chosen === path} onClick={() => choose(path)}
            className={cn('flex w-full items-center gap-2 px-3 py-[3px] text-left hover:bg-panel2', chosen === path && 'bg-panel2 text-fg')}>
            <ChangeStatus status={status} className="w-5" />
            <span className="shrink-0 max-w-full truncate">{path.slice(slash)}</span>
            <span className="min-w-0 flex-1 truncate text-xs text-muted">{path.slice(0, Math.max(0, slash - 1))}</span>
            {notes > 0 && <span className="shrink-0 text-xs text-warn">{notes}</span>}
          </button>
        )
      })}
    </>
  )

  return (
    <>
      <SidePanel
        title={t('directGit.title')}
        subtitle={session.repo || git.data?.branch || ''}
        hideLabel={t('directGit.hide')}
        onRefresh={() => {
          for (const key of ['session-diff', 'session-git', 'session-comments']) void qc.invalidateQueries({ queryKey: [key, id] })
        }}
        onHide={onHide}
        actions={<>
          {open.length > 0 && (
            <Button size="sm" variant="ghost" disabled={sendComments.isPending} onClick={() => sendComments.mutate()}
              title={t('session.sendToAgent')} aria-label={t('session.sendToAgent')}>
              <Send className="h-3.5 w-3.5" /> {open.length}
            </Button>
          )}
          <Button size="sm" variant="ghost" disabled={!git.data} onClick={() => setShipOpen(true)} title={t('session.ship')} aria-label={t('session.ship')}>
            <Upload className="h-3.5 w-3.5" />
          </Button>
        </>}
        list={<>
          {sendComments.error && <p role="alert" className="px-3 py-1 text-err">{errorMessage(sendComments.error)}</p>}
          {list}
        </>}
        detail={file && (
          <>
            <DetailHeader path={file.path} onClose={() => choose('')} />
            <FileDiff key={file.path} sessionId={id} file={file} comments={comments.filter((comment) => comment.file === file.path)} />
          </>
        )}
      />
      <ShipDialog session={session} open={shipOpen} onOpenChange={setShipOpen} />
    </>
  )
}

/** One file's diff; a click on a line starts a comment on it. */
function FileDiff({ sessionId, file, comments }: { sessionId: string; file: DiffFile; comments: SessionComment[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [target, setTarget] = useState<{ line: number; side: string } | null>(null)
  const [body, setBody] = useState('')
  const refresh = () => void qc.invalidateQueries({ queryKey: ['session-comments', sessionId] })
  const create = useMutation({
    mutationFn: () => api.createSessionComment(sessionId, { file: file.path, line: target!.line, side: target!.side, body: body.trim() }),
    onSuccess: () => {
      setTarget(null)
      setBody('')
      refresh()
    },
  })
  return (
    <div className="min-h-0 flex-1 overflow-auto py-1 font-mono text-sm leading-relaxed">
      {file.rows.map((row, index) => {
        const here = (item: { line: number; side: string } | null) => item?.line === row.line && item.side === row.side
        const notes = row.kind === 'hunk' ? [] : comments.filter(here)
        return (
          <div key={index}>
            <div
              onClick={row.kind === 'hunk' ? undefined : () => { setTarget({ line: row.line, side: row.side }); setBody('') }}
              title={row.kind === 'hunk' ? undefined : t('session.comment')}
              className={cn('flex gap-2 px-2',
                row.kind === 'hunk' ? 'bg-panel2 py-0.5 text-muted' : 'cursor-pointer',
                row.kind === 'add' && 'bg-ok/10 text-ok hover:bg-ok/15',
                row.kind === 'del' && 'bg-err/10 text-err hover:bg-err/15',
                row.kind === 'ctx' && 'text-fg/70 hover:bg-panel2/60')}>
              <span className="w-9 shrink-0 select-none text-right text-xs text-muted">{row.line || ''}</span>
              <span className="whitespace-pre-wrap break-all">{row.text || ' '}</span>
            </div>
            {notes.map((comment) => <LineComment key={comment.id} comment={comment} onChange={refresh} />)}
            {here(target) && (
              <div className="ml-12 border-l border-line bg-panel2/50 p-2 font-sans">
                <Textarea autoFocus value={body} onChange={(event) => setBody(event.target.value)} rows={2} className="resize-none"
                  placeholder={`${file.path}:${row.line}`} />
                {create.error && <p className="mt-1 text-xs text-err">{errorMessage(create.error)}</p>}
                <div className="mt-1 flex justify-end gap-1">
                  <Button size="sm" variant="ghost" onClick={() => setTarget(null)}>{t('common.cancel')}</Button>
                  <Button size="sm" variant="primary" disabled={!body.trim() || create.isPending} onClick={() => create.mutate()}>
                    <MessageSquarePlus className="h-3.5 w-3.5" /> {t('session.comment')}
                  </Button>
                </div>
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

function LineComment({ comment, onChange }: { comment: SessionComment; onChange: () => void }) {
  const { t } = useI18n()
  const [draft, setDraft] = useState<string | null>(null)
  const update = useMutation({ mutationFn: (body: string) => api.updateSessionComment(comment.id, body), onSuccess: () => { setDraft(null); onChange() } })
  const resolve = useMutation({ mutationFn: () => api.resolveSessionComment(comment.id), onSuccess: onChange })
  const remove = useMutation({ mutationFn: () => api.deleteSessionComment(comment.id), onSuccess: onChange })
  return (
    <div className="ml-12 border-l border-warn/40 bg-warn/5 px-2 py-1 font-sans text-xs text-fg/80">
      {draft !== null ? (
        <>
          <Textarea autoFocus value={draft} onChange={(event) => setDraft(event.target.value)} rows={2} className="resize-none" />
          <div className="mt-1 flex justify-end gap-1">
            <Button size="sm" variant="ghost" onClick={() => setDraft(null)}>{t('common.cancel')}</Button>
            <Button size="sm" variant="primary" disabled={update.isPending || !draft.trim()} onClick={() => update.mutate(draft.trim())}>{t('common.save')}</Button>
          </div>
        </>
      ) : (
        <div className="flex flex-wrap items-center gap-1">
          <span className="text-xs uppercase text-warn">{comment.status}</span>
          <span className="min-w-0 flex-1 whitespace-pre-wrap">{comment.body}</span>
          {comment.status === 'open' && <Button size="xs" variant="ghost" className="-my-1" onClick={() => resolve.mutate()}>{t('session.resolve')}</Button>}
          <Button size="xs" variant="ghost" className="-my-1" onClick={() => setDraft(comment.body)}>{t('common.edit')}</Button>
          <Button size="xs" variant="ghost" className="-my-1 hover:text-err" onClick={() => remove.mutate()}>{t('common.delete')}</Button>
        </div>
      )}
    </div>
  )
}

/**
 * The worktree the session works in: its branch and where it is, and
 * removing it from the machine once the work is done.
 */
function WorktreeRow({ sessionId, branch, commit }: { sessionId: string; branch?: string; commit?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  // A session's worktree may be named by the session or only by its run; the plane finds either.
  const { data } = useQuery({ queryKey: ['session-worktree', sessionId], queryFn: () => api.sessionWorktree(sessionId), retry: false })
  const done = () => {
    for (const key of ['session-worktree', 'session', 'session-messages']) void qc.invalidateQueries({ queryKey: [key, sessionId] })
  }
  const cleanup = useMutation({ mutationFn: () => api.cleanupSessionWorktree(sessionId), onSuccess: done })
  const archive = useMutation({ mutationFn: () => api.archiveSessionWorktree(sessionId), onSuccess: done })
  const tree = data?.worktree
  if (!tree && !branch) return null
  const archived = tree?.status === 'archived'
  const failure = cleanup.error ?? archive.error
  return (
    <>
      <div className="flex items-center gap-1.5 px-3 py-1 text-muted" title={tree?.path}>
        <GitBranch className="h-3.5 w-3.5 shrink-0" />
        <span className="min-w-0 flex-1 truncate">
          {branch || tree?.branch}{commit ? ` · ${commit.slice(0, 8)}` : ''}
          {tree && tree.status !== 'active' ? ` · ${tree.status}` : ''}
          {data?.cleanup ? ` · cleanup ${data.cleanup.status}` : ''}
        </span>
        {tree && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="icon-xs" variant="ghost" title={t('session.worktreeStatus')} aria-label={t('session.worktreeStatus')}>
                <Ellipsis className="h-3.5 w-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-64">
              <p className="truncate px-2 py-1 font-mono text-xs text-muted" title={tree.path}>{tree.path || t('session.pathPending')}</p>
              <DropdownMenuItem disabled={archived || cleanup.isPending} onSelect={() => cleanup.mutate()}>{t('session.cleanupOnly')}</DropdownMenuItem>
              <DropdownMenuItem disabled={archived || archive.isPending} onSelect={() => archive.mutate()}>{t('session.archiveCleanup')}</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      {failure && <p role="alert" className="px-3 py-1 text-err">{errorMessage(failure)}</p>}
    </>
  )
}

type GitJob = { id: string; action: 'ship' | 'pr' | 'pr_status' }

/** Commit and push the worktree, open a pull request, and tidy the worktree away. */
function ShipDialog({ session, open, onOpenChange }: { session: AgentSession; open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const id = session.id
  const prKey = `tandemesh.session.pr.${id}`
  const [message, setMessage] = useState('')
  const [job, setJob] = useState<GitJob | null>(null)
  const [prUrl, setPrUrl] = useState(() => window.localStorage.getItem(prKey) ?? '')
  const [prSnapshot, setPrSnapshot] = useState<PRState | null>(null)
  // A job that failed is gone once read; what it said stays until the next try.
  const [jobError, setJobError] = useState('')
  const { data: git } = useQuery({ queryKey: ['session-git', id], queryFn: () => api.sessionGit(id), enabled: open, retry: false })
  const { data: jobData } = useQuery({ queryKey: ['git-job', id, job?.id], queryFn: () => api.sessionGitJob(id, job!.id), enabled: Boolean(job), refetchInterval: 2000 })
  const { data: prState } = useQuery({ queryKey: ['session-pr', id, prUrl], queryFn: () => api.sessionPRStatus(id), enabled: open && Boolean(prUrl), retry: false })
  const pr = prSnapshot ?? prState
  const changed = () => {
    void qc.invalidateQueries({ queryKey: ['session-git', id] })
    void qc.invalidateQueries({ queryKey: ['session-diff', id] })
  }
  const keepPR = (url: string) => {
    setPrUrl(url)
    window.localStorage.setItem(prKey, url)
  }
  const ship = useMutation({
    mutationFn: () => api.shipSession(id, message.trim() || session.title || 'session changes'),
    onSuccess: (result) => {
      if ('jobId' in result) return setJob({ id: result.jobId, action: 'ship' })
      // The dialog stays: a pull request is what usually follows a push.
      setMessage('')
      changed()
    },
  })
  const createPR = useMutation({
    mutationFn: () => api.createSessionPR(id),
    onSuccess: (result) => ('jobId' in result ? setJob({ id: result.jobId, action: 'pr' }) : keepPR(result.url)),
  })
  const refreshPR = useMutation({
    mutationFn: () => api.refreshSessionPR(id),
    onSuccess: (result) => ('jobId' in result ? setJob({ id: result.jobId, action: 'pr_status' }) : setPrSnapshot(result)),
  })
  // A job runs on the machine that holds the worktree; its result lands here.
  useEffect(() => {
    if (!job || !jobData || jobData.status === 'pending') return
    setJobError(jobData.status === 'succeeded' ? '' : jobData.error || jobData.status)
    if (jobData.status === 'succeeded') {
      try {
        const result = JSON.parse(jobData.resultJson || '{}') as { url?: string; state?: string; draft?: boolean; title?: string }
        if (result.url) keepPR(result.url)
        if (job.action === 'pr_status' && result.state) {
          setPrSnapshot({ url: result.url ?? prUrl, state: result.state, draft: Boolean(result.draft), title: result.title })
        }
      } catch {
        // The result is the machine's own words; an unreadable one changes nothing here.
      }
      changed()
      if (job.action === 'ship') setMessage('')
    }
    setJob(null)
  }, [job, jobData]) // eslint-disable-line react-hooks/exhaustive-deps
  const failure = ship.error ?? createPR.error ?? refreshPR.error
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title={t('session.shipTitle')} description={git ? `${git.branch} · ${git.changes.length} changed files` : t('session.worktreeStatus')}>
        <div className="flex flex-col gap-3">
          {git && (
            <div className="max-h-40 overflow-y-auto rounded border border-line bg-bg p-2 font-mono text-xs text-muted">
              {git.changes.length === 0 ? t('session.noChanges') : git.changes.map((change) => <div key={change}>{change}</div>)}
            </div>
          )}
          <Input autoFocus value={message} onChange={(event) => setMessage(event.target.value)}
            placeholder={session.title ? `${t('session.commitMessage')} (${session.title})` : t('session.commitMessage')} />
          {failure && <p className="text-xs text-err">{errorMessage(failure)}</p>}
          {job && (
            <p className="text-xs text-muted">
              {t('session.gitJobQueued', { action: job.action === 'ship' ? t('session.commitPush') : 'PR', host: jobData?.machineId ?? t('session.agentHost') })} · {jobData?.status ?? 'pending'}
            </p>
          )}
          {jobError && <p className="text-xs text-err">{jobError}</p>}
          {prUrl && (
            <div className="flex min-w-0 items-center gap-2 text-xs">
              <a href={prUrl} target="_blank" rel="noreferrer" className="min-w-0 truncate underline">{prUrl}</a>
              {pr && <Badge variant="outline" className="shrink-0 uppercase" title={pr.title}>{pr.state}{pr.draft ? ' · draft' : ''}</Badge>}
              <Button size="icon-xs" variant="ghost" onClick={() => refreshPR.mutate()} disabled={refreshPR.isPending || Boolean(job)} title={t('session.refreshPR')} aria-label={t('session.refreshPR')}>
                <RefreshCw className={cn('h-3 w-3', refreshPR.isPending && 'animate-spin')} />
              </Button>
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" disabled={createPR.isPending || !git || Boolean(job)} onClick={() => createPR.mutate()}>{t('session.createPR')}</Button>
            <Button variant="primary" disabled={ship.isPending || !git || Boolean(job)} onClick={() => ship.mutate()}>
              <Upload className="h-3 w-3" /> {t('session.commitPush')}
            </Button>
          </div>
          {git?.commits && git.commits.length > 0 && (
            <details className="text-xs text-muted">
              <summary className="cursor-pointer hover:text-fg">{t('session.history')}</summary>
              <div className="mt-1 max-h-48 overflow-y-auto">
                {git.commits.map((commit) => (
                  <div key={commit.hash} className="flex gap-2 border-b border-line/60 py-1 last:border-0">
                    <span className="font-mono">{commit.hash}</span>
                    <span className="min-w-0 flex-1 truncate text-fg/80">{commit.subject}</span>
                    <span className="shrink-0">{commit.author}</span>
                  </div>
                ))}
              </div>
            </details>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
