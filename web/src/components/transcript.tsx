import { DirectActivity } from './direct-activity'
import { useState } from 'react'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import {
  Bot,
  Check,
  ChevronDown,
  Copy,
  Pencil,
  RotateCcw,
  ShieldQuestion,
  TerminalSquare,
} from 'lucide-react'
import { useI18n, formatTime } from '../lib/i18n'
import { Button } from './ui/button'
import { cn } from '../lib/utils'
import { Textarea } from './ui/textarea'

export type TranscriptEntry = {
  id: string
  role: 'user' | 'assistant' | 'system' | 'permission'
  kind: string
  text: string
  ts?: number
  runId?: string
}

type TranscriptBlocksProps = {
  messages: TranscriptEntry[]
  empty?: string
  agentName?: string
  busy?: boolean
  lastAssistantIndex?: number
  onStartEdit?: (messageId: string, text: string) => void
  onSaveEdit?: (messageId: string, text: string) => void
  onCancelEdit?: () => void
  editingMessageId?: string | null
  savingEdit?: boolean
  regeneratePending?: boolean
  onRegenerate?: () => void
}

// TranscriptBlocks is the single renderer for conversation and execution
// transcripts. Provider-specific event mapping lives outside this component.
export function TranscriptBlocks({
  messages,
  empty,
  agentName,
  busy,
  lastAssistantIndex,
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
  const [copiedKey, setCopiedKey] = useState('')

  if (messages.length === 0) {
    return <p className="py-6 text-center text-[12px] text-muted">{empty ?? t('live.empty')}</p>
  }

  const messageKey = (message: TranscriptEntry, index: number) =>
    message.id || `${message.runId ?? 'message'}-${index}`
  const copy = (key: string, text: string) => {
    void navigator.clipboard.writeText(text)
    setCopiedKey(key)
    window.setTimeout(() => setCopiedKey(''), 1200)
  }

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-2">
      {messages.map((message, index) => {
        const key = messageKey(message, index)
        const previous = messages[index - 1]
        if (message.kind === 'turn-start' || message.kind === 'turn-end') {
          return null
        }
        if (message.role === 'user') {
          if (editingMessageId === message.id) {
            return (
              <div key={key} className="flex justify-end">
                <div className="w-full max-w-[78%] rounded-2xl border border-line bg-panel2 p-2">
                  <Textarea
                    autoFocus
                    value={draft || message.text}
                    onChange={(event) => setDraft(event.target.value)}
                    rows={3}
                    className="resize-none"
                  />
                  <div className="mt-1 flex justify-end gap-1">
                    <Button size="sm" variant="ghost" onClick={onCancelEdit}>
                      {t('common.cancel')}
                    </Button>
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={savingEdit || !(draft || message.text).trim()}
                      onClick={() => onSaveEdit?.(message.id, (draft || message.text).trim())}
                    >
                      Save & resend
                    </Button>
                  </div>
                </div>
              </div>
            )
          }
          return (
            <div key={key} className="group flex items-center justify-end gap-1">
              {onStartEdit && (
                <button
                  onClick={() => {
                    setDraft(message.text)
                    onStartEdit(message.id, message.text)
                  }}
                  className="text-muted opacity-0 transition-opacity hover:text-fg group-hover:opacity-100"
                  title={t('session.editMessage')}
                >
                  <Pencil className="h-3.5 w-3.5" />
                </button>
              )}
                            <button
                onClick={() => copy(key, message.text)}
                className="text-muted opacity-0 transition-opacity hover:text-fg group-hover:opacity-100"
                title={t('session.copyMessage')}
              >
                {copiedKey === key ? <Check className="h-3.5 w-3.5 text-ok" /> : <Copy className="h-3.5 w-3.5" />}
              </button>
              <div
                className={cn(
                  'max-w-[78%] whitespace-pre-wrap rounded-2xl bg-panel2 px-4 py-2.5 text-[12.5px] leading-relaxed text-fg',
                  message.kind === 'command' && 'font-mono text-[12px]',
                )}
              >
                {message.text}
              </div>
            </div>
          )
        }
        if (message.role === 'permission') {
          return (
            <div key={key} className="flex max-w-[90%] items-start gap-2 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2 text-[12px]">
              <ShieldQuestion className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warn" />
              <span>{message.text}</span>
            </div>
          )
        }
        if (message.kind === 'activity') return <DirectActivity key={key} text={message.text} />
        if (message.kind === 'tool') {
          const space = message.text.indexOf(' ')
          const tool = space > 0 ? message.text.slice(0, space) : message.text
          const args = space > 0 ? message.text.slice(space + 1) : ''
          // A tool reports progress before its final result; the last one says how it ended.
          let result: typeof message | null = null
          for (let j = index + 1; messages[j]?.kind === 'result' && messages[j].runId === message.runId; j++) result = messages[j]
          const resultText = result?.text ?? ''
          const divider = resultText.indexOf(': ')
          const resultStatus = divider >= 0 ? resultText.slice(0, divider) : resultText
          const resultOutput = divider >= 0 ? resultText.slice(divider + 2) : ''
          const statusClass = /fail|error|denied/i.test(resultStatus) ? 'text-err' : 'text-ok'
          return (
            <details key={key} className="group ml-10 rounded-lg border border-line bg-panel/30">
              <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-1.5 text-[11px] text-muted">
                <TerminalSquare className="h-3 w-3 shrink-0" />
                <span className="shrink-0 text-[9.5px] uppercase tracking-wide">tool</span>
                <span className="shrink-0 font-medium text-fg/80">{tool}</span>
                <span className="min-w-0 truncate font-mono text-[10.5px]">{args}</span>
                {result && <Check className={`ml-1 h-3 w-3 shrink-0 ${statusClass}`} />}
                <ChevronDown className="ml-auto h-3 w-3 shrink-0 transition-transform group-open:rotate-180" />
              </summary>
              <div className="border-t border-line bg-[#0b0d10] px-3 py-2 font-mono text-[11px]">
                <div className="flex gap-2 text-fg/80">
                  <span className="select-none text-muted">$</span>
                  <span className="break-all">{args}</span>
                </div>
                {resultOutput && (
                  <pre className="mt-1 overflow-x-auto whitespace-pre-wrap border-t border-line/60 pt-1 text-fg/65">{resultOutput}</pre>
                )}
                {resultStatus && <div className={`mt-1 text-[9.5px] uppercase tracking-wide ${statusClass}`}>{resultStatus}</div>}
              </div>
            </details>
          )
        }
        if (message.kind === 'result') {
          let j = index - 1
          while (messages[j]?.kind === 'result' && messages[j].runId === message.runId) j--
          if (messages[j]?.kind === 'tool' && messages[j].runId === message.runId) return null
        }
        if (message.kind === 'error') {
          return (
            <div key={key} className="ml-10 whitespace-pre-wrap rounded-lg border border-err/30 bg-err/10 px-3 py-2 text-[11.5px] text-err">
              {message.text}
            </div>
          )
        }
        if (message.kind === 'thinking') {
          return (
            <details key={key} className="ml-10 text-[11px] text-muted">
              <summary className="cursor-pointer list-none">{t('session.thought')}</summary>
              <p className="mt-1 whitespace-pre-wrap italic">{message.text}</p>
            </details>
          )
        }
        if (message.kind === 'plan') {
          return (
            <pre key={key} className="ml-10 overflow-x-auto whitespace-pre-wrap rounded-lg border border-line bg-panel/40 px-3 py-2 text-[11.5px] text-fg/80">
              {message.text}
            </pre>
          )
        }
        if (message.role === 'system') {
          return (
            <div key={key} className="ml-10 flex items-center gap-2 text-[10.5px] text-muted">
              <Check className="h-3 w-3 text-ok" />
              <span className="uppercase tracking-wide">{message.kind}</span>
              <span className="truncate">{message.text}</span>
            </div>
          )
        }
        const assistantText = message.text.replace(/^Warning: Model metadata for `[^`]+` not found\.[^\n]*(?:\n|$)/, '')
        return (
          <div key={key} className="group flex gap-3">
            <div className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-line bg-panel2 text-muted">
              <Bot className="h-3.5 w-3.5" />
            </div>
            <div className="min-w-0 flex-1">
              <div className="mb-1 flex items-center gap-2 text-[10.5px] text-muted">
                <span className="font-medium text-fg/80">{agentName ?? 'Agent'}</span>
                {message.ts ? <span>{formatTime(message.ts)}</span> : null}
                                <button
                  onClick={() => copy(key, message.text)}
                  className="text-muted opacity-0 transition-opacity hover:text-fg group-hover:opacity-100"
                  title={t('session.copyMessage')}
                >
                  {copiedKey === key ? <Check className="h-3 w-3 text-ok" /> : <Copy className="h-3 w-3" />}
                </button>
                {onRegenerate && index === lastAssistantIndex && !busy && (
                  <button
                    onClick={onRegenerate}
                    className="text-muted opacity-0 transition-opacity hover:text-fg group-hover:opacity-100 disabled:opacity-30"
                    title={t('session.regenerate')}
                    disabled={regeneratePending}
                  >
                    <RotateCcw className="h-3 w-3" />
                  </button>
                )}
              </div>
              <div className="text-[12.5px] leading-relaxed text-fg [&_code]:rounded [&_code]:bg-panel2 [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-[11.5px] [&_h1]:mb-2 [&_h1]:text-[14px] [&_h2]:mb-2 [&_h2]:text-[13px] [&_li]:ml-4 [&_li]:list-disc [&_p]:mb-2 [&_pre]:mb-2 [&_pre]:overflow-x-auto [&_pre]:rounded [&_pre]:border [&_pre]:border-line [&_pre]:bg-bg [&_pre]:p-2 [&_a]:underline [&_img]:max-h-64 [&_img]:rounded-lg [&_img]:border [&_img]:border-line">
                <ReactMarkdown remarkPlugins={[remarkGfm]}>{assistantText}</ReactMarkdown>
                {busy && index === lastAssistantIndex && (
                  <span className="ml-0.5 inline-block h-3.5 w-1.5 animate-pulse bg-fg/70 align-middle" />
                )}
              </div>
            </div>
          </div>
        )
      })}
    </div>
  )
}
