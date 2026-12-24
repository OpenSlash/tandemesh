import { memo, useState, type ReactNode } from 'react'
import { Bot, Check, ChevronDown, Loader2, Pencil, RotateCcw, ShieldQuestion, TerminalSquare, X } from 'lucide-react'
import { readActivity } from '../lib/directActivity'
import { useI18n, formatTime } from '../lib/i18n'
import { groupSteps, isReply, readPlan, type TranscriptEntry } from '../lib/transcript'
import { cn } from '../lib/utils'
import { ConversationMarkdown } from './conversation-markdown'
import { CopyButton } from './copy-button'
import { DirectActivity, PlanSteps } from './direct-activity'
import { Button } from './ui/button'
import { Textarea } from './ui/textarea'

type TranscriptBlocksProps = {
  messages: TranscriptEntry[]
  empty?: string
  agentName?: string
  busy?: boolean
  onStartEdit?: (messageId: string, text: string) => void
  onSaveEdit?: (messageId: string, text: string) => void
  onCancelEdit?: () => void
  editingMessageId?: string | null
  savingEdit?: boolean
  regeneratePending?: boolean
  onRegenerate?: () => void
}

// Buttons beside a message show on hover, and when reached by keyboard.
const QUIET = 'opacity-0 transition-opacity focus-visible:opacity-100 group-hover:opacity-100'

// TranscriptBlocks is the single renderer for conversation and execution
// transcripts. Provider-specific event mapping lives outside this component.
export function TranscriptBlocks({
  messages,
  empty,
  agentName,
  busy,
  onStartEdit,
  onSaveEdit,
  onCancelEdit,
  editingMessageId,
  savingEdit,
  regeneratePending,
  onRegenerate,
}: TranscriptBlocksProps) {
  const { t } = useI18n()
  const [draft, setDraft] = useState('')

  if (messages.length === 0) {
    return <p className="py-6 text-center text-sm text-muted">{empty ?? t('live.empty')}</p>
  }

  const shown = messages.filter((message) => message.kind !== 'turn-start' && message.kind !== 'turn-end')
  const last = shown[shown.length - 1]
  // The reply to the latest message, if it has one: the one to act on.
  const asked = shown.findLastIndex((message) => message.role === 'user')
  const lastReply = shown.findLast((message, index) => index > asked && isReply(message))

  const row = (message: TranscriptEntry): ReactNode => {
    if (message.role === 'user') {
      if (editingMessageId === message.id) {
        return (
          <div key={message.id} className="flex justify-end">
            <div className="w-full max-w-[78%] rounded-2xl border border-line bg-panel2 p-2">
              <Textarea autoFocus value={draft} onChange={(event) => setDraft(event.target.value)} rows={3} className="resize-none" />
              <div className="mt-1 flex justify-end gap-1">
                <Button size="sm" variant="ghost" onClick={onCancelEdit}>
                  {t('common.cancel')}
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  disabled={savingEdit || !draft.trim()}
                  onClick={() => onSaveEdit?.(message.id, draft.trim())}
                >
                  {t('session.saveAndResend')}
                </Button>
              </div>
            </div>
          </div>
        )
      }
      return (
        <div key={message.id} className="group flex items-center justify-end gap-2.5">
          {onStartEdit && (
            <Button
              size="icon-inline"
              variant="ghost"
              className={QUIET}
              type="button"
              onClick={() => {
                setDraft(message.text)
                onStartEdit(message.id, message.text)
              }}
              title={t('session.editMessage')}
              aria-label={t('session.editMessage')}
            >
              <Pencil className="h-3.5 w-3.5" />
            </Button>
          )}
          <CopyButton text={message.text} title={t('session.copyMessage')} className={QUIET} />
          <div
            className={cn(
              'max-w-[78%] whitespace-pre-wrap break-words rounded-2xl bg-panel2 px-4 py-2.5 text-base leading-relaxed text-fg',
              message.kind === 'command' && 'font-mono text-sm',
            )}
          >
            {message.text}
          </div>
        </div>
      )
    }
    if (message.role === 'permission') {
      return (
        <div key={message.id} className="flex max-w-[90%] items-start gap-2 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2 text-sm">
          <ShieldQuestion className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warn" />
          <span>{message.text}</span>
        </div>
      )
    }
    if (message.kind === 'activity') return <DirectActivity key={message.id} text={message.text} />
    if (message.kind === 'tool') return <ToolRow key={message.id} text={message.text} status={message.result?.status} output={message.result?.output} />
    if (message.kind === 'error') {
      return (
        <div key={message.id} className="ml-10 whitespace-pre-wrap break-words rounded-lg border border-err/30 bg-err/10 px-3 py-2 text-sm text-err">
          {message.text}
        </div>
      )
    }
    if (message.kind === 'thinking') {
      return (
        <details key={message.id} className="group/thought ml-10 text-xs text-muted">
          <summary className="flex cursor-pointer list-none items-center gap-1 hover:text-fg">
            {t('session.thought')}
            <ChevronDown className="h-3 w-3 transition-transform group-open/thought:rotate-180" />
          </summary>
          <p className="mt-1 whitespace-pre-wrap break-words italic">{message.text}</p>
        </details>
      )
    }
    if (message.kind === 'plan') {
      const steps = readPlan(message.text)
      if (steps) return <PlanSteps key={message.id} steps={steps} className="ml-10" />
      return (
        <div key={message.id} className="ml-10 rounded-lg border border-line bg-panel/40 px-3 py-2">
          <ConversationMarkdown text={message.text} />
        </div>
      )
    }
    if (message.role === 'system') {
      return (
        <div key={message.id} className="ml-10 flex items-center gap-2 text-xs text-muted">
          <Check className="h-3 w-3 text-ok" />
          <span className="uppercase tracking-wide">{message.kind}</span>
          <span className="truncate">{message.text}</span>
        </div>
      )
    }
    const text = message.text.replace(/^Warning: Model metadata for `[^`]+` not found\.[^\n]*(?:\n|$)/, '')
    const writing = busy && message === last
    const latest = message === lastReply && !busy
    return (
      <div key={message.id} className="group flex gap-3">
        <div className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-line bg-panel2 text-muted">
          <Bot className="h-3.5 w-3.5" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="mb-1 flex items-center gap-2 text-xs text-muted">
            <span className="font-medium text-fg/80">{agentName ?? 'Agent'}</span>
            {message.ts ? <span>{formatTime(message.ts)}</span> : null}
            {!latest && !writing && <CopyButton text={text} title={t('session.copyMessage')} className={QUIET} />}
          </div>
          <ConversationMarkdown text={text} streaming={writing} />
          {writing && <span className="mt-1 inline-block h-3.5 w-1.5 animate-pulse bg-fg/70 align-middle" />}
          {latest && (
            <div className="mt-1 flex h-5 items-center gap-2">
              <CopyButton text={text} title={t('session.copyMessage')} />
              {onRegenerate && (
                <Button
                  size="icon-inline"
                  variant="ghost"
                  type="button"
                  onClick={onRegenerate}
                  title={t('session.regenerate')}
                  aria-label={t('session.regenerate')}
                  disabled={regeneratePending}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
              )}
            </div>
          )}
        </div>
      </div>
    )
  }

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-2">
      {groupSteps(shown).map((item) =>
        Array.isArray(item) ? (
          <StepGroup key={item[0].id} steps={item} working={Boolean(busy) && item[item.length - 1] === last}>
            {item.map(row)}
          </StepGroup>
        ) : (
          row(item)
        ),
      )}
    </div>
  )
}

const failed = (status?: string) => /fail|error|denied/i.test(status ?? '')

/** A run of tool calls as one line: how many, how many failed, and the latest. */
function StepGroup({ steps, working, children }: { steps: TranscriptEntry[]; working: boolean; children: ReactNode }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const tools = steps.filter((step) => step.kind !== 'thinking')
  const failures = tools.filter((step) => failed(step.kind === 'activity' ? activityOf(step.text)?.status : step.result?.status)).length
  const latest = tools[tools.length - 1]
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="ml-10 flex w-[calc(100%-2.5rem)] items-center gap-2 rounded-lg border border-line bg-panel/30 px-3 py-1.5 text-left text-xs text-muted hover:text-fg"
      >
        {working ? <Loader2 className="h-3 w-3 shrink-0 animate-spin" /> : <TerminalSquare className="h-3 w-3 shrink-0" />}
        <span className="shrink-0">{t('runs.steps', { count: tools.length })}</span>
        {failures > 0 && <span className="shrink-0 text-err">{t('runs.stepsFailed', { count: failures })}</span>}
        <span className="min-w-0 truncate font-mono">{latest.kind === 'activity' ? activityOf(latest.text)?.title : latest.text}</span>
        <ChevronDown className={cn('ml-auto h-3 w-3 shrink-0 transition-transform', open && 'rotate-180')} />
      </button>
      {open && <div className="mt-2 flex flex-col gap-2">{children}</div>}
    </div>
  )
}

function activityOf(text: string) {
  const activity = readActivity(text)
  return activity && activity.kind !== 'plan' ? activity : undefined
}

const ToolRow = memo(function ToolRow({ text, status, output }: { text: string; status?: string; output?: string }) {
  const { t } = useI18n()
  const bad = failed(status)
  const label = status && ['completed', 'failed'].includes(status) ? t(`activity.${status}`) : status
  return (
    <details className="group/tool ml-10 rounded-lg border border-line bg-panel/30">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-1.5 text-xs text-muted hover:text-fg">
        {!status ? <TerminalSquare className="h-3 w-3 shrink-0" /> : bad ? <X className="h-3 w-3 shrink-0 text-err" /> : <Check className="h-3 w-3 shrink-0 text-ok" />}
        <span className="min-w-0 truncate font-mono text-fg/80">{text}</span>
        <ChevronDown className="ml-auto h-3 w-3 shrink-0 transition-transform group-open/tool:rotate-180" />
      </summary>
      <div className="border-t border-line px-3 py-2 font-mono text-xs">
        <div className="whitespace-pre-wrap break-all text-fg/80">{text}</div>
        {output && (
          <pre className="mt-1 max-h-80 overflow-auto whitespace-pre-wrap break-words border-t border-line/60 pt-1 text-fg/65">{output}</pre>
        )}
        {label && <div className={cn('mt-1', bad ? 'text-err' : 'text-ok')}>{label}</div>}
      </div>
    </details>
  )
})
