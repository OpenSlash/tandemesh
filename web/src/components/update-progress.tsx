import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { desktopApi, type DesktopUpdateProgress } from '../lib/desktop'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { isDesktopRuntime } from './app-topbar'
import { Button } from './ui/button'

export const updateProgressKey = ['desktop-update-progress']

const underWay = (progress?: DesktopUpdateProgress) =>
  Boolean(progress?.phase) && progress?.phase !== 'failed'

/** The desktop app's update. It may be started from a system dialog, so it is watched for at all times. */
export function useUpdateProgress() {
  const { data } = useQuery({
    queryKey: updateProgressKey,
    queryFn: desktopApi.updateProgress,
    enabled: isDesktopRuntime(),
    retry: false,
    refetchInterval: (query) => (underWay(query.state.data) ? 500 : 2000),
  })
  return { progress: data, underWay: underWay(data) }
}

export function useInstallUpdate() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: desktopApi.installUpdate,
    onSuccess: () => client.invalidateQueries({ queryKey: updateProgressKey }),
  })
}

const megabytes = (bytes: number) => (bytes / 1e6).toFixed(1)

/** Shows how far the desktop app's update is, on every page. */
export function UpdateProgress() {
  const { t } = useI18n()
  const { progress } = useUpdateProgress()
  const retry = useInstallUpdate()
  const [dismissed, setDismissed] = useState(false)
  const phase = progress?.phase
  useEffect(() => {
    if (phase !== 'failed') setDismissed(false)
  }, [phase])

  if (!progress || !phase || dismissed) return null
  const { received, total, elapsedMs } = progress
  const downloading = phase === 'downloading'
  const percent = downloading ? (total ? Math.floor((received / total) * 100) : undefined) : 100
  // The first moments say little about the speed.
  const seconds = downloading && total && received && elapsedMs > 2000 ? Math.ceil((elapsedMs * (total - received)) / received / 1000) : 0

  return (
    <div role="status" className="fixed right-4 top-14 z-50 w-72 rounded-lg border border-line bg-panel p-3 shadow-lg">
      <div className="flex items-center gap-2 text-[12.5px] font-medium">
        <span className="min-w-0 flex-1 truncate">
          {phase === 'failed' ? t('update.failed') : t(`update.${phase}`, { version: progress.version ?? '' })}
        </span>
        {downloading && percent !== undefined && <span className="tabular-nums text-muted">{percent}%</span>}
        {phase === 'failed' && (
          <button onClick={() => setDismissed(true)} className="text-muted hover:text-fg" aria-label={t('common.close')}>
            <X className="h-3.5 w-3.5" />
          </button>
        )}
      </div>
      {phase === 'failed' ? (
        <>
          <p className="mt-1 break-words text-[11.5px] text-err">{progress.error}</p>
          <Button className="mt-2" size="sm" variant="secondary" disabled={retry.isPending} onClick={() => retry.mutate()}>
            {t('update.retry')}
          </Button>
        </>
      ) : (
        <>
          <div
            role="progressbar"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={percent}
            aria-label={t(`update.${phase}`, { version: progress.version ?? '' })}
            className="mt-2 h-1.5 overflow-hidden rounded-full bg-panel2"
          >
            <div
              className={cn('h-full rounded-full bg-accent transition-[width]', (!downloading || percent === undefined) && 'animate-pulse')}
              style={{ width: `${percent ?? 100}%` }}
            />
          </div>
          <p className="mt-1.5 flex justify-between text-[11px] tabular-nums text-muted">
            {downloading ? (
              <>
                <span>{total ? `${megabytes(received)} / ${megabytes(total)} MB` : `${megabytes(received)} MB`}</span>
                {seconds > 0 && (
                  <span>{seconds < 60 ? t('update.secondsLeft', { n: seconds }) : t('update.minutesLeft', { n: Math.ceil(seconds / 60) })}</span>
                )}
              </>
            ) : (
              <span>{t('update.restartHint')}</span>
            )}
          </p>
        </>
      )}
    </div>
  )
}
