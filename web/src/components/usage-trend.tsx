import { formatTokens } from '../lib/usage'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

/** Tokens spent each day, as bars that tell their day on hover. */
export function UsageTrend({ points, className }: { points: { date: string; tokens: number; runs: number }[]; className?: string }) {
  const { t } = useI18n()
  const most = Math.max(1, ...points.map((point) => point.tokens))
  return (
    <div className={cn('flex items-end border-b border-line2', className)}>
      {points.map((point, i) => (
        <div
          key={point.date}
          role="img"
          aria-label={t('usage.day', { date: point.date, tokens: formatTokens(point.tokens), runs: point.runs })}
          className="group relative flex h-full min-w-0 flex-1 items-end justify-center px-px hover:bg-panel2"
        >
          {point.tokens > 0 && (
            <div
              className="w-full max-w-6 rounded-t bg-info/70 group-hover:bg-info"
              style={{ height: `max(2px, ${(point.tokens / most) * 100}%)` }}
            />
          )}
          <div
            className={cn(
              'pointer-events-none absolute bottom-full z-10 mb-1 hidden whitespace-nowrap rounded border border-line2 bg-panel px-2 py-1 text-[10.5px] text-fg shadow group-hover:block',
              i < points.length / 2 ? 'left-0' : 'right-0',
            )}
          >
            {t('usage.day', { date: point.date, tokens: formatTokens(point.tokens), runs: point.runs })}
          </div>
        </div>
      ))}
    </div>
  )
}
