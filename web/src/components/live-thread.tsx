import { createContext, useContext, useMemo, useRef, useState } from 'react'
import { AssistantRuntimeProvider, AuiIf, MessagePrimitive, ThreadPrimitive, useAuiState, useExternalStoreRuntime } from '@assistant-ui/react'
import { ArrowDown, Check, ChevronDown, Loader2, Pencil, RotateCcw, Search, ShieldQuestion, TerminalSquare, X } from 'lucide-react'
import { readActivity } from '../lib/directActivity'
import { useI18n } from '../lib/i18n'
import { toThreadMessage, toTurns, type Turn } from '../lib/live-turns'
import { readPlan } from '../lib/transcript'
import { splitFailure } from '../lib/failure'
import { cn } from '../lib/utils'
import { ReasoningContent, ReasoningRoot, ReasoningText, ReasoningTrigger } from './assistant-ui/elements/reasoning'
import { ToolGroupContent, ToolGroupRoot, ToolGroupTrigger } from './assistant-ui/elements/tool-group.aui'
import { ConversationMarkdown } from './conversation-markdown'
import { CopyButton } from './copy-button'
import { PlanSteps } from './direct-activity'
import { RunFailure } from './run-failure'
import type { ChatMessage } from './live-session-chat'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Textarea } from './ui/textarea'

// From this many tool calls in a row on, they fold into one line.
const FOLD = 3
const QUIET = 'opacity-0 transition-opacity focus-visible:opacity-100 group-hover:opacity-100'
const groupTools = (part: { type: string; toolName?: string }) => (part.type === 'tool-call' && part.toolName !== 'permission' ? (['group-tool'] as const) : null)

/**
 * What a conversation lets a person do to it, beyond reading it. Each is
 * optional: a conversation offers only what its source can do.
 */
type ThreadActions = {
  /** Changes a sent message, named by its stored key, and has the agent answer it again. The editor stays open until it is done. */
  onEdit?: (key: string, text: string) => Promise<unknown>
  editing?: boolean
  /** Has the agent answer the last message again. */
  onRegenerate?: () => void
  regenerating?: boolean
}

const Actions = createContext<ThreadActions & { busy: boolean }>({ busy: false })

/** A conversation, shown with assistant-ui. Its source, state and sending stay with the caller. */
export function LiveThread({ messages: all, busy, empty, approval, onApproval, older, search, ...actions }: ThreadActions & {
  messages: ChatMessage[]
  busy: boolean
  empty: string
  /** The request that waits for this client's answer. */
  approval?: string
  onApproval?: (approved: boolean) => void
  /** Earlier messages not loaded yet. */
  older?: { load: () => void; loading: boolean }
  /** Shows a search bar that narrows the thread to the messages that match; onClose puts it away. */
  search?: { onClose: () => void }
}) {
  const { t } = useI18n()
  const [query, setQuery] = useState('')
  const wanted = search ? query.trim().toLowerCase() : ''
  const messages = useMemo(
    () => (wanted ? all.filter((message) => `${message.text}\n${message.result?.output ?? ''}`.toLowerCase().includes(wanted)) : all),
    [all, wanted],
  )
  const before = useRef<Turn[]>([])
  const turns = useMemo(() => (before.current = toTurns(messages, busy, approval, before.current)), [messages, busy, approval])
  const runtime = useExternalStoreRuntime<Turn>({
    messages: turns,
    isRunning: busy,
    convertMessage: toThreadMessage,
    // The composer below is the session's own: it keeps text until the plane confirms it.
    onNew: async () => {},
    onRespondToToolApproval: (answer) => onApproval?.('approved' in answer && answer.approved),
  })
  const shared = useMemo(() => ({ ...actions, busy }), [actions.onEdit, actions.editing, actions.onRegenerate, actions.regenerating, busy]) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <AssistantRuntimeProvider runtime={runtime}>
     <Actions.Provider value={shared}>
      <ThreadPrimitive.Root className="relative flex min-h-0 flex-1 flex-col">
        {search && (
          <div className="flex shrink-0 items-center gap-2 border-b border-line px-3 py-1">
            <Search className="h-3.5 w-3.5 shrink-0 text-muted" />
            <Input autoFocus value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('thread.searchPlaceholder')}
              aria-label={t('thread.search')} className="h-7 flex-1 border-0 bg-transparent px-0 focus:ring-0"
              onKeyDown={(event) => {
                if (event.key === 'Escape') search.onClose()
              }} />
            {wanted && <span className="shrink-0 text-xs text-muted">{messages.length}/{all.length}</span>}
            <Button size="icon-xs" variant="ghost" title={t('common.close')} aria-label={t('common.close')} onClick={search.onClose}>
              <X className="h-3.5 w-3.5" />
            </Button>
          </div>
        )}
        <ThreadPrimitive.Viewport className="min-h-0 flex-1 overflow-y-auto p-4">
          <div className="mx-auto flex w-full max-w-3xl flex-col gap-5">
            {older && !wanted && (
              <div className="flex justify-center">
                <Button size="xs" variant="ghost" disabled={older.loading} onClick={older.load}>
                  {older.loading ? <Loader2 className="h-3 w-3 animate-spin" /> : t('session.loadOlder')}
                </Button>
              </div>
            )}
            <AuiIf condition={(s) => s.thread.isEmpty}>
              <p className="py-6 text-center text-sm text-muted">{wanted ? t('thread.noMatch', { query: query.trim() }) : empty}</p>
            </AuiIf>
            <ThreadPrimitive.Messages>{({ message }) => (message.role === 'user' ? <UserMessage /> : <AgentMessage />)}</ThreadPrimitive.Messages>
          </div>
        </ThreadPrimitive.Viewport>
        {/* A request waits in the thread, so say so while it is out of view. */}
        <ThreadPrimitive.ScrollToBottom className={cn('absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1.5 rounded-full border border-line2 bg-panel2 px-3 py-1 text-xs text-fg shadow-lg hover:bg-panel disabled:hidden', approval && 'border-warn text-warn')}>
          <ArrowDown className="h-3 w-3" /> {t(approval ? 'live.permissionRequest' : 'session.jumpToLatest')}
        </ThreadPrimitive.ScrollToBottom>
      </ThreadPrimitive.Root>
     </Actions.Provider>
    </AssistantRuntimeProvider>
  )
}

const useReply = () => useAuiState((s) => s.message.parts.flatMap((part) => (part.type === 'text' ? [part.text] : [])).join('\n\n'))

function UserMessage() {
  const { t } = useI18n()
  const text = useReply()
  const command = useAuiState((s) => Boolean(s.message.metadata.custom?.command))
  const key = useAuiState((s) => s.message.metadata.custom?.key as string | undefined)
  const { onEdit, editing, busy } = useContext(Actions)
  const [draft, setDraft] = useState<string | null>(null)
  if (draft !== null && onEdit && key) {
    return (
      <MessagePrimitive.Root className="flex justify-end">
        <div className="w-full max-w-[78%] rounded-2xl border border-line bg-panel2 p-2">
          <Textarea autoFocus value={draft} onChange={(event) => setDraft(event.target.value)} rows={3} className="resize-none" />
          <div className="mt-1 flex justify-end gap-1">
            <Button size="sm" variant="ghost" onClick={() => setDraft(null)}>{t('common.cancel')}</Button>
            <Button size="sm" variant="primary" disabled={editing || !draft.trim()} onClick={() => void onEdit(key, draft.trim()).then(() => setDraft(null), () => undefined)}>
              {t('common.save')}
            </Button>
          </div>
        </div>
      </MessagePrimitive.Root>
    )
  }
  return (
    <MessagePrimitive.Root className="group flex items-center justify-end gap-1">
      {onEdit && key && !busy && (
        <Button size="icon-xs" variant="ghost" className={QUIET} onClick={() => setDraft(text)} title={t('session.editMessage')} aria-label={t('session.editMessage')}>
          <Pencil className="h-3.5 w-3.5" />
        </Button>
      )}
      <CopyButton text={text} title={t('session.copyMessage')} className={QUIET} />
      <div className={cn('max-w-[78%] whitespace-pre-wrap break-words rounded-2xl bg-panel2 px-4 py-2.5 text-base leading-relaxed text-fg select-text', command && 'font-mono text-sm')}>{text}</div>
    </MessagePrimitive.Root>
  )
}

function AgentMessage() {
  const { t } = useI18n()
  const reply = useReply()
  const running = useAuiState((s) => s.message.status?.type === 'running')
  const last = useAuiState((s) => s.message.isLast)
  const { onRegenerate, regenerating, busy } = useContext(Actions)
  return (
    <MessagePrimitive.Root className="group flex flex-col gap-2">
      <MessagePrimitive.GroupedParts groupBy={groupTools}>
        {({ part, children }) => {
          switch (part.type) {
            case 'group-tool':
              if (part.indices.length < FOLD) return <div className="flex flex-col gap-1">{children}</div>
              return (
                <ToolGroupRoot className="border-line py-2">
                  <ToolGroupTrigger count={part.indices.length} active={part.status.type === 'running'} label={<StepsLabel indices={part.indices} />} className="text-muted hover:text-fg" />
                  <ToolGroupContent className="[&>div]:border-line">{children}</ToolGroupContent>
                </ToolGroupRoot>
              )
            case 'text':
              return <ConversationMarkdown text={part.text} streaming={part.status.type === 'running'} />
            case 'reasoning':
              return (
                <ReasoningRoot variant="ghost" className="mb-0" streaming={part.status.type === 'running'}>
                  <ReasoningTrigger active={part.status.type === 'running'} label={t('session.thought')} />
                  <ReasoningContent><ReasoningText className="whitespace-pre-wrap">{part.text}</ReasoningText></ReasoningContent>
                </ReasoningRoot>
              )
            case 'tool-call': {
              if (!part.approval) return <ToolRow kind={part.toolName} text={part.argsText} result={part.result as ChatMessage['result'] | ''} />
              return (
                <div className="flex flex-col gap-3 rounded-lg border border-warn/40 bg-warn/5 px-4 py-3">
                  <div className="flex items-start gap-2 text-base">
                    <ShieldQuestion className="mt-0.5 h-4 w-4 shrink-0 text-warn" />
                    <span className="min-w-0 break-words">{part.argsText || t('live.permissionPrompt')}</span>
                  </div>
                  <div className="flex gap-2">
                    <Button size="sm" variant="primary" onClick={() => void part.respondToApproval({ approved: true })}>{t('live.approve')}</Button>
                    <Button size="sm" onClick={() => void part.respondToApproval({ approved: false })}>{t('live.deny')}</Button>
                  </div>
                </div>
              )
            }
            case 'data':
              return <Note entry={part.data as ChatMessage} />
            case 'indicator':
              return <Loader2 className="h-4 w-4 animate-spin text-muted" />
            default:
              return <></>
          }
        }}
      </MessagePrimitive.GroupedParts>
      {!running && (reply || (last && onRegenerate)) && (
        <div className="flex items-center gap-1 self-start">
          {reply && <CopyButton text={reply} title={t('session.copyMessage')} className={QUIET} />}
          {last && onRegenerate && !busy && (
            <Button size="icon-xs" variant="ghost" className={QUIET} disabled={regenerating} onClick={onRegenerate} title={t('session.regenerate')} aria-label={t('session.regenerate')}>
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      )}
    </MessagePrimitive.Root>
  )
}

const stepOf = (text: string) => {
  const activity = readActivity(text)
  return activity && activity.kind !== 'plan' ? activity : null
}

/** How many steps a folded run has, how many failed, and the latest. */
function StepsLabel({ indices }: { indices: readonly number[] }) {
  const { t } = useI18n()
  const parts = useAuiState((s) => s.message.parts)
  const texts = indices.map((index) => { const part = parts[index]; return part?.type === 'tool-call' ? part.argsText : '' })
  const failures = texts.filter((text) => stepOf(text)?.status === 'failed').length
  const latest = texts.at(-1) ?? ''
  return (
    <span className="flex min-w-0 items-center gap-2 leading-4">
      <span className="shrink-0">{t('runs.steps', { count: texts.length })}</span>
      {failures > 0 && <span className="shrink-0 text-err">{t('runs.stepsFailed', { count: failures })}</span>}
      <span className="min-w-0 truncate font-mono font-normal">{stepOf(latest)?.title ?? latest}</span>
    </span>
  )
}

const failed = (status?: string) => /fail|error|denied/i.test(status ?? '')

/** One step: a live activity, or a stored tool call with how it ended and what it printed. */
function ToolRow({ kind, text, result }: { kind: string; text: string; result?: ChatMessage['result'] | '' }) {
  const { t } = useI18n()
  const step = kind === 'activity' ? stepOf(text) : null
  if (kind === 'activity' && !step) return <></>
  const status = step?.status ?? (result ? (failed(result.status) ? 'failed' : result.status === 'completed' ? 'completed' : result.status) : undefined)
  const Icon = status === 'failed' ? X : status === 'completed' ? Check : status === 'started' ? Loader2 : TerminalSquare
  const label = status && ['completed', 'failed', 'started', 'pending'].includes(status) ? t(`activity.${status}`) : status
  const line = (
    <>
      <Icon className={cn('h-3.5 w-3.5 shrink-0', status === 'failed' && 'text-err', status === 'completed' && 'text-ok', status === 'started' && 'animate-spin')} />
      <span className="min-w-0 break-all font-mono text-fg/80 select-text">{step?.title ?? text}</span>
      {label && <span className={status === 'failed' ? 'text-err' : undefined}>{label}</span>}
      {step?.exitCode !== undefined && <span>{t('activity.exit')} {step.exitCode}</span>}
    </>
  )
  if (!result || !result.output.trim()) return <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm text-muted">{line}</div>
  return (
    <details className="group/tool text-sm text-muted">
      <summary className="flex min-w-0 cursor-pointer list-none flex-wrap items-center gap-2 hover:text-fg">
        {line}
        <ChevronDown className="h-3 w-3 transition-transform group-open/tool:rotate-180" />
      </summary>
      <pre className="mt-1 max-h-80 overflow-auto whitespace-pre-wrap break-words border-l border-line pl-3 font-mono text-xs text-fg/65">{result.output}</pre>
    </details>
  )
}

/** What is neither the agent's words nor a tool: its plan, an error, an answered request. */
function Note({ entry }: { entry: ChatMessage }) {
  if (entry.kind === 'activity') {
    const activity = readActivity(entry.text)
    return activity?.kind === 'plan' ? <PlanSteps steps={activity.steps ?? []} /> : <></>
  }
  if (entry.kind === 'plan') {
    const steps = readPlan(entry.text)
    return steps ? <PlanSteps steps={steps} /> : <ConversationMarkdown text={entry.text} />
  }
  if (entry.kind === 'error') return <RunFailure {...splitFailure(entry.text)} />
  if (entry.role === 'permission') {
    return <div className="flex items-center gap-2 text-sm text-muted"><ShieldQuestion className="h-3.5 w-3.5 shrink-0" /> <span className="min-w-0 break-words">{entry.text}</span></div>
  }
  return <div className="truncate text-xs text-muted">{entry.text}</div>
}
