import { useEffect, useState } from 'react'
import { formatAgo, formatDateTime } from '../lib/i18n'

/** How long ago something was, with the exact time on hover. */
export function Ago({ at, className }: { at: string | number; className?: string }) {
  const [, tick] = useState(0)
  useEffect(() => {
    const timer = window.setInterval(() => tick((n) => n + 1), 60_000)
    return () => window.clearInterval(timer)
  }, [])
  return (
    <time dateTime={new Date(at).toISOString()} title={formatDateTime(at)} className={className}>
      {formatAgo(at)}
    </time>
  )
}
