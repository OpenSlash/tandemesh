import { useMemo, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, FileDiff, MessageSquarePlus, Send } from 'lucide-react'
import { api, type DiffAnnotation, type Run } from '../lib/api'
import { formatDate, formatDateTime, useI18n } from '../lib/i18n'
import { AgentName } from './agent-name'
import { Button } from './ui/button'
import { Drawer } from './ui/drawer'
import { Input } from './ui/input'
import { isComposing } from '../lib/utils'

type DiffLine = {
  kind: 'add' | 'del' | 'ctx' | 'hunk'
  text: string
  oldNo?: number
  newNo?: number
}

type DiffFile = {
  path: string
  oldPath?: string
  status: 'modified' | 'added' | 'deleted'
  additions: number
  deletions: number
  lines: DiffLine[]
}

export function parseDiff(raw: string): DiffFile[] {
  const files: DiffFile[] = []
  let current: DiffFile | null = null
  let oldNo = 0
  let newNo = 0
  for (const line of raw.split('\n')) {
    if (line.startsWith('diff --git ')) {
      const m = line.match(/ b\/(.+)$/)
      current = { path: m?.[1] ?? 'unknown', status: 'modified', additions: 0, deletions: 0, lines: [] }
      files.push(current)
      continue
    }
    if (!current) continue
    if (line.startsWith('new file mode')) {
      current.status = 'added'
      continue
    }
    if (line.startsWith('deleted file mode')) {
      current.status = 'deleted'
      continue
    }
    if (line.startsWith('--- ')) {
      const p = line.slice(4).replace(/^a\//, '')
      if (p !== '/dev/null') current.oldPath = p
      continue
    }
    if (line.startsWith('+++ ')) {
      const p = line.slice(4).replace(/^b\//, '')
      if (p !== '/dev/null') current.path = p
      continue
    }
    const hunk = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/)
    if (hunk) {
      oldNo = Number(hunk[1])
      newNo = Number(hunk[2])
      current.lines.push({ kind: 'hunk', text: line })
      continue
    }
    if (line.startsWith('\\ No newline')) continue
    if (line.startsWith('index ') || line.startsWith('similarity ') || line.startsWith('rename ')) continue
    if (line.startsWith('+')) {
      current.lines.push({ kind: 'add', text: line.slice(1), newNo })
      current.additions++
      newNo++
    } else if (line.startsWith('-')) {
      current.lines.push({ kind: 'del', text: line.slice(1), oldNo })
      current.deletions++
      oldNo++
    } else if (line.startsWith(' ')) {
      current.lines.push({ kind: 'ctx', text: line.slice(1), oldNo, newNo })
      oldNo++
      newNo++
    }
  }
  return files.filter((f) => f.lines.length > 0)
}

/** How much a run changed; it opens the changes. Nothing for a run without any. */
export function RunDiffButton({ taskId, run }: { taskId: string; run: Run }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const stat = run.diffStat
  if (!stat) return null
  const size = (
    <>
      {t('diff.files', { count: stat.files })} <span className="text-ok">+{stat.additions}</span> <span className="text-err">−{stat.deletions}</span>
    </>
  )
  return (
    <>
      <Button
        size="xs"
        variant="ghost"
        className="-my-1"
        title={t('diff.view')}
        onClick={() => setOpen(true)}
      >
        <FileDiff className="h-3 w-3" />
        {size}
      </Button>
      <Drawer
        open={open}
        onOpenChange={setOpen}
        className="w-[920px]"
        title={<>{t('diff.title')} · <AgentName id={run.agentId} /></>}
        description={<>{formatDateTime(run.createdAt)} · {size}</>}
      >
        <RunDiff taskId={taskId} run={run} />
      </Drawer>
    </>
  )
}

/**
 * One run's code changes, with review comments on lines. Sending them hands
 * the comments to the agent that made the changes.
 */
function RunDiff({ taskId, run }: { taskId: string; run: Run }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: ['run-diff', run.id],
    queryFn: () => api.runDiff(run.id),
    refetchInterval: run.status === 'running' ? 5000 : false,
  })
  const { data: notesData } = useQuery({
    queryKey: ['task-annotations', taskId],
    queryFn: () => api.listAnnotations(taskId),
    refetchInterval: 5000,
  })
  const files = useMemo(() => parseDiff(data?.diff ?? ''), [data?.diff])
  const annotations = (notesData?.annotations ?? []).filter((a) => a.runId === run.id)
  const [selected, setSelected] = useState<{ file: string; line: number; side: string } | null>(null)
  const [body, setBody] = useState('')

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['task-annotations', taskId] })
    void qc.invalidateQueries({ queryKey: ['run-diff', run.id] })
  }
  const add = useMutation({
    mutationFn: () =>
      api.createAnnotation(taskId, {
        runId: run.id,
        filePath: selected!.file,
        line: selected!.line,
        side: selected!.side,
        body,
      }),
    onSuccess: () => {
      setBody('')
      setSelected(null)
      refresh()
    },
  })
  const send = useMutation({
    mutationFn: () => api.sendAnnotations(taskId, { runId: run.id }),
    onSuccess: () => {
      refresh()
      void qc.invalidateQueries({ queryKey: ['task', taskId] })
      void qc.invalidateQueries({ queryKey: ['drawer-task', taskId] })
    },
  })
  const resolve = useMutation({
    mutationFn: (id: string) => api.resolveAnnotation(id),
    onSuccess: refresh,
  })

  const openCount = annotations.filter((a) => a.status === 'open').length
  const byLine = (file: string, line: number, side: string): DiffAnnotation[] =>
    annotations.filter((a) => a.filePath === file && a.line === line && (a.side || 'new') === side)

  return (
    <div>
      <div className="flex items-center gap-2">
        <span className="text-xs text-muted">{t('diff.hint')}</span>
        <span className="ml-auto text-xs text-muted">{openCount} {t('diff.open')}</span>
        <Button size="sm" variant="ghost" disabled={openCount === 0 || send.isPending} onClick={() => send.mutate()}>
          <Send className="h-3 w-3" /> {t('diff.send')}
        </Button>
      </div>
      {data?.truncated && <p className="mt-1 text-xs text-warn">{t('diff.truncated')}</p>}
      {!data?.diff && <p className="mt-2 text-xs text-dim">{data?.detailsClearedAt ? t('runs.detailsCleared', { date: formatDate(data.detailsClearedAt) }) : t('diff.empty')}</p>}
      <DiffFiles
        files={files}
        onLine={(file, line, side) => { setSelected({ file, line, side }); setBody('') }}
        below={(file, no, side) => (
          <>
            {byLine(file, no, side).map((a) => (
              <div key={a.id} className="flex items-start gap-2 border-l-2 border-accent2/40 bg-panel/70 px-3 py-1 text-xs">
                <span className={a.status === 'open' ? 'text-accent2' : 'text-dim'}>{a.author || 'you'}</span>
                <span className="min-w-0 flex-1 text-muted">{a.body}</span>
                {a.status === 'open' && (
                  <button className="text-muted hover:text-ok" onClick={() => resolve.mutate(a.id)}><Check className="h-3 w-3" /></button>
                )}
              </div>
            ))}
            {selected?.file === file && selected.line === no && selected.side === side && (
              <div className="flex gap-1 border-l-2 border-accent2 bg-panel/80 px-2 py-1.5">
                <Input
                  autoFocus
                  data-own-escape
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder={t('diff.placeholder')}
                  className="h-7 min-w-0 flex-1 font-sans text-sm"
                  onKeyDown={(e) => {
                    if (isComposing(e)) return
                    if (e.key === 'Enter' && body.trim()) add.mutate()
                    if (e.key === 'Escape') setSelected(null)
                  }}
                />
                <Button size="sm" variant="ghost" disabled={!body.trim() || add.isPending} onClick={() => add.mutate()}>{t('common.save')}</Button>
              </div>
            )}
          </>
        )}
      />
      {send.error && <p className="mt-1 text-xs text-err">{String(send.error.message)}</p>}
    </div>
  )
}

/** The changed files, line by line. With onLine a line can be picked; below adds to one. */
export function DiffFiles({ files, onLine, below }: {
  files: DiffFile[]
  onLine?: (file: string, line: number, side: string) => void
  below?: (file: string, line: number, side: string) => ReactNode
}) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({})
  return (
    <div className="mt-2 space-y-2">
      {files.map((file) => (
        <div key={file.path} className="overflow-hidden rounded border border-line2 bg-panel">
          <button
            className="flex w-full items-center gap-2 bg-panel px-2 py-1 text-left text-xs"
            onClick={() => setCollapsed({ ...collapsed, [file.path]: !collapsed[file.path] })}
          >
            <span className="font-mono text-fg">{file.path}</span>
            {file.oldPath && file.oldPath !== file.path && <span className="text-dim">← {file.oldPath}</span>}
            <span className="ml-auto text-ok">+{file.additions}</span>
            <span className="text-err">-{file.deletions}</span>
          </button>
          {!collapsed[file.path] && (
            <div className="max-h-[420px] overflow-auto font-mono text-xs">
              {file.lines.map((line, index) => {
                if (line.kind === 'hunk') {
                  return <div key={index} className="bg-panel/80 px-2 py-0.5 text-xs text-accent2/80">{line.text}</div>
                }
                const side = line.kind === 'del' ? 'old' : 'new'
                const no = line.kind === 'del' ? line.oldNo! : line.newNo!
                return (
                  <div key={index}>
                    <div
                      className={`group flex ${onLine ? 'cursor-pointer' : 'select-text'} ${line.kind === 'add' ? 'bg-ok/10' : line.kind === 'del' ? 'bg-err/10' : ''}`}
                      onClick={onLine && (() => onLine(file.path, no, side))}
                    >
                      <span className="w-10 shrink-0 select-none border-r border-line2 px-1 text-right text-muted">{line.oldNo ?? ''}</span>
                      <span className="w-10 shrink-0 select-none border-r border-line2 px-1 text-right text-muted">{line.newNo ?? ''}</span>
                      <span className="w-4 shrink-0 select-none text-center text-muted">{line.kind === 'add' ? '+' : line.kind === 'del' ? '-' : ''}</span>
                      <span className="whitespace-pre-wrap break-all pr-2 text-fg">{line.text || ' '}</span>
                      {onLine && <MessageSquarePlus className="ml-auto mr-1 hidden h-3 w-3 shrink-0 text-muted group-hover:block" />}
                    </div>
                    {below?.(file.path, no, side)}
                  </div>
                )
              })}
            </div>
          )}
        </div>
      ))}
    </div>
  )
}
