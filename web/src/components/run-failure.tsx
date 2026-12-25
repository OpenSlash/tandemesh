import { failureOf } from '../lib/failure'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

/** Why a run failed and what to do about it, with the agent's own words below. */
export function RunFailure({ code, message, className }: { code?: string; message?: string; className?: string }) {
  const { t } = useI18n()
  const failure = failureOf(t, code)
  const raw = [code, message].filter(Boolean).join(': ')
  if (!raw) return null
  return (
    <div role="alert" className={cn('break-words rounded-lg border border-err/30 bg-err/10 px-3 py-2 text-sm', className)}>
      {failure ? (
        <>
          <p className="font-medium text-err">{failure.title}</p>
          <p className="mt-0.5 text-fg/80">{failure.hint}</p>
          <details open={failure.telling} className="mt-1 text-xs text-muted">
            <summary className="cursor-pointer hover:text-fg">{t('failure.details')}</summary>
            <p className="mt-0.5 whitespace-pre-wrap">{raw}</p>
          </details>
        </>
      ) : (
        <p className="whitespace-pre-wrap text-err">{raw}</p>
      )}
    </div>
  )
}
