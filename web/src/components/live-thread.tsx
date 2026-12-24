import { useMemo, useRef } from 'react'
import { AssistantRuntimeProvider, AuiIf, MessagePrimitive, ThreadPrimitive, useAuiState, useExternalStoreRuntime } from '@assistant-ui/react'
import { ArrowDown, Check, Loader2, ShieldQuestion, TerminalSquare, X } from 'lucide-react'
import { readActivity } from '../lib/directActivity'
import { useI18n } from '../lib/i18n'
import { toThreadMessage, toTurns, type Turn } from '../lib/live-turns'
import { readPlan } from '../lib/transcript'
import { cn } from '../lib/utils'
import { ReasoningContent, ReasoningRoot, ReasoningText, ReasoningTrigger } from './assistant-ui/elements/reasoning'
import { ToolGroupContent, ToolGroupRoot, ToolGroupTrigger } from './assistant-ui/elements/tool-group.aui'
import { ConversationMarkdown } from './conversation-markdown'
import { CopyButton } from './copy-button'
import { PlanSteps } from './direct-activity'
import type { ChatMessage } from './live-session-chat'
import { Button } from './ui/button'

// From this many tool calls in a row on, they fold into one line.
const FOLD = 3
const QUIET = 'opacity-0 transition-opacity focus-visible:opacity-100 group-hover:opacity-100'
const groupTools = (part: { type: string; toolName?: string }) => (part.type === 'tool-call' && part.toolName !== 'permission' ? (['group-tool'] as const) : null)

/** A live conversation, shown with assistant-ui. The session's socket and state stay with the caller. */
export function LiveThread({ messages, busy, empty, approval, onApproval }: {
  messages: ChatMessage[]
  busy: boolean
  empty: string
  /** The request that waits for this client's answer. */
  approval?: string
  onApproval: (approved: boolean) => void
}) {
  const { t } = useI18n()
  const before = useRef<Turn[]>([])
  const turns = useMemo(() => (before.current = toTurns(messages, busy, approval, before.current)), [messages, busy, approval])
  const runtime = useExternalStoreRuntime<Turn>({
    messages: turns,
    isRunning: busy,
    convertMessage: toThreadMessage,
    // The composer below is the session's own: it keeps text until the plane confirms it.
    onNew: async () => {},
    onRespondToToolApproval: (answer) => onApproval('approved' in answer && answer.approved),
  })
  return (
    <AssistantRuntimeProvider runtime={runtime}>
      <ThreadPrimitive.Root className="relative flex min-h-0 flex-1 flex-col">
        <ThreadPrimitive.Viewport className="min-h-0 flex-1 overflow-y-auto p-4">
          <div className="mx-auto flex w-full max-w-3xl flex-col gap-5">
            <AuiIf condition={(s) => s.thread.isEmpty}>
              <p className="py-6 text-center text-sm text-muted">{empty}</p>
            </AuiIf>
            <ThreadPrimitive.Messages>{({ message }) => (message.role === 'user' ? <UserMessage /> : <AgentMessage />)}</ThreadPrimitive.Messages>
          </div>
        </ThreadPrimitive.Viewport>
        {/* A request waits in the thread, so say so while it is out of view. */}
        <ThreadPrimitive.ScrollToBottom className={cn('absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1.5 rounded-full border border-line2 bg-panel2 px-3 py-1 text-xs text-fg shadow-lg hover:bg-panel disabled:hidden', approval && 'border-warn text-warn')}>
          <ArrowDown className="h-3 w-3" /> {t(approval ? 'live.permissionRequest' : 'session.jumpToLatest')}
        </ThreadPrimitive.ScrollToBottom>
      </ThreadPrimitive.Root>
    </AssistantRuntimeProvider>
  )
}

const useReply = () => useAuiState((s) => s.message.parts.flatMap((part) => (part.type === 'text' ? [part.text] : [])).join('\n\n'))

function UserMessage() {
  const { t } = useI18n()
  const text = useReply()
  const command = useAuiState((s) => Boolean(s.message.metadata.custom?.command))
  return (
    <MessagePrimitive.Root className="group flex items-center justify-end gap-1">
      <CopyButton text={text} title={t('session.copyMessage')} className={QUIET} />
      <div className={cn('max-w-[78%] whitespace-pre-wrap break-words rounded-2xl bg-panel2 px-4 py-2.5 text-base leading-relaxed text-fg select-text', command && 'font-mono text-sm')}>{text}</div>
    </MessagePrimitive.Root>
  )
}

function AgentMessage() {
  const { t } = useI18n()
  const reply = useReply()
  const running = useAuiState((s) => s.message.status?.type === 'running')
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
              if (!part.approval) return <ToolRow kind={part.toolName} text={part.argsText} />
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
      {!running && reply && <CopyButton text={reply} title={t('session.copyMessage')} className={cn('self-start', QUIET)} />}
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

function ToolRow({ kind, text }: { kind: string; text: string }) {
  const { t } = useI18n()
  const step = kind === 'activity' ? stepOf(text) : null
  if (kind === 'activity' && !step) return <></>
  const Icon = step?.status === 'failed' ? X : step?.status === 'completed' ? Check : step?.status === 'started' ? Loader2 : TerminalSquare
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm text-muted">
      <Icon className={cn('h-3.5 w-3.5 shrink-0', step?.status === 'failed' && 'text-err', step?.status === 'completed' && 'text-ok', step?.status === 'started' && 'animate-spin')} />
      <span className="min-w-0 break-all font-mono text-fg/80 select-text">{step?.title ?? text}</span>
      {step && <span className={step.status === 'failed' ? 'text-err' : undefined}>{t(`activity.${step.status}`)}</span>}
      {step?.exitCode !== undefined && <span>{t('activity.exit')} {step.exitCode}</span>}
    </div>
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
  if (entry.kind === 'error') return <div className="whitespace-pre-wrap break-words rounded-lg border border-err/30 bg-err/10 px-3 py-2 text-sm text-err">{entry.text}</div>
  if (entry.role === 'permission') {
    return <div className="flex items-center gap-2 text-sm text-muted"><ShieldQuestion className="h-3.5 w-3.5 shrink-0" /> <span className="min-w-0 break-words">{entry.text}</span></div>
  }
  return <div className="truncate text-xs text-muted">{entry.text}</div>
}
