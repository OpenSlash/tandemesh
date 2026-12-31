import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, HelpCircle, ShieldCheck, X } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { formatTime, useI18n } from '../lib/i18n'
import { isComposing } from '../lib/utils'
import { Button } from './ui/button'
import { Input } from './ui/input'

/**
 * What an agent session waits on a person for, above its composer: tools to
 * approve on its current run, and questions the agent asked.
 */
export function SessionAsks({ sessionId, runId }: { sessionId: string; runId?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const { data: approvals } = useQuery({ queryKey: ['approvals', 'all'], queryFn: () => api.approvals('all'), refetchInterval: 3000 })
  const { data: questions } = useQuery({ queryKey: ['session-questions', sessionId], queryFn: () => api.sessionQuestions(sessionId), refetchInterval: 3000 })
  const pending = (approvals?.items ?? []).filter((approval) => runId && approval.runId === runId)
  const asked = questions?.items ?? []
  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approved' | 'denied' }) => api.decide(id, decision),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['session', sessionId] })
    },
  })
  const answer = useMutation({
    mutationFn: ({ questionId, text }: { questionId: string; text: string }) => api.answerQuestion(questionId, text),
    onSuccess: () => {
      for (const key of ['session-questions', 'session-messages', 'session']) void qc.invalidateQueries({ queryKey: [key, sessionId] })
    },
  })
  if (pending.length === 0 && asked.length === 0) return null
  const failure = decide.error ?? answer.error
  return (
    <div className="max-h-[40%] shrink-0 overflow-y-auto border-t border-line text-sm">
      {pending.map((approval) => (
        <div key={approval.id} className="border-b border-line bg-warn/5 px-3 py-2 last:border-0">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-3.5 w-3.5 shrink-0 text-warn" />
            <span className="font-medium">{approval.tool}</span>
            <span className="text-xs uppercase text-muted">{approval.risk}</span>
            <span className="ml-auto flex gap-1">
              <Button size="sm" variant="ghost" disabled={decide.isPending} onClick={() => decide.mutate({ id: approval.id, decision: 'denied' })}>
                <X className="h-3 w-3" /> {t('approvals.deny')}
              </Button>
              <Button size="sm" variant="primary" disabled={decide.isPending} onClick={() => decide.mutate({ id: approval.id, decision: 'approved' })}>
                <Check className="h-3 w-3" /> {t('approvals.approve')}
              </Button>
            </span>
          </div>
          {approval.command && <pre className="mt-1 overflow-x-auto font-mono text-xs text-fg/80">{approval.command}</pre>}
        </div>
      ))}
      {asked.map((question) => {
        const draft = drafts[question.id] ?? ''
        const reply = (text: string) => answer.mutate({ questionId: question.id, text })
        return (
          <div key={question.id} className="border-b border-line px-3 py-2 last:border-0">
            <div className="flex items-start gap-2">
              <HelpCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted" />
              <p className="min-w-0 flex-1 whitespace-pre-wrap">{question.question}</p>
              {question.expiresAt && <span className="shrink-0 text-xs text-muted">{t('session.questionExpires', { when: formatTime(question.expiresAt) })}</span>}
            </div>
            {question.options && question.options.length > 0 && (
              <div className="mt-1.5 flex flex-wrap gap-1.5 pl-5">
                {question.options.map((option) => (
                  <Button key={option} size="sm" variant="secondary" disabled={answer.isPending} onClick={() => reply(option)}>{option}</Button>
                ))}
              </div>
            )}
            <div className="mt-1.5 flex gap-2 pl-5">
              <Input value={draft} placeholder={t('session.typeAnswer')}
                onChange={(event) => setDrafts((current) => ({ ...current, [question.id]: event.target.value }))}
                onKeyDown={(event) => {
                  if (event.key !== 'Enter' || isComposing(event) || !draft.trim()) return
                  event.preventDefault()
                  reply(draft.trim())
                }} />
              <Button size="sm" variant="primary" disabled={answer.isPending || !draft.trim()} onClick={() => reply(draft.trim())}>{t('session.answer')}</Button>
            </div>
          </div>
        )
      })}
      {failure && <p role="alert" className="px-3 py-1 text-xs text-err">{errorMessage(failure)}</p>}
    </div>
  )
}
