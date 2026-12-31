import { useEffect, useLayoutEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Bot, Check, ChevronDown, ChevronLeft, ChevronRight, Columns2, Copy, FileCode2, FilePenLine, FileText, ExternalLink, FolderSearch, GitBranch, Globe, HelpCircle, Loader2, Paperclip, Pencil, RefreshCw, RotateCcw, Rows2, Search, Share2, ShieldCheck, Slash, Sparkles, Square, Terminal, Upload, Wrench, X } from 'lucide-react'
import { LeadChatActions, PlanDiscussionBanner } from '../components/task-execution-panel'
import { ConversationScroll } from '../components/conversation-scroll'
import { TranscriptBlocks } from '../components/transcript'
import { transcriptEntries, type TranscriptEntry } from '../lib/transcript'
import { Composer } from '../components/composer'
import { sayInSession, takesMessages } from '../lib/run'
import { ChatModel } from '../components/model-select'
import { waitText } from '../lib/wait'
import { errorMessage } from '../lib/errors'
import { allPages, api, type Approval, type SessionComment, type SessionMessage, type SessionShare, type PRState } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n, formatDateTime, formatTime } from '../lib/i18n'
import { Button } from '../components/ui/button'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { Input } from '../components/ui/input'
import { PreviewPanel, type OnPick } from '../components/preview-panel'
import { pickedNote } from '../lib/preview'
import { TerminalPanel } from '../components/terminal-panel'
import { Select } from '../components/ui/select'
import { Textarea } from '../components/ui/textarea'
import { Badge } from '../components/ui/badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../components/ui/dropdown-menu'
import { NavTab, NavTabs } from '../components/ui/nav-tabs'
import { Popover, PopoverContent, PopoverTrigger } from '../components/ui/popover'
import { useAgentName } from '../lib/agent-label'
import { AgentName } from '../components/agent-name'
import { statusLabel } from '../components/status'
import { isComposing, unsent } from '../lib/utils'

const INLINE_IMAGE = /!\[([^\]]*)\]\((data:image\/[^)]+)\)/g

type PaneView = 'chat' | 'diff' | 'preview' | 'terminal'

type PaneLeaf = { type: 'leaf'; id: string; view: PaneView; sessionId?: string }
type PaneSplit = { type: 'split'; id: string; direction: 'row' | 'column'; ratio: number; children: [PaneNode, PaneNode] }
type PaneNode = PaneLeaf | PaneSplit

function newPaneID(prefix: string) {
  return `${prefix}_${Math.random().toString(36).slice(2, 9)}`
}

function paneLeaf(view: PaneView, sessionId?: string): PaneLeaf {
  return { type: 'leaf', id: newPaneID('pane'), view, sessionId }
}

function panePreset(sessionId?: string): PaneNode {
  return {
    type: 'split', id: newPaneID('split'), direction: 'row', ratio: 50,
    children: [paneLeaf('chat', sessionId), paneLeaf('diff', sessionId)],
  }
}

function replacePaneNode(node: PaneNode, id: string, next: PaneNode): PaneNode {
  if (node.id === id) return next
  if (node.type === 'leaf') return node
  return { ...node, children: [replacePaneNode(node.children[0], id, next), replacePaneNode(node.children[1], id, next)] }
}

function removePaneNode(node: PaneNode, id: string): PaneNode | null {
  if (node.type === 'leaf') return node.id === id ? null : node
  const left = removePaneNode(node.children[0], id)
  const right = removePaneNode(node.children[1], id)
  if (left && right) return { ...node, children: [left, right] }
  return left ?? right
}

function updatePaneRatio(node: PaneNode, id: string, ratio: number): PaneNode {
  if (node.type === 'leaf') return node
  if (node.id === id) return { ...node, ratio }
  return { ...node, children: [updatePaneRatio(node.children[0], id, ratio), updatePaneRatio(node.children[1], id, ratio)] }
}

function findPaneNode(node: PaneNode, id: string): PaneNode | null {
  if (node.id === id) return node
  if (node.type === 'leaf') return null
  return findPaneNode(node.children[0], id) ?? findPaneNode(node.children[1], id)
}
const SLASH_COMMANDS = [
  { command: '/diff', description: 'session.cmd.diff' },
  { command: '/chat', description: 'session.cmd.chat' },
  { command: '/terminal', description: 'session.cmd.terminal' },
  { command: '/ship', description: 'session.cmd.ship' },
  { command: '/worktree', description: 'session.cmd.worktree' },
  { command: '/clear', description: 'session.cmd.clear' },
]

function splitInlineImages(text: string) {
  const images: { alt: string; src: string }[] = []
  const cleaned = text.replace(INLINE_IMAGE, (_all, alt: string, src: string) => {
    images.push({ alt, src })
    return ''
  }).trim()
  return { text: cleaned, images }
}

function toolMeta(name: string) {
  const value = name.toLowerCase()
  if (value.includes('bash') || value.includes('shell') || value.includes('exec') || value.includes('terminal')) {
    return { label: 'session.tool.command', Icon: Terminal }
  }
  if (value.includes('edit') || value.includes('write') || value.includes('patch')) {
    return { label: 'session.tool.edit', Icon: FilePenLine }
  }
  if (value.includes('read')) {
    return { label: 'session.tool.read', Icon: FileText }
  }
  if (value.includes('grep') || value.includes('search')) {
    return { label: 'session.tool.search', Icon: Search }
  }
  if (value.includes('glob') || value.includes('list') || value.includes('find')) {
    return { label: 'session.tool.files', Icon: FolderSearch }
  }
  if (value.includes('fetch') || value.includes('http') || value.includes('web')) {
    return { label: 'session.tool.fetch', Icon: Globe }
  }
  return { label: 'session.tool.tool', Icon: Wrench }
}

type DiffRow = {
  kind: 'meta' | 'hunk' | 'add' | 'del' | 'ctx'
  text: string
  file: string
  line: number
  side: 'new' | 'old'
}

function diffFileId(file: string) {
  return `diff-file-${file.replace(/[^a-zA-Z0-9_-]/g, '-')}`
}

function parseDiff(diff: string): DiffRow[] {
  const rows: DiffRow[] = []
  let file = ''
  let oldLine = 0
  let newLine = 0
  for (const text of diff.split('\n')) {
    if (text.startsWith('diff --git ')) {
      const match = text.match(/ b\/(.+)$/)
      file = match?.[1] ?? file
      oldLine = 0
      newLine = 0
      rows.push({ kind: 'meta', text, file, line: 0, side: 'new' })
      continue
    }
    if (text.startsWith('+++ b/')) {
      file = text.slice(6)
      rows.push({ kind: 'meta', text, file, line: 0, side: 'new' })
      continue
    }
    if (text.startsWith('--- ') || text.startsWith('+++ ')) {
      rows.push({ kind: 'meta', text, file, line: 0, side: 'new' })
      continue
    }
    const hunk = text.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/)
    if (hunk) {
      oldLine = Number(hunk[1])
      newLine = Number(hunk[2])
      rows.push({ kind: 'hunk', text, file, line: newLine, side: 'new' })
      continue
    }
    if (text.startsWith('+')) {
      rows.push({ kind: 'add', text, file, line: newLine, side: 'new' })
      newLine++
    } else if (text.startsWith('-')) {
      rows.push({ kind: 'del', text, file, line: oldLine, side: 'old' })
      oldLine++
    } else {
      rows.push({ kind: 'ctx', text, file, line: newLine, side: 'new' })
      oldLine++
      newLine++
    }
  }
  return rows
}

interface TranscriptCache {
  messages: SessionMessage[]
  /** Pages further back; empty at the start of the transcript. */
  before: string
  /** Newest stored message id; the live stream resumes after it. */
  cursor: string
}

function scrollParent(el: HTMLElement | null): HTMLElement | null {
  for (let node = el?.parentElement ?? null; node; node = node.parentElement) {
    const overflow = getComputedStyle(node).overflowY
    if ((overflow === 'auto' || overflow === 'scroll') && node.scrollHeight > node.clientHeight) return node
  }
  return null
}

// lastAgentReply is the agent's latest answer: the streamed message pieces
// after its last tool call or system note.
function lastAgentReply(messages: TranscriptEntry[]): string | undefined {
  const parts: string[] = []
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i]
    const isText = m.role === 'assistant' && (m.kind === 'text' || m.kind.startsWith('message'))
    if (isText) parts.unshift(m.text)
    else if (parts.length > 0 || m.role === 'user') break
  }
  const text = parts.join('').trim()
  return text || undefined
}

const BUSY = ['queued', 'leased', 'preparing', 'running', 'finalizing']

function busy0(status?: string): boolean {
  return BUSY.includes(status ?? '')
}

// useNow is the current time, refreshed every interval ms while interval > 0.
function useNow(interval: number): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!interval) return
    setNow(Date.now())
    const timer = setInterval(() => setNow(Date.now()), interval)
    return () => clearInterval(timer)
  }, [interval])
  return now
}

export default function SessionDetailPage() {
  const { id = '' } = useParams()
  return <SessionDetail id={id} />
}

export function SessionDetail({ id, embedded = false, pane = false, paneView = 'chat' }: { id: string; embedded?: boolean; pane?: boolean; paneView?: PaneView }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [prompt, setPrompt] = useState('')
  const [attachments, setAttachments] = useState<{ name: string; content: string; image?: boolean; dataUrl?: string }[]>([])
  const [questionDrafts, setQuestionDrafts] = useState<Record<string, string>>({})
  const [searchOpen, setSearchOpen] = useState(false)
  const [messageSearch, setMessageSearch] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)
  const [view, setView] = useState<PaneView>('chat')
  const [split, setSplit] = useState(false)
  const [paneTree, setPaneTree] = useState<PaneNode>(() => paneLeaf('chat', id))
  const [newPaneView, setNewPaneView] = useState<PaneView>('diff')
  const [paneReady, setPaneReady] = useState(false)
  const [commentTarget, setCommentTarget] = useState<{ file: string; line: number; side: 'new' | 'old' } | null>(null)
  const [diffFileCursor, setDiffFileCursor] = useState(0)
  const [commentBody, setCommentBody] = useState('')
  const [editingCommentId, setEditingCommentId] = useState<string | null>(null)
  const [commentDraft, setCommentDraft] = useState('')
  const [shipOpen, setShipOpen] = useState(false)
  const [worktreeOpen, setWorktreeOpen] = useState(false)
  const [shareOpen, setShareOpen] = useState(false)
  const [share, setShare] = useState<SessionShare | null>(null)
  const [prSnapshot, setPrSnapshot] = useState<PRState | null>(null)
  const [editingTitle, setEditingTitle] = useState(false)
  const [titleDraft, setTitleDraft] = useState('')
  const [editingMessageId, setEditingMessageId] = useState<string | null>(null)
  const [messageDraft, setMessageDraft] = useState('')
  const [gitJob, setGitJob] = useState<{ id: string; action: 'ship' | 'pr' | 'pr_status' } | null>(null)
  const [commitMessage, setCommitMessage] = useState('')
  const [prUrl, setPrUrl] = useState('')
  useEffect(() => {
    const saved = window.localStorage.getItem(`tandemesh.session.pr.${id}`)
    if (saved) setPrUrl(saved)
  }, [id])
  const { data } = useQuery({
    queryKey: ['session', id],
    queryFn: () => api.session(id),
    refetchInterval: 4000,
  })
  // The transcript cache holds every page loaded so far plus what the live
  // stream added, so returning to a session shows it at once and the stream
  // resumes from `cursor` instead of replaying.
  const messagesKey = useMemo(() => ['session-messages', id], [id])
  const { data: msgData } = useQuery({
    queryKey: messagesKey,
    queryFn: async (): Promise<TranscriptCache> => {
      const page = await api.sessionMessages(id)
      const prev = qc.getQueryData<TranscriptCache>(messagesKey)
      const first = page.messages[0]?.id
      const cursor = page.cursor ?? ''
      // A refetch replaces the newest page; keep older pages already loaded
      // and anything the stream delivered after the page was read.
      const older = prev && first ? prev.messages.filter((m) => m.id && m.id < first) : []
      const newer = prev && cursor ? prev.messages.filter((m) => m.id && m.id > cursor) : []
      return {
        messages: [...older, ...page.messages, ...newer],
        before: older.length > 0 ? prev?.before ?? '' : page.before ?? '',
        cursor: newer.length > 0 ? prev?.cursor ?? cursor : cursor,
      }
    },
    staleTime: Infinity,
    gcTime: 30 * 60 * 1000,
  })
  // A select cannot page, so the split-pane picker reads every session.
  const { data: paneSessionsData } = useQuery({
    queryKey: ['sessions', 'all', 'every'],
    queryFn: () =>
      allPages((cursor) =>
        api.sessions('all', undefined, undefined, undefined, { cursor }).then((page) => ({ items: page.sessions, nextCursor: page.nextCursor })),
      ),
    enabled: split,
  })
  const paneSessions = paneSessionsData ?? []
  const sess = data?.session
  const { workspaceId } = useWorkspace()
  // The session's own workspace names its agent; the one selected in the
  // sidebar may be another.
  const agentsWorkspace = sess?.workspaceId || workspaceId
  const { data: agentsData } = useQuery({
    queryKey: ['agents', agentsWorkspace],
    queryFn: () => api.agents(agentsWorkspace),
  })
  const nameAgent = useAgentName()
  const agentName = nameAgent(sess?.agentId)
  const agent = agentsData?.items.find((item) => item.id === sess?.agentId)
  const agentModel = sess?.model || agent?.model
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const setModel = useMutation({
    mutationFn: (model: string) => api.setSessionModel(id, model),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['session', id] }),
  })
  const { data: skillsData } = useQuery({ queryKey: ['skills', workspaceId], queryFn: () => api.skills(workspaceId) })
  const agentSkills = (skillsData?.items ?? []).filter((skill) => skill.enabled).map((skill) => skill.name)
  const { data: worktree } = useQuery({
    queryKey: ['worktree', sess?.worktreeId],
    queryFn: () => api.worktree(sess!.worktreeId!),
    enabled: Boolean(sess?.worktreeId),
  })
  const { data: diffData } = useQuery({
    queryKey: ['session-diff', id],
    queryFn: () => api.sessionDiff(id),
    enabled: true,
    refetchInterval: view === 'diff' || split ? 5000 : false,
  })
  const { data: commentsData } = useQuery({
    queryKey: ['session-comments', id],
    queryFn: () => api.sessionComments(id),
  })
  const comments = commentsData?.items ?? []
  const openComments = comments.filter((comment) => comment.status === 'open')
  const createComment = useMutation({
    mutationFn: () => api.createSessionComment(id, {
      file: commentTarget!.file,
      line: commentTarget!.line,
      side: commentTarget!.side,
      body: commentBody,
    }),
    onSuccess: () => {
      setCommentTarget(null)
      setCommentBody('')
      void qc.invalidateQueries({ queryKey: ['session-comments', id] })
    },
  })
  const sendComments = useMutation({
    mutationFn: () => api.sendSessionComments(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session-comments', id] })
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const resolveComment = useMutation({
    mutationFn: (commentId: string) => api.resolveSessionComment(commentId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['session-comments', id] }),
  })
  const updateComment = useMutation({
    mutationFn: ({ commentId, body }: { commentId: string; body: string }) => api.updateSessionComment(commentId, body),
    onSuccess: () => {
      setEditingCommentId(null)
      void qc.invalidateQueries({ queryKey: ['session-comments', id] })
    },
  })
  const deleteComment = useMutation({
    mutationFn: (commentId: string) => api.deleteSessionComment(commentId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['session-comments', id] }),
  })
  const { data: questionsData } = useQuery({
    queryKey: ['session-questions', id],
    queryFn: () => api.sessionQuestions(id),
    refetchInterval: 3000,
  })
  const pendingQuestions = questionsData?.items ?? []
  const answerQuestion = useMutation({
    mutationFn: ({ questionId, answer }: { questionId: string; answer: string }) => api.answerQuestion(questionId, answer),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session-questions', id] })
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const diffRows = useMemo(() => parseDiff(diffData?.diff ?? ''), [diffData?.diff])
  const modifiedFiles = useMemo(() => [...new Set(diffRows.map((row) => row.file).filter(Boolean))], [diffRows])
  const goToDiffFile = (index: number) => {
    if (modifiedFiles.length === 0) return
    const next = Math.max(0, Math.min(modifiedFiles.length - 1, index))
    setDiffFileCursor(next)
    setView('diff')
    window.setTimeout(() => document.getElementById(diffFileId(modifiedFiles[next]))?.scrollIntoView({ block: 'start' }), 50)
  }
  const { data: gitStatus, error: gitError } = useQuery({
    queryKey: ['session-git', id],
    queryFn: () => api.sessionGit(id),
    enabled: view === 'diff' || split,
    retry: false,
  })
  const { data: gitJobData } = useQuery({
    queryKey: ['git-job', id, gitJob?.id],
    queryFn: () => api.sessionGitJob(id, gitJob!.id),
    enabled: Boolean(gitJob),
    refetchInterval: 2000,
  })
  const { data: prState } = useQuery({
    queryKey: ['session-pr', id, prUrl],
    queryFn: () => api.sessionPRStatus(id),
    enabled: Boolean(prUrl),
    refetchInterval: 15000,
    retry: false,
  })
  const prInfo = prSnapshot ?? prState
  const { data: worktreeInfo } = useQuery({
    queryKey: ['session-worktree', id],
    queryFn: () => api.sessionWorktree(id),
    enabled: Boolean(sess?.worktreeId),
    retry: false,
  })
  const archiveWorktree = useMutation({
    mutationFn: () => api.archiveSessionWorktree(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session-worktree', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const cleanupWorktree = useMutation({
    mutationFn: () => api.cleanupSessionWorktree(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session-worktree', id] })
    },
  })
  const ship = useMutation({
    mutationFn: () => api.shipSession(id, commitMessage.trim() || sess?.title || 'session changes'),
    onSuccess: (result) => {
      if ('jobId' in result) {
        setGitJob({ id: result.jobId, action: 'ship' })
        return
      }
      // The dialog stays: a pull request is what usually follows a push.
      setCommitMessage('')
      void qc.invalidateQueries({ queryKey: ['session-git', id] })
      void qc.invalidateQueries({ queryKey: ['session-diff', id] })
    },
  })
  const createPR = useMutation({
    mutationFn: () => api.createSessionPR(id),
    onSuccess: (data) => {
      if ('jobId' in data) {
        setGitJob({ id: data.jobId, action: 'pr' })
        return
      }
      setPrUrl(data.url)
      window.localStorage.setItem(`tandemesh.session.pr.${id}`, data.url)
    },
  })
  const refreshPR = useMutation({
    mutationFn: () => api.refreshSessionPR(id),
    onSuccess: (data) => {
      if ('jobId' in data) {
        setGitJob({ id: data.jobId, action: 'pr_status' })
        return
      }
      setPrSnapshot(data)
    },
  })
  useEffect(() => {
    if (!prUrl || !gitStatus?.remote || gitJob) return
    const timer = window.setInterval(() => {
      if (!refreshPR.isPending) refreshPR.mutate()
    }, 60000)
    return () => window.clearInterval(timer)
  }, [prUrl, gitStatus?.remote, gitJob, refreshPR.isPending, refreshPR.mutate])
  useEffect(() => {
    if (!gitJob || !gitJobData || gitJobData.status === 'pending') return
    if (gitJobData.status === 'succeeded') {
      try {
        const result = JSON.parse(gitJobData.resultJson || '{}') as { url?: string; state?: string; draft?: boolean; title?: string }
        if (result.url) {
          setPrUrl(result.url)
          window.localStorage.setItem(`tandemesh.session.pr.${id}`, result.url)
        }
        if (gitJob.action === 'pr_status' && result.state) {
          setPrSnapshot({ url: result.url ?? prUrl, state: result.state, draft: Boolean(result.draft), title: result.title })
        }
      } catch {
        // keep the job result opaque
      }
      void qc.invalidateQueries({ queryKey: ['session-git', id] })
      void qc.invalidateQueries({ queryKey: ['session-diff', id] })
      if (gitJob.action === 'ship') setCommitMessage('')
      setGitJob(null)
    }
  }, [gitJob, gitJobData, id, qc])
  useEffect(() => {
    if (sess) setView(sess.mode === 'terminal' ? 'terminal' : 'chat')
  }, [sess?.id, sess?.mode])
  useEffect(() => {
    const savedSplit = window.localStorage.getItem(`tandemesh.session.split.${id}`) === '1'
    setSplit(savedSplit)
    const raw = window.localStorage.getItem(`tandemesh.session.paneTree.${id}`)
    let restored = false
    if (raw) {
      try {
        const parsed = JSON.parse(raw) as PaneNode
        if (parsed && (parsed.type === 'leaf' || parsed.type === 'split')) {
          setPaneTree(parsed)
          restored = true
        }
      } catch {
        // fall through to the default layout
      }
    }
    if (!restored) setPaneTree(savedSplit ? panePreset(id) : paneLeaf('chat', id))
    setPaneReady(true)
  }, [id])
  useEffect(() => {
    if (!paneReady) return
    window.localStorage.setItem(`tandemesh.session.paneTree.${id}`, JSON.stringify(paneTree))
  }, [paneTree, paneReady, id])
  const { data: approvalsData } = useQuery({
    queryKey: ['approvals', 'all'],
    queryFn: () => api.approvals('all'),
    refetchInterval: 3000,
  })
  const pendingApprovals: Approval[] = (approvalsData?.items ?? []).filter(
    (approval) => sess?.lastRunId && approval.runId === sess.lastRunId,
  )
  const decideApproval = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approved' | 'denied' }) => api.decide(id, decision),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const messages = useMemo(() => transcriptEntries(msgData?.messages ?? []), [msgData?.messages])
  const lastTool = [...messages].reverse().find((message) => message.kind === 'tool')
  // How long the agent has said nothing, so a turn stuck on its model reads
  // as stuck instead of busy.
  const now = useNow(busy0(data?.session?.lastRunStatus) ? 15000 : 0)
  const lastActivity = msgData?.messages[msgData.messages.length - 1]?.ts ?? 0
  // A tool that is still running (tests, a build) is quiet on purpose.
  const lastRunId = messages[messages.length - 1]?.runId
  const toolRunning = messages.some((message) => message.kind === 'tool' && message.runId === lastRunId && !message.result)
  const silentMinutes = lastActivity && !toolRunning ? Math.floor((now - lastActivity) / 60000) : 0
  const displayMessages = messageSearch.trim()
    ? messages.filter((message) => `${message.text}\n${message.result?.output ?? ''}`.toLowerCase().includes(messageSearch.trim().toLowerCase()))
    : messages
  const lastReply = lastAgentReply(messages)
  const transcriptReady = Boolean(msgData)

  useEffect(() => {
    if (!id || !transcriptReady) return
    const after = qc.getQueryData<TranscriptCache>(messagesKey)?.cursor ?? ''
    const source = new EventSource(`/api/v1/sessions/${id}/events?after=${encodeURIComponent(after)}`)
    source.onmessage = (event) => {
      try {
        const message = JSON.parse(event.data) as SessionMessage
        qc.setQueryData<TranscriptCache>(messagesKey, (prev) => {
          if (!prev) return prev
          if (message.id && prev.messages.some((item) => item.id === message.id)) return prev
          return { ...prev, messages: [...prev.messages, message], cursor: message.id || prev.cursor }
        })
      } catch {
        // ignore malformed stream frames
      }
    }
    source.addEventListener('end', () => source.close())
    return () => source.close()
  }, [id, transcriptReady, qc, messagesKey])

  const topRef = useRef<HTMLDivElement>(null)
  const restoreScroll = useRef<{ el: HTMLElement; height: number; top: number } | null>(null)
  const loadOlder = useMutation({
    mutationFn: () => api.sessionMessages(id, msgData?.before),
    onSuccess: (page) => {
      const el = scrollParent(topRef.current)
      restoreScroll.current = el ? { el, height: el.scrollHeight, top: el.scrollTop } : null
      qc.setQueryData<TranscriptCache>(messagesKey, (prev) =>
        prev ? { ...prev, messages: [...page.messages, ...prev.messages], before: page.before ?? '' } : prev,
      )
    },
  })
  // Keep the reader's place when older messages are added above it.
  useLayoutEffect(() => {
    const saved = restoreScroll.current
    if (!saved) return
    restoreScroll.current = null
    saved.el.scrollTop = saved.top + (saved.el.scrollHeight - saved.height)
  }, [messages])
  const hasOlder = Boolean(msgData?.before)
  const pageBack = () => {
    if (hasOlder && !loadOlder.isPending) loadOlder.mutate()
  }
  const sentPrompt = useRef('')
  const send = useMutation({
    mutationFn: (text: string) => sayInSession(id, text, { runId: sess?.lastRunId, status: sess?.lastRunStatus }),
    onSuccess: () => {
      setPrompt((current) => unsent(current, sentPrompt.current))
      setAttachments([])
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const regenerate = useMutation({
    mutationFn: () => api.regenerateSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const editMessage = useMutation({
    mutationFn: async ({ messageId, text }: { messageId: string; text: string }) => {
      await api.editSessionMessage(id, messageId, text)
      return api.createSessionRun(id, { prompt: text, skipUserMessage: true })
    },
    onSuccess: () => {
      setEditingMessageId(null)
      setMessageDraft('')
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
    },
  })
  const slashQuery = prompt.startsWith('/') && !/\s/.test(prompt) ? prompt.slice(1).toLowerCase() : ''
  const slashMatches = slashQuery
    ? SLASH_COMMANDS.filter((item) => item.command.slice(1).startsWith(slashQuery))
    : []
  const runSlash = (command: string) => {
    setPrompt('')
    switch (command) {
      case '/diff':
        setView('diff')
        break
      case '/chat':
        setView('chat')
        break
      case '/terminal':
        setView('terminal')
        break
      case '/ship':
        setShipOpen(true)
        break
      case '/worktree':
        setWorktreeOpen(true)
        break
    }
  }
  const submitPrompt = () => {
    const command = prompt.trim()
    if (SLASH_COMMANDS.some((item) => item.command === command)) {
      runSlash(command)
      return
    }
    if ((!prompt.trim() && attachments.length === 0) || send.isPending) return
    let text = prompt
    for (const attachment of attachments) {
      if (attachment.image && attachment.dataUrl) {
        text += `\n\n![${attachment.name}](${attachment.dataUrl})`
        continue
      }
      text += `\n\nAttached file: ${attachment.name}\n\`\`\`\n${attachment.content}\n\`\`\``
    }
    sentPrompt.current = prompt
    send.mutate(text)
  }
  const addFiles = async (files: FileList | null) => {
    if (!files) return
    const next: { name: string; content: string; image?: boolean; dataUrl?: string }[] = []
    for (const file of Array.from(files)) {
      if (file.type.startsWith('image/')) {
        if (file.size > 2_000_000) continue
        const dataUrl = await new Promise<string>((resolve) => {
          const reader = new FileReader()
          reader.onload = () => resolve(String(reader.result ?? ''))
          reader.readAsDataURL(file)
        })
        if (dataUrl) next.push({ name: file.name, content: '', image: true, dataUrl })
        continue
      }
      if (file.size > 200_000) continue
      next.push({ name: file.name, content: await file.text() })
    }
    if (next.length > 0) setAttachments((current) => [...current, ...next])
  }
  const close = useMutation({
    mutationFn: () => api.closeSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const createShare = useMutation({
    mutationFn: () => api.createSessionShare(id),
    onSuccess: (data) => {
      setShare(data)
      setShareOpen(true)
      void navigator.clipboard.writeText(`${window.location.origin}/shared/${data.token}`)
    },
  })
  const revokeShare = useMutation({
    mutationFn: () => api.revokeSessionShare(id, share?.token ?? ''),
    onSuccess: () => {
      setShare(null)
      setShareOpen(false)
    },
  })
  const rename = useMutation({
    mutationFn: (title: string) => api.renameSession(id, title),
    onSuccess: () => {
      setEditingTitle(false)
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const archive = useMutation({
    mutationFn: () => api.archiveSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const stop = useMutation({
    mutationFn: () => api.stopSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const retry = useMutation({
    mutationFn: () => api.retryRun(sess?.lastRunId ?? ''),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
      void qc.invalidateQueries({ queryKey: ['sessions'] })
    },
  })
  const busy = busy0(sess?.lastRunStatus)
  const waiting = sess?.lastRunStatus === 'waiting_approval'
  const queued = sess?.lastRunStatus === 'queued'
  const lastSent = messages.findLast((message) => message.role === 'user')?.id
  const toggleSplit = () => {
    setSplit((value) => {
      const next = !value
      if (next && paneTree.type === 'leaf') setPaneTree(panePreset(id))
      window.localStorage.setItem(`tandemesh.session.split.${id}`, next ? '1' : '0')
      return next
    })
  }
  const splitPane = (id: string, direction: 'row' | 'column') => {
    const node = findPaneNode(paneTree, id)
    if (!node || node.type !== 'leaf') return
    const next: PaneSplit = {
      type: 'split', id: newPaneID('split'), direction, ratio: 50,
      children: [node, paneLeaf(newPaneView, id)],
    }
    setPaneTree(replacePaneNode(paneTree, id, next))
  }
  const closePane = (id: string) => {
    const next = removePaneNode(paneTree, id)
    if (next) setPaneTree(next)
  }
  const startPaneResize = (event: ReactPointerEvent<HTMLDivElement>, node: PaneSplit) => {
    event.preventDefault()
    const rect = event.currentTarget.parentElement?.getBoundingClientRect()
    if (!rect) return
    const move = (pointer: PointerEvent) => {
      const ratio = node.direction === 'column'
        ? (pointer.clientY - rect.top) / rect.height
        : (pointer.clientX - rect.left) / rect.width
      setPaneTree((tree) => updatePaneRatio(tree, node.id, Math.min(80, Math.max(20, Math.round(ratio * 100)))))
    }
    const stop = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', stop)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', stop)
  }
  const approvalCards = pendingApprovals.map((approval) => (
    <div key={approval.id} className="rounded-xl border border-warn/40 bg-warn/5 p-3">
      <div className="flex items-center gap-2 text-sm text-warn">
        <ShieldCheck className="h-3.5 w-3.5" />
        <span className="font-medium">{approval.tool}</span>
        <span className="text-xs uppercase">{approval.risk}</span>
        <span className="ml-auto text-xs text-muted">{t('session.needsApproval')}</span>
      </div>
      {approval.command && (
        <pre className="mt-1 overflow-x-auto rounded border border-warn/20 bg-bg px-2 py-1.5 font-mono text-xs text-fg/80">
          {approval.command}
        </pre>
      )}
      <div className="mt-2 flex justify-end gap-2">
        <Button
          size="sm"
          variant="secondary"
          disabled={decideApproval.isPending}
          onClick={() => decideApproval.mutate({ id: approval.id, decision: 'denied' })}
        >
          <X className="h-3 w-3" /> {t('approvals.deny')}
        </Button>
        <Button
          size="sm"
          variant="primary"
          disabled={decideApproval.isPending}
          onClick={() => decideApproval.mutate({ id: approval.id, decision: 'approved' })}
        >
          <Check className="h-3 w-3" /> {t('approvals.approve')}
        </Button>
      </div>
    </div>
  ))
  const questionCards = pendingQuestions.map((question) => (
    <div key={question.id} className="rounded-xl border border-line bg-panel/40 p-3">
      <div className="flex items-center gap-2 text-sm text-fg">
        <HelpCircle className="h-3.5 w-3.5 text-muted" />
        <span className="font-medium">{t('session.agentQuestion')}</span>
      </div>
      <p className="mt-1.5 whitespace-pre-wrap text-base text-fg">{question.question}</p>
      {question.expiresAt && <p className="mt-1 text-xs text-muted">{t('session.questionExpires', { when: formatTime(question.expiresAt) })}</p>}
      {question.options && question.options.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {question.options.map((option) => (
            <Button
              key={option}
              size="sm"
              variant="secondary"
              disabled={answerQuestion.isPending}
              onClick={() => answerQuestion.mutate({ questionId: question.id, answer: option })}
            >
              {option}
            </Button>
          ))}
        </div>
      )}
      <div className="mt-2 flex gap-2">
        <Input
          value={questionDrafts[question.id] ?? ''}
          onChange={(event) => setQuestionDrafts((drafts) => ({ ...drafts, [question.id]: event.target.value }))}
          placeholder={t('session.typeAnswer')}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !isComposing(event) && (questionDrafts[question.id] ?? '').trim()) {
              event.preventDefault()
              answerQuestion.mutate({ questionId: question.id, answer: questionDrafts[question.id].trim() })
            }
          }}
        />
        <Button
          size="sm"
          variant="primary"
          disabled={answerQuestion.isPending || !(questionDrafts[question.id] ?? '').trim()}
          onClick={() => answerQuestion.mutate({ questionId: question.id, answer: questionDrafts[question.id].trim() })}
        >
          {t('session.answer')}
        </Button>
      </div>
      {answerQuestion.error && <p className="mt-1 text-xs text-err">{String(answerQuestion.error.message)}</p>}
    </div>
  ))
  const transcript = (
    <div className="mx-auto flex w-full max-w-[860px] flex-col gap-5">
      {searchOpen && (
        <div className="flex items-center gap-2 rounded-md border border-line bg-panel px-2 py-1.5">
          <Search className="h-3.5 w-3.5 text-muted" />
          <Input
            autoFocus
            value={messageSearch}
            onChange={(event) => setMessageSearch(event.target.value)}
            placeholder={t('session.searchConversation')}
            className="h-7 flex-1 border-0 bg-transparent px-0 focus:ring-0"
          />
          <span className="text-xs text-muted">{displayMessages.length}/{messages.length}</span>
          <Button size="icon-xs" variant="ghost" title={t('common.close')} aria-label={t('common.close')} onClick={() => { setSearchOpen(false); setMessageSearch('') }}>
            <X className="h-3.5 w-3.5" />
          </Button>
        </div>
      )}
      {displayMessages.length === 0 && messageSearch && (
        <p className="py-6 text-center text-sm text-muted">No messages match “{messageSearch}”.</p>
      )}
      <div ref={topRef} />
      {hasOlder && (
        <div className="flex justify-center py-1">
          <Button
            size="xs"
            variant="ghost"
            disabled={loadOlder.isPending}
            onClick={() => loadOlder.mutate()}
          >
            {loadOlder.isPending ? <Loader2 className="inline h-3 w-3 animate-spin" /> : t('session.loadOlder')}
          </Button>
        </div>
      )}
      <TranscriptBlocks
        messages={displayMessages}
        agentId={sess?.agentId}
        agentName={agentName || undefined}
        busy={busy}
        editingMessageId={editingMessageId}
        savingEdit={editMessage.isPending}
        onStartEdit={(messageId, text) => {
          setEditingMessageId(messageId)
          setMessageDraft(text)
        }}
        onCancelEdit={() => setEditingMessageId(null)}
        onSaveEdit={(messageId, text) => editMessage.mutate({ messageId, text })}
        regeneratePending={regenerate.isPending}
        onRegenerate={() => regenerate.mutate()}
      />

      {questionCards}
      {approvalCards}

      {busy && (
        <div className="flex gap-3">
          <div className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-line bg-panel2 text-muted">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          </div>
          <div className="text-sm text-muted">
            <span className="font-medium text-fg/80">{queued ? t('session.queued') : t('session.workingStatus')}</span>
            <p className="mt-0.5">
              {queued
                ? sess?.waitingFor ? waitText(t, sess.waitingFor) : t('session.queuedHint')
                : lastTool
                  ? t('session.runningTool', { tool: lastTool.text.split(' ')[0] })
                  : t('session.runningTurn')}
            </p>
            {!queued && silentMinutes >= 3 && (
              <p className="mt-0.5 text-warn">{t('session.silent', { minutes: silentMinutes })}</p>
            )}
          </div>
        </div>
      )}

      {modifiedFiles.length > 0 && !busy && (
        <div className="ml-10 rounded-lg border border-line bg-panel/30 px-3 py-2">
          <div className="flex items-center gap-2 text-xs text-muted">
            <FileCode2 className="h-3 w-3" />
            Modified {modifiedFiles.length} file{modifiedFiles.length === 1 ? '' : 's'}
          </div>
          <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 font-mono text-xs text-fg/70">
            {modifiedFiles.map((file, index) => (
              <button
                key={file}
                onClick={() => goToDiffFile(index)}
                className="text-left hover:underline"
              >
                {file}
              </button>
            ))}
          </div>
        </div>
      )}

      {messages.length === 0 && <p className="text-sm text-muted">{t('session.noMessages')}</p>}
    </div>
  )
  const diffView = (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-line bg-bg">
      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-line px-3 py-1.5">
        <span className="whitespace-nowrap text-xs text-muted">{openComments.length} open review comments</span>
        {modifiedFiles.length > 0 && (
          <div className="flex items-center gap-1">
            <Button size="icon-xs" variant="ghost" onClick={() => goToDiffFile(diffFileCursor - 1)} title={t('session.prevFile')} aria-label={t('session.prevFile')}><ChevronLeft className="h-3.5 w-3.5" /></Button>
            <Select
              size="sm"
              value={modifiedFiles[Math.min(diffFileCursor, modifiedFiles.length - 1)] ?? ''}
              onChange={(chosen) => goToDiffFile(modifiedFiles.indexOf(chosen))}
            >
              {modifiedFiles.map((file) => <option key={file} value={file}>{file}</option>)}
            </Select>
            <Button size="icon-xs" variant="ghost" onClick={() => goToDiffFile(diffFileCursor + 1)} title={t('session.nextFile')} aria-label={t('session.nextFile')}><ChevronRight className="h-3.5 w-3.5" /></Button>
          </div>
        )}
        {gitStatus?.commits && gitStatus.commits.length > 0 && (
          <Popover>
            <PopoverTrigger asChild><Button size="xs" variant="ghost">{t('session.history')}</Button></PopoverTrigger>
            <PopoverContent className="max-h-[60vh] w-[420px] p-2">
              {gitStatus.commits.map((commit) => (
                <div key={commit.hash} className="flex gap-2 border-b border-line/60 py-1 last:border-0">
                  <span className="font-mono text-xs text-muted">{commit.hash}</span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-xs text-fg/80">{commit.subject}</p>
                    <p className="text-xs text-muted">{commit.author} · {commit.at}</p>
                  </div>
                </div>
              ))}
            </PopoverContent>
          </Popover>
        )}
        {sendComments.error && <span className="text-xs text-err">{String(sendComments.error.message)}</span>}
        <div className="ml-auto flex items-center gap-2">
          {gitStatus && (
            <span className="flex items-center gap-1 whitespace-nowrap text-xs text-muted">
              <GitBranch className="h-3 w-3" />
              {gitStatus.branch} · {gitStatus.remote ? 'remote' : gitStatus.clean ? 'clean' : `${gitStatus.changes.length} changed`}
            </span>
          )}
          {prInfo && (
            <Badge variant="outline" className="uppercase" title={prInfo.title}>
              PR {prInfo.state}{prInfo.draft ? ' · draft' : ''}
              <Button size="icon-inline" variant="ghost" onClick={() => refreshPR.mutate()} disabled={refreshPR.isPending} title={t('session.refreshPR')} aria-label={t('session.refreshPR')}>
                <RefreshCw className={`h-2.5 w-2.5 ${refreshPR.isPending ? 'animate-spin' : ''}`} />
              </Button>
            </Badge>
          )}
          {!gitStatus && gitError && <span className="text-xs text-muted">{t('session.gitUnavailable')}</span>}
          <Button
            size="sm"
            variant="secondary"
            disabled={!gitStatus || !sess}
            onClick={() => setShipOpen(true)}
          >
            <Upload className="h-3 w-3" /> {t('session.ship')}
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={openComments.length === 0 || sendComments.isPending}
            onClick={() => sendComments.mutate()}
          >
            {t('session.sendToAgent')}
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        {diffData?.diff ? (
          <div className="font-mono text-sm leading-relaxed">
            {diffRows.map((row, index) => {
              const lineComments = comments.filter(
                (comment) => comment.file === row.file && comment.line === row.line && comment.side === row.side,
              )
              const canComment = row.kind !== 'meta' && row.kind !== 'hunk' && row.file && row.line > 0
              const target = commentTarget
              const editing = target?.file === row.file && target?.line === row.line && target?.side === row.side
              return (
                <div key={index}>
                  <div
                    id={row.kind === 'meta' && row.text.startsWith('diff --git') ? diffFileId(row.file) : undefined}
                    onClick={() => {
                      if (canComment) {
                        setCommentTarget({ file: row.file, line: row.line, side: row.side })
                        setCommentBody('')
                      }
                    }}
                    className={
                      row.kind === 'add'
                        ? 'flex cursor-pointer gap-2 bg-ok/10 px-2 text-ok hover:bg-ok/15'
                        : row.kind === 'del'
                          ? 'flex cursor-pointer gap-2 bg-err/10 px-2 text-err hover:bg-err/15'
                          : row.kind === 'hunk'
                            ? 'flex gap-2 bg-panel2 px-2 py-0.5 text-muted'
                            : row.kind === 'meta'
                              ? 'flex gap-2 px-2 py-0.5 text-dim'
                              : 'flex cursor-pointer gap-2 px-2 text-fg/70 hover:bg-panel2/60'
                    }
                  >
                    <span className="w-9 shrink-0 select-none text-right text-xs text-muted">{row.line || ''}</span>
                    <span className="whitespace-pre-wrap break-all">{row.text || ' '}</span>
                  </div>
                  {lineComments.map((comment) => (
                    <div key={comment.id} className="ml-12 border-l border-warn/40 bg-warn/5 px-2 py-1 text-xs text-fg/80">
                      <span className="mr-1 text-xs uppercase text-warn">{comment.status}</span>
                      {editingCommentId === comment.id ? (
                        <div className="mt-1">
                          <Textarea
                            autoFocus
                            value={commentDraft}
                            onChange={(event) => setCommentDraft(event.target.value)}
                            rows={2}
                            className="resize-none"
                          />
                          <div className="mt-1 flex justify-end gap-1">
                            <Button size="sm" variant="ghost" onClick={() => setEditingCommentId(null)}>{t('common.cancel')}</Button>
                            <Button
                              size="sm"
                              variant="primary"
                              disabled={updateComment.isPending || !commentDraft.trim()}
                              onClick={() => updateComment.mutate({ commentId: comment.id, body: commentDraft.trim() })}
                            >
                              {t('common.save')}
                            </Button>
                          </div>
                        </div>
                      ) : (
                        <>
                          {comment.body}
                          {comment.status === 'open' && (
                            <Button
                              size="xs"
                              variant="ghost"
                              className="-my-1 ml-1"
                              onClick={(event) => {
                                event.stopPropagation()
                                resolveComment.mutate(comment.id)
                              }}
                            >
                              {t('session.resolve')}
                            </Button>
                          )}
                          <Button
                            size="xs"
                            variant="ghost"
                            className="-my-1 ml-1"
                            onClick={(event) => {
                              event.stopPropagation()
                              setEditingCommentId(comment.id)
                              setCommentDraft(comment.body)
                            }}
                          >
                            {t('common.edit')}
                          </Button>
                          <Button
                            size="xs"
                            variant="ghost"
                            className="-my-1 ml-1 hover:text-err"
                            onClick={(event) => {
                              event.stopPropagation()
                              deleteComment.mutate(comment.id)
                            }}
                          >
                            {t('common.delete')}
                          </Button>
                        </>
                      )}
                    </div>
                  ))}
                  {editing && (
                    <div className="ml-12 border-l border-line bg-panel2/50 p-2">
                      <Textarea
                        autoFocus
                        value={commentBody}
                        onChange={(event) => setCommentBody(event.target.value)}
                        rows={2}
                        placeholder={`Comment on ${row.file}:${row.line}`}
                        className="resize-none"
                      />
                      <div className="mt-1 flex justify-end gap-1">
                        <Button size="sm" variant="ghost" onClick={() => setCommentTarget(null)}>{t('common.cancel')}</Button>
                        <Button
                          size="sm"
                          variant="primary"
                          disabled={!commentBody.trim() || createComment.isPending}
                          onClick={() => createComment.mutate()}
                        >
                          {t('session.comment')}
                        </Button>
                      </div>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        ) : (
          <p className="p-4 text-sm text-muted">{t('session.noChangesYet')}</p>
        )}
      </div>
      {diffData?.truncated && <p className="shrink-0 border-t border-line px-3 py-1 text-xs text-warn">{t('session.diffTruncated')}</p>}
    </div>
  )
  const pickToChat: OnPick = (wish, port, element) => {
    const note = pickedNote(wish, port, element)
    setPrompt((value) => (value.trim() ? `${value.trimEnd()}\n\n${note}` : note))
    return true
  }
  const composer = sess && sess.status !== 'closed' ? (
    <form
      className="mx-auto mt-3 flex w-full max-w-[860px] shrink-0 flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        submitPrompt()
      }}
    >
      {attachments.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {attachments.map((attachment, index) => (
            <span key={`${attachment.name}-${index}`} className="flex items-center gap-1 rounded border border-line bg-panel2 px-1.5 py-0.5 text-xs text-muted">
              {attachment.image && attachment.dataUrl && (
                <img src={attachment.dataUrl} alt={attachment.name} className="h-9 w-9 rounded object-cover" />
              )}
              {attachment.name}
              <Button
                size="icon-inline"
                variant="ghost"
                aria-label={`${t('common.remove')} ${attachment.name}`}
                type="button"
                onClick={() => setAttachments((current) => current.filter((_, i) => i !== index))}
              >
                <X className="h-3 w-3" />
              </Button>
            </span>
          ))}
        </div>
      )}
      {slashMatches.length > 0 && (
        <div className="mb-2 overflow-hidden rounded-md border border-line bg-panel">
          {slashMatches.map((item) => (
            <button
              key={item.command}
              type="button"
              onClick={() => runSlash(item.command)}
              className="flex w-full items-center gap-3 px-3 py-1.5 text-left text-sm text-muted hover:bg-panel2 hover:text-fg"
            >
              <Slash className="h-3 w-3 shrink-0" />
              <span className="font-mono text-fg/80">{item.command}</span>
              <span className="truncate">{t(item.description)}</span>
            </button>
          ))}
        </div>
      )}
      <input
        ref={fileRef}
        type="file"
        multiple
        className="hidden"
        onChange={(event) => {
          void addFiles(event.target.files)
          event.target.value = ''
        }}
      />
      {!busy && sess?.waitingFor && <p className="px-1 pb-1.5 text-xs text-warn">{waitText(t, sess.waitingFor)}</p>}
      <Composer
        value={prompt}
        onChange={setPrompt}
        onSubmit={submitPrompt}
        canSend={Boolean(prompt.trim()) || attachments.length > 0}
        sending={send.isPending}
        modEnter
        minRows={3}
        placeholder={t(takesMessages(sess?.lastRunStatus) ? 'session.tellPlaceholder' : 'session.promptPlaceholder')}
        sendTitle={t('session.send')}
        tools={
          <>
            <Button type="button" variant="ghost" size="sm" onClick={() => fileRef.current?.click()} title={t('session.attach')}>
              <Paperclip className="h-3.5 w-3.5" />
            </Button>
            {agentSkills.length > 0 && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button type="button" variant="ghost" size="sm" title={t('session.useSkill')} aria-label={t('session.useSkill')}>
                    <Sparkles className="h-3.5 w-3.5" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent side="top" align="start" className="w-52">
                  {agentSkills.map((skill) => (
                    <DropdownMenuItem key={skill} onSelect={() => setPrompt((value) => `${value}${value ? '\n\n' : ''}Use the ${skill} skill.`)}>
                      <span className="truncate">{skill}</span>
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            <ChatModel
              machines={machinesData?.items ?? []}
              runtime={sess?.backend || agent?.backend || ''}
              machineId={agent?.machineId}
              value={agentModel ?? ''}
              onChange={(model) => setModel.mutate(model)}
              disabled={setModel.isPending}
            />
          </>
        }
      />
      {setModel.error && <p className="px-1 pt-1 text-xs text-err">{errorMessage(setModel.error)}</p>}
    </form>
  ) : null

  if (pane) {
    return (
      <div className="flex h-full min-h-0 min-w-0 flex-col">
        {paneView === 'chat' && (
          <>
            <ConversationScroll key={id} className="p-2" sent={lastSent} onReachTop={pageBack}>{transcript}</ConversationScroll>
            {composer && <div className="border-t border-line p-2">{composer}</div>}
          </>
        )}
        {paneView === 'diff' && <div className="flex min-h-0 flex-1 flex-col p-1">{diffView}</div>}
        {paneView === 'terminal' && sess && <TerminalPanel workspaceId={sess.workspaceId} agentSessionId={sess.id} />}
      </div>
    )
  }

  const renderPane = (node: PaneNode): ReactNode => {
    if (node.type === 'split') {
      return (
        <div className={`flex h-full min-h-0 min-w-0 flex-1 ${node.direction === 'row' ? 'flex-row' : 'flex-col'} gap-1`}>
          <div style={{ flexBasis: `${node.ratio}%`, flexGrow: 0, flexShrink: 0 }} className="flex min-h-0 min-w-0">
            {renderPane(node.children[0])}
          </div>
          <div
            onPointerDown={(event) => startPaneResize(event, node)}
            className={
              node.direction === 'row'
                ? 'w-1 shrink-0 cursor-col-resize rounded bg-line hover:bg-muted/50'
                : 'h-1 shrink-0 cursor-row-resize rounded bg-line hover:bg-muted/50'
            }
          />
          <div className="flex min-h-0 min-w-0 flex-1">{renderPane(node.children[1])}</div>
        </div>
      )
    }
    const leafSessionId = node.sessionId ?? id
    const foreign = leafSessionId !== id
    const leafTitle = paneSessions.find((item) => item.id === leafSessionId)?.title ?? (leafSessionId === id ? sess?.title : leafSessionId)
    return (
      <div
        data-pane-leaf={node.id}
        onDragOver={(event) => event.preventDefault()}
        onDrop={(event) => {
          const dropped = event.dataTransfer.getData('text/tandemesh-session')
          if (!dropped) return
          event.preventDefault()
          setPaneTree((tree) => replacePaneNode(tree, node.id, { ...node, sessionId: dropped }))
        }}
        className="flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-lg border border-line bg-panel/20"
      >
        <div className="flex shrink-0 items-center gap-2 border-b border-line px-2 py-1">
          <Select
            size="sm"
            compact
            className="max-w-[190px]"
            value={leafSessionId}
            onChange={(chosen) => setPaneTree((tree) => replacePaneNode(tree, node.id, { ...node, sessionId: chosen }))}
            ariaLabel={t('session.paneSession')}
            title={leafTitle}
          >
            {!paneSessions.some((item) => item.id === leafSessionId) && <option value={leafSessionId}>{leafTitle}</option>}
            {paneSessions.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}
          </Select>
          <span className="shrink-0 text-xs uppercase tracking-wider text-muted">
            {node.view === 'chat' ? t('session.chatTab') : node.view === 'terminal' ? t('session.terminalTab') : node.view === 'preview' ? t('preview.title') : t('session.diffTab')}
          </span>
          <div className="ml-auto flex items-center gap-1">
            <Button size="icon-xs" variant="ghost" onClick={() => splitPane(node.id, 'row')} title={t('session.splitRight')} aria-label={t('session.splitRight')}><Columns2 className="h-3 w-3" /></Button>
            <Button size="icon-xs" variant="ghost" onClick={() => splitPane(node.id, 'column')} title={t('session.splitDown')} aria-label={t('session.splitDown')}><Rows2 className="h-3 w-3" /></Button>
            {paneTree.type === 'split' && (
              <Button size="icon-xs" variant="ghost" onClick={() => closePane(node.id)} title={t('session.closePane')} aria-label={t('session.closePane')}><X className="h-3 w-3" /></Button>
            )}
          </div>
        </div>
        {foreign ? (
          <SessionDetail id={leafSessionId} pane paneView={node.view} />
        ) : (
          <>
            {node.view === 'chat' && (
              <>
                <ConversationScroll key={id} className="p-2" sent={lastSent} onReachTop={pageBack}>{transcript}</ConversationScroll>
                {composer && <div className="border-t border-line p-2">{composer}</div>}
              </>
            )}
            {node.view === 'diff' && <div className="flex min-h-0 flex-1 flex-col p-1">{diffView}</div>}
            {node.view === 'preview' && <PreviewPanel source="sessions" id={id} onPick={composer ? pickToChat : undefined} />}
            {node.view === 'terminal' && sess && <TerminalPanel workspaceId={sess.workspaceId} agentSessionId={sess.id} />}
          </>
        )}
      </div>
    )
  }
  return (
    <div className="flex h-full min-h-0 flex-col p-4">
      <div className="flex flex-wrap items-center gap-2">
        {!embedded && <Link to="/sessions" className="text-muted hover:text-fg"><ArrowLeft className="h-4 w-4" /></Link>}
        <div className="min-w-0 flex-1">
          {editingTitle ? (
            <Input
              autoFocus
              value={titleDraft}
              onChange={(event) => setTitleDraft(event.target.value)}
              onBlur={() => {
                const next = titleDraft.trim()
                if (next && next !== sess?.title) rename.mutate(next)
                else setEditingTitle(false)
              }}
              onKeyDown={(event) => {
                if (isComposing(event)) return
                if (event.key === 'Enter') {
                  event.preventDefault()
                  const next = titleDraft.trim()
                  if (next) rename.mutate(next)
                }
                if (event.key === 'Escape') setEditingTitle(false)
              }}
              className="h-8 text-lg font-semibold"
            />
          ) : (
            <button
              onClick={() => {
                setTitleDraft(sess?.title ?? '')
                setEditingTitle(true)
              }}
              className="max-w-full text-left"
              title={t('session.rename')}
            >
              <h1 className="truncate text-lg font-semibold tracking-tight">{sess?.title ?? t('page.session')}</h1>
            </button>
          )}
          <p className="truncate text-xs text-muted">
            <AgentName id={sess?.agentId} /> · {sess?.backend || sess?.mode}
            {agentModel ? ` · ${agentModel}` : ''}
            {sess?.reasoning ? ` · ${t('session.reasoning', { level: sess.reasoning })}` : ''}
            {sess?.createdBy && sess.createdBy !== 'system' ? ` · ${sess.createdBy}` : ''} ·{' '}
            {waiting ? t('session.waitingForYou') : busy ? t('session.working') : sess && statusLabel(t, sess.status)}
            {sess?.repo ? ` · ${sess.repo}` : ''}
            {worktree?.branch ? ` · ${worktree.branch}` : ''}
          </p>
        </div>
        <div className="flex w-full flex-wrap items-center gap-2 md:ml-auto md:w-auto">
          {busy && (
          <Button size="sm" variant="secondary" disabled={stop.isPending || !sess?.lastRunId} onClick={() => stop.mutate()}>
            <Square className="h-3 w-3" /> {t('session.stop')}
          </Button>
        )}
        {!busy && (sess?.lastRunStatus === 'failed' || sess?.lastRunStatus === 'cancelled') && (
          <Button size="sm" variant="secondary" disabled={retry.isPending} onClick={() => retry.mutate()}>
            <RotateCcw className="h-3 w-3" /> {t('session.retry')}
          </Button>
        )}
        <Button size="sm" variant="ghost" disabled={createShare.isPending} onClick={() => createShare.mutate()}>
          <Share2 className="h-3 w-3" /> {t('session.share')}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => window.open(`/sessions/${id}?popout=1`, `tandemesh-session-${id}`, 'width=1100,height=800')}
        >
          <ExternalLink className="h-3 w-3" /> {t('session.popout')}
        </Button>
        {sess?.worktreeId && (
          <Button size="sm" variant="ghost" onClick={() => setWorktreeOpen(true)}>
            <GitBranch className="h-3 w-3" /> {t('session.worktree')}
          </Button>
        )}
        {sess && sess.status !== 'closed' && (
          <>
            <Button size="sm" variant="ghost" disabled={archive.isPending} onClick={() => archive.mutate()} title={t('session.archiveTitle')}>
              {t('session.archive')}
            </Button>
            <Button size="sm" variant="ghost" disabled={close.isPending} onClick={() => close.mutate()}>{t('session.close')}</Button>
          </>
        )}
        </div>
      </div>

      {sess?.taskId && <PlanDiscussionBanner taskId={sess.taskId} lastReply={lastReply} />}
      {sess?.groupRunId && <LeadChatActions session={sess} lastReply={lastReply} />}
      <NavTabs className="mt-2">
        {(['chat', 'terminal', 'diff', 'preview'] as const).map((value) => (
          <NavTab key={value} active={view === value} onSelect={() => setView(value)} className="px-2 text-sm">
            {value === 'chat' ? t('session.chatTab') : value === 'terminal' ? t('session.terminalTab') : value === 'preview' ? t('preview.title') : t('session.diffTab')}
          </NavTab>
        ))}
        <Button
          size="icon"
          variant="ghost"
          className="ml-auto"
          aria-pressed={searchOpen}
          onClick={() => {
            setSearchOpen((value) => !value)
            if (searchOpen) setMessageSearch('')
          }}
          title={t('session.searchMessages')}
          aria-label={t('session.searchMessages')}
        >
          <Search className="h-3.5 w-3.5" />
        </Button>
        <Button
          size="sm"
          variant="ghost"
          className="px-2 text-xs font-normal"
          onClick={toggleSplit}
          title={t('session.toggleSplit')}
        >
          {split ? t('session.singlePane') : t('session.splitPane')}
        </Button>
        {split && (
          <>
            <Select
              size="sm"
              value={newPaneView}
              onChange={(chosen) => setNewPaneView(chosen as PaneView)}
              title={t('session.newPaneView')}
            >
              <option value="chat">{t('session.newPaneChat')}</option>
              <option value="diff">{t('session.newPaneDiff')}</option>
              <option value="terminal">{t('session.newPaneTerminal')}</option>
              <option value="preview">{t('preview.title')}</option>
            </Select>
            <Button
              size="sm"
              variant="outline"
              className="px-2 text-xs font-normal"
              onClick={() => setPaneTree(panePreset(id))}
              title={t('session.resetLayout')}
            >
              {t('session.resetLayout')}
            </Button>
          </>
        )}
      </NavTabs>

      {split ? (
        <div className="mt-3 flex min-h-0 flex-1 flex-col">{renderPane(paneTree)}</div>
      ) : (
        <>
          {view === 'diff' && <div className="mt-3 flex min-h-0 flex-1 flex-col">{diffView}</div>}

          {view === 'preview' && <div className="mt-3 flex min-h-0 flex-1 flex-col"><PreviewPanel source="sessions" id={id} onPick={composer ? pickToChat : undefined} /></div>}

          {view === 'terminal' && sess && (
            <div className="mt-3 flex min-h-0 flex-1 flex-col">
              <p className="mb-2 text-xs text-muted">
                {sess.backendSessionId
                  ? t('session.resumeHint')
                  : t('session.noResumeHint')}
              </p>
              <TerminalPanel workspaceId={sess.workspaceId} agentSessionId={sess.id} />
            </div>
          )}

          {view === 'chat' && (
            <ConversationScroll key={id} className="mt-3 pr-1" sent={lastSent} onReachTop={pageBack}>{transcript}</ConversationScroll>
          )}

          {view === 'chat' && composer}
        </>
      )}

      <Dialog open={shipOpen} onOpenChange={setShipOpen}>
        <DialogContent title={t('session.shipTitle')} description={gitStatus ? `${gitStatus.branch} · ${gitStatus.changes.length} changed files` : t('session.worktreeStatus')}>
          <div className="flex flex-col gap-3">
            {gitStatus && (
              <div className="max-h-40 overflow-y-auto rounded border border-line bg-bg p-2 font-mono text-xs text-muted">
                {gitStatus.changes.length === 0 ? t('session.noChanges') : gitStatus.changes.map((change) => <div key={change}>{change}</div>)}
              </div>
            )}
            <Input
              autoFocus
              value={commitMessage}
              onChange={(event) => setCommitMessage(event.target.value)}
              placeholder={sess?.title ? `${t('session.commitMessage')} (${sess.title})` : t('session.commitMessage')}
            />
            {ship.error && <p className="text-xs text-err">{String(ship.error.message)}</p>}
            {createPR.error && <p className="text-xs text-err">{String(createPR.error.message)}</p>}
            {gitJob && (
              <p className="text-xs text-muted">
                {t('session.gitJobQueued', { action: gitJob.action === 'ship' ? t('session.commitPush') : 'PR', host: gitJobData?.machineId ?? t('session.agentHost') })} · {gitJobData?.status ?? 'pending'}
              </p>
            )}
            {gitJobData?.error && <p className="text-xs text-err">{gitJobData.error}</p>}
            {prUrl && (
              <a href={prUrl} target="_blank" rel="noreferrer" className="truncate text-xs underline">
                {prUrl}
              </a>
            )}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" disabled={createPR.isPending || !gitStatus || Boolean(gitJob)} onClick={() => createPR.mutate()}>
                {t('session.createPR')}
              </Button>
              <Button variant="ghost" onClick={() => setShipOpen(false)}>{t('session.cancel')}</Button>
              <Button variant="primary" disabled={ship.isPending || !gitStatus || Boolean(gitJob)} onClick={() => ship.mutate()}>
                <Upload className="h-3 w-3" /> {t('session.commitPush')}
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={worktreeOpen} onOpenChange={setWorktreeOpen}>
        <DialogContent title={t('session.worktreeTitle')} description={worktreeInfo?.worktree?.repo || t('session.worktreeLifecycle')}>
          {worktreeInfo?.worktree ? (
            <div className="flex flex-col gap-3">
              <div className="rounded border border-line bg-bg p-2 font-mono text-xs text-muted">
                <div>{worktreeInfo.worktree.branch}</div>
                <div className="truncate">{worktreeInfo.worktree.path || t('session.pathPending')}</div>
              </div>
              <div className="flex items-center gap-2 text-xs text-muted">
                <span className="uppercase">{worktreeInfo.worktree.status}</span>
                {worktreeInfo.cleanup && <span>· cleanup {worktreeInfo.cleanup.status}</span>}
              </div>
              {cleanupWorktree.error && <p className="text-xs text-err">{String(cleanupWorktree.error.message)}</p>}
              {archiveWorktree.error && <p className="text-xs text-err">{String(archiveWorktree.error.message)}</p>}
              <div className="flex justify-end gap-2">
                <Button
                  variant="secondary"
                  disabled={cleanupWorktree.isPending || worktreeInfo.worktree.status === 'archived'}
                  onClick={() => cleanupWorktree.mutate()}
                >
                  {t('session.cleanupOnly')}
                </Button>
                <Button
                  variant="primary"
                  disabled={archiveWorktree.isPending || worktreeInfo.worktree.status === 'archived'}
                  onClick={() => archiveWorktree.mutate()}
                >
                  {t('session.archiveCleanup')}
                </Button>
              </div>
            </div>
          ) : (
            <p className="text-sm text-muted">{t('session.noWorktree')}</p>
          )}
        </DialogContent>
      </Dialog>

      <Dialog open={shareOpen} onOpenChange={setShareOpen}>
        <DialogContent title={t('session.shareTitle')} description={t('session.shareHint')}>
          {share && (
            <div className="flex flex-col gap-3">
              <Input
                readOnly
                value={`${window.location.origin}/shared/${share.token}`}
                onFocus={(event) => event.target.select()}
              />
              <p className="text-xs text-muted">
                {t('session.expires', { when: share.expiresAt ? formatDateTime(share.expiresAt) : t('session.never') })}
              </p>
              <div className="flex justify-end gap-2">
                <Button
                  variant="secondary"
                  onClick={() => void navigator.clipboard.writeText(`${window.location.origin}/shared/${share.token}`)}
                >
                  {t('session.copyLink')}
                </Button>
                <Button variant="ghost" disabled={revokeShare.isPending} onClick={() => revokeShare.mutate()}>
                  {t('session.revoke')}
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
