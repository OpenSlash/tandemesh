import { useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Loader2, Lock } from 'lucide-react'
import { TranscriptBlocks } from '../components/transcript'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { transcriptEntries } from '../lib/transcript'

export default function SharedSessionPage() {
  const { t } = useI18n()
  const { token = '' } = useParams()
  const { data, isLoading, error } = useQuery({
    queryKey: ['shared-session', token],
    queryFn: () => api.sharedSession(token),
    retry: false,
  })
  const messages = transcriptEntries(data?.messages ?? []).filter((entry) => entry.kind !== 'status')

  return (
    <div className="mx-auto flex min-h-screen max-w-[860px] flex-col gap-4 px-4 py-6">
      <header className="border-b border-line pb-3">
        <div className="flex items-center gap-2 text-xs text-muted">
          <Lock className="h-3 w-3" /> {t('shared.readOnly')}
        </div>
        <h1 className="mt-1 text-xl font-semibold tracking-tight">{data?.session.title ?? t('shared.title')}</h1>
        {data?.session.repo && <p className="mt-0.5 text-xs text-muted">{data.session.repo}</p>}
      </header>

      {isLoading && (
        <div className="flex items-center gap-2 text-sm text-muted">
          <Loader2 className="h-3.5 w-3.5 animate-spin" /> {t('shared.loading')}
        </div>
      )}
      {error && (
        <div className="rounded-md border border-err/30 bg-err/5 p-3 text-sm text-err">
          {error instanceof Error ? error.message : t('shared.invalid')}
        </div>
      )}

      {data && <TranscriptBlocks messages={messages} />}
    </div>
  )
}
