import { useMutation, useQuery } from '@tanstack/react-query'
import { CheckCircle2, Download, Loader2, RefreshCw } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { reopenGuide } from '../lib/guide'
import { useI18n } from '../lib/i18n'
import { desktopApi } from '../lib/desktop'
import { isDesktopRuntime } from '../components/app-topbar'
import { useInstallUpdate, useUpdateProgress } from '../components/update-progress'
import { Button } from '../components/ui/button'

const repoURL = 'https://github.com/OpenSlash/tandemesh'

export default function SettingsAboutPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const desktop = isDesktopRuntime()
  const logs = useMutation({ mutationFn: desktopApi.openLogs })

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-xl font-semibold tracking-tight">{t('settings.about')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('settings.aboutHint')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('about.version')}</h2>
        <p className="mt-1 font-mono text-sm">{__APP_VERSION__}</p>
      </section>

      <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('about.updates')}</h2>
        {desktop ? <DesktopUpdates /> : <p className="mt-1 text-sm text-muted">{t('about.webHint')}</p>}
      </section>

      <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('about.help')}</h2>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            onClick={() => {
              reopenGuide()
              navigate('/tasks')
            }}
          >
            {t('about.guide')}
          </Button>
          <Button asChild size="sm">
            <a href={`${repoURL}/tree/main/docs`} target="_blank" rel="noreferrer">{t('about.docs')}</a>
          </Button>
          <Button asChild size="sm">
            <a href={`${repoURL}/issues`} target="_blank" rel="noreferrer">{t('about.feedback')}</a>
          </Button>
          {desktop && (
            <Button size="sm" disabled={logs.isPending} onClick={() => logs.mutate()}>
              {t('about.logs')}
            </Button>
          )}
        </div>
        {logs.error && <p className="mt-2 text-sm text-err">{logs.error.message}</p>}
      </section>
    </div>
  )
}

function DesktopUpdates() {
  const { t } = useI18n()
  // Shares its cache with the sidebar badge, so a check here updates both.
  const check = useQuery({ queryKey: ['desktop-update'], queryFn: desktopApi.checkUpdate, retry: false })
  const install = useInstallUpdate()
  const { progress, underWay } = useUpdateProgress()
  const busy = install.isPending || underWay
  const status = check.data

  if (status && !status.supported) {
    return <p className="mt-1 text-sm text-muted">{t('about.unsupported')}</p>
  }
  return (
    <div className="mt-2 flex flex-col gap-3">
      <div className="flex items-center gap-3">
        <Button variant="secondary" size="sm" disabled={check.isFetching || busy} onClick={() => void check.refetch()}>
          {check.isFetching ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
          {check.isFetching ? t('about.checking') : t('about.check')}
        </Button>
        {!check.isFetching && status && !status.available && (
          <span className="inline-flex items-center gap-1 text-sm text-ok">
            <CheckCircle2 className="h-3.5 w-3.5" /> {t('about.upToDate')}
          </span>
        )}
        {check.error && <span className="text-sm text-err">{t('about.failed', { error: check.error.message })}</span>}
      </div>
      {status?.available && (
        <div className="rounded-md border border-accent2/40 bg-accent2/5 p-3">
          <p className="text-base font-medium">{t('about.available', { version: status.available })}</p>
          {status.notes && <p className="mt-1 whitespace-pre-wrap break-words text-sm text-muted">{status.notes}</p>}
          <Button className="mt-2" variant="primary" size="sm" disabled={busy} onClick={() => install.mutate()}>
            {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
            {!busy ? t('about.install') : progress?.phase === 'restarting' ? t('about.restarting') : t('about.installing')}
          </Button>
          {install.error && <p className="mt-2 text-sm text-err">{install.error.message}</p>}
        </div>
      )}
    </div>
  )
}
