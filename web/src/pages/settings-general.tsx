import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { isDesktopRuntime } from '../components/app-topbar'
import { Switch } from '../components/ui/switch'
import { SystemAlertsToggle, systemAlertsSupported } from '../components/work-overview'
import { desktopApi } from '../lib/desktop'
import { readLayout, saveLayout, type DirectLayout as Layout } from '../lib/direct-tabs'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

export default function SettingsGeneralPage() {
  const { t } = useI18n()
  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-xl font-semibold tracking-tight">{t('settings.general')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('settings.generalHint')}</p>
      <div className="mt-5 flex flex-col gap-4">
        <DirectLayout />
        {isDesktopRuntime() && <Autostart />}
        {systemAlertsSupported && (
          <Row title={t('work.alerts')} hint={t('settings.alertsHint')}>
            <SystemAlertsToggle />
          </Row>
        )}
      </div>
    </div>
  )
}

function DirectLayout() {
  const { t } = useI18n()
  const [layout, setLayout] = useState(readLayout)
  const choose = (next: Layout) => {
    saveLayout(next)
    setLayout(next)
  }
  return (
    <Row title={t('settings.directLayout')} hint={t('settings.directLayoutHint')}>
      <div role="group" aria-label={t('settings.directLayout')} className="flex shrink-0 rounded-md border border-line p-0.5 text-sm">
        {(['list', 'tabs'] as const).map((value) => (
          <button
            key={value}
            type="button"
            aria-pressed={layout === value}
            onClick={() => choose(value)}
            className={cn('rounded px-2.5 py-1', layout === value ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg')}
          >
            {t(`settings.directLayout.${value}`)}
          </button>
        ))}
      </div>
    </Row>
  )
}

function Autostart() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const status = useQuery({ queryKey: ['desktop-autostart'], queryFn: desktopApi.autostart })
  const change = useMutation({
    mutationFn: desktopApi.setAutostart,
    onSuccess: (next) => qc.setQueryData(['desktop-autostart'], next),
  })
  const error = change.error ?? status.error
  return (
    <Row title={t('settings.autostart')} hint={t('settings.autostartHint')} error={error?.message}>
      <Switch
        checked={status.data?.enabled ?? false}
        disabled={!status.data || change.isPending}
        onChange={(on) => change.mutate(on)}
        aria-label={t('settings.autostart')}
      />
    </Row>
  )
}

function Row({ title, hint, error, children }: { title: string; hint: string; error?: string; children: ReactNode }) {
  return (
    <section className="flex items-center justify-between gap-6 rounded-lg border border-line bg-panel/40 p-4">
      <div className="min-w-0">
        <h2 className="text-base font-medium">{title}</h2>
        <p className="mt-1 text-sm text-muted">{hint}</p>
        {error && <p className="mt-1 text-sm text-err">{error}</p>}
      </div>
      {children}
    </section>
  )
}
