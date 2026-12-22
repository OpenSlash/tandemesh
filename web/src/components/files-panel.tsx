import { useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, File, Folder, FolderOpen, Loader2, RefreshCw, X } from 'lucide-react'
import { api, type FileNode } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Markdown } from './markdown'
import { Button } from './ui/button'
import { ResizeHandle } from './ui/resize-handle'

const queryOptions = { retry: false, refetchOnWindowFocus: false, refetchOnReconnect: false } as const

/**
 * A read-only view of a conversation's working folder on its machine:
 * folders open one level at a time and a chosen file previews below.
 */
export function FilesPanel({ conversationId, cwd, onHide }: { conversationId: string; cwd: string; onHide: () => void }) {
  const { t } = useI18n()
  const client = useQueryClient()
  const [open, setOpen] = useState<Set<string>>(() => new Set())
  const [file, setFile] = useState('')
  const treeRef = useRef<HTMLDivElement>(null)
  const [treeWidth, setTreeWidth] = useState(() => Number(localStorage.getItem('direct.filesTree')) || 240)
  const resizeTree = (width: number) => {
    const next = Math.round(Math.max(160, Math.min(width, 520)))
    setTreeWidth(next)
    localStorage.setItem('direct.filesTree', String(next))
  }
  const toggle = (path: string) =>
    setOpen((current) => {
      const next = new Set(current)
      if (!next.delete(path)) next.add(path)
      return next
    })
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-line px-3">
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-medium">{t('files.title')}</div>
          <div className="truncate font-mono text-[10.5px] text-muted" title={cwd}>{cwd}</div>
        </div>
        <Button size="sm" variant="ghost" title={t('files.refresh')} aria-label={t('files.refresh')}
          onClick={() => void client.invalidateQueries({ queryKey: ['conversation-files', conversationId] })}>
          <RefreshCw className="h-3.5 w-3.5" />
        </Button>
        <Button size="sm" variant="ghost" title={t('files.hide')} aria-label={t('files.hide')} onClick={onHide}>
          <X className="h-3.5 w-3.5" />
        </Button>
      </div>
      {/* The tree on the left, the chosen file filling the rest. */}
      <div className="flex min-h-0 flex-1">
        <div ref={treeRef} role="tree" aria-label={t('files.title')} style={file ? { width: treeWidth } : undefined}
          className={cn('min-h-0 overflow-auto py-1 text-[12px]', file ? 'shrink-0' : 'flex-1')}>
          <FolderEntries conversationId={conversationId} path="" depth={0} open={open} toggle={toggle} file={file} select={setFile} />
        </div>
        {file && (
          <>
            <ResizeHandle edge="right" label={t('files.resizeTree')}
              measure={() => treeRef.current?.getBoundingClientRect().width ?? treeWidth} onResize={resizeTree} />
            <FilePreview conversationId={conversationId} path={file} onClose={() => setFile('')} />
          </>
        )}
      </div>
    </div>
  )
}

type TreeProps = {
  conversationId: string
  path: string
  depth: number
  open: Set<string>
  toggle: (path: string) => void
  file: string
  select: (path: string) => void
}

function FolderEntries({ conversationId, path, depth, open, toggle, file, select }: TreeProps) {
  const { t } = useI18n()
  const { data, error, isPending } = useQuery({
    queryKey: ['conversation-files', conversationId, 'dir', path],
    queryFn: () => api.conversationFiles(conversationId, path),
    ...queryOptions,
  })
  const indent = { paddingLeft: 12 + depth * 14 }
  if (isPending) {
    return <div style={indent} className="flex items-center gap-1.5 py-1 text-muted"><Loader2 className="h-3 w-3 animate-spin" />{t('common.loading')}</div>
  }
  if (error) return <div style={indent} role="alert" className="py-1 text-err">{errorMessage(error)}</div>
  if (data.entries.length === 0) return <div style={indent} className="py-1 text-muted">{t('files.empty')}</div>
  return (
    <>
      {data.entries.map((node) => (
        <Entry key={node.path} node={node} {...{ conversationId, depth, open, toggle, file, select }} />
      ))}
      {data.truncated && <div style={indent} className="py-1 text-warn">{t('files.truncated')}</div>}
    </>
  )
}

function Entry({ node, ...props }: Omit<TreeProps, 'path'> & { node: FileNode }) {
  const expanded = node.dir && props.open.has(node.path)
  const chosen = !node.dir && props.file === node.path
  const Icon = node.dir ? (expanded ? FolderOpen : Folder) : File
  const Chevron = expanded ? ChevronDown : ChevronRight
  return (
    <>
      <button
        type="button"
        role="treeitem"
        aria-expanded={node.dir ? expanded : undefined}
        aria-selected={chosen}
        title={node.path}
        style={{ paddingLeft: 8 + props.depth * 14 }}
        onClick={() => (node.dir ? props.toggle(node.path) : props.select(node.path))}
        className={cn('flex w-full items-center gap-1.5 py-[3px] pr-3 text-left hover:bg-panel2', chosen && 'bg-panel2 text-fg')}
      >
        {node.dir ? <Chevron className="h-3 w-3 shrink-0 text-muted" /> : <span className="w-3 shrink-0" />}
        <Icon className={cn('h-3.5 w-3.5 shrink-0', node.dir ? 'text-accent2' : 'text-muted')} />
        <span className="min-w-0 flex-1 truncate">{node.name}</span>
        {!node.dir && <span className="shrink-0 text-[10.5px] text-muted">{formatSize(node.size)}</span>}
      </button>
      {expanded && <FolderEntries {...props} path={node.path} depth={props.depth + 1} />}
    </>
  )
}

// Formats that read better drawn than as source; either view is a click away.
const rendered = (path: string) => {
  const ext = path.slice(path.lastIndexOf('.') + 1).toLowerCase()
  return ext === 'md' || ext === 'markdown' || ext === 'mdx' ? 'markdown' : ext === 'svg' ? 'svg' : ''
}

function FilePreview({ conversationId, path, onClose }: { conversationId: string; path: string; onClose: () => void }) {
  const { t } = useI18n()
  const [source, setSource] = useState(false)
  const { data, error, isPending } = useQuery({
    queryKey: ['conversation-files', conversationId, 'file', path],
    queryFn: () => api.conversationFile(conversationId, path),
    ...queryOptions,
  })
  const kind = data && !data.binary ? rendered(path) : ''
  const body = () => {
    if (isPending) return <p className="p-3 text-[12px] text-muted">{t('common.loading')}</p>
    if (error) return <p role="alert" className="p-3 text-[12px] text-err">{errorMessage(error)}</p>
    if (data.mime) {
      if (!data.data) return <p className="p-3 text-[12px] text-muted">{t('files.imageTooLarge')}</p>
      return (
        <div className="flex min-h-0 flex-1 items-center justify-center overflow-auto bg-panel2/40 p-4">
          <img src={`data:${data.mime};base64,${data.data}`} alt={path} className="max-h-full max-w-full object-contain" />
        </div>
      )
    }
    if (data.binary) return <p className="p-3 text-[12px] text-muted">{t('files.binary')}</p>
    const cut = data.truncated && <p className="border-b border-line px-3 py-1 text-[11px] text-warn">{t('files.cut')}</p>
    if (kind === 'markdown' && !source) {
      return <>{cut}<div className="min-h-0 flex-1 overflow-auto px-5 py-4"><Markdown className="text-[13px]">{data.text}</Markdown></div></>
    }
    if (kind === 'svg' && !source && !data.truncated) {
      // An img never runs the drawing's scripts.
      return (
        <div className="flex min-h-0 flex-1 items-center justify-center overflow-auto bg-panel2/40 p-4">
          <img src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(data.text)}`} alt={path} className="max-h-full max-w-full object-contain" />
        </div>
      )
    }
    return <>{cut}<pre className="min-h-0 flex-1 overflow-auto p-3 font-mono text-[11.5px] leading-[1.5] text-fg">{data.text}</pre></>
  }
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div className="flex shrink-0 items-center gap-2 border-b border-line px-3 py-1 text-[11px]">
        <span className="min-w-0 flex-1 truncate font-mono" title={path}>{path}</span>
        {kind && (
          <div role="group" aria-label={t('files.view')} className="flex shrink-0 rounded-md border border-line p-px">
            {[false, true].map((raw) => (
              <button key={String(raw)} type="button" aria-pressed={source === raw} onClick={() => setSource(raw)}
                className={cn('rounded px-1.5 py-0.5', source === raw ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg')}>
                {t(raw ? 'files.source' : 'files.rendered')}
              </button>
            ))}
          </div>
        )}
        {data && <span className="shrink-0 text-muted">{formatSize(data.size)}</span>}
        <button type="button" className="shrink-0 text-muted hover:text-fg" onClick={onClose} title={t('files.closePreview')} aria-label={t('files.closePreview')}>
          <X className="h-3.5 w-3.5" />
        </button>
      </div>
      {body()}
    </div>
  )
}

function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
