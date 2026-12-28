import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { isDesktopRuntime } from '../components/app-topbar'
import { Switch } from '../components/ui/switch'
import { Segmented } from '../components/ui/segmented'
import { SystemAlertsToggle, systemAlertsSupported } from '../components/work-overview'
import { desktopApi } from '../lib/desktop'
import { readLayout, saveLayout, type DirectLayout as Layout } from '../lib/direct-tabs'
import { useI18n } from '../lib/i18n'

export default function SettingsGeneralPage() {
  const { t } = useI18n()
  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-xl font-semibold tracking-tight">{t('settings.general')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('settings.generalHint')}</p>
      <div className="mt-5 flex flex-col gap-4">
        <DirectLayout />
        {isDesktopRuntime() && <Autostart />}
        {isDesktopRuntime() && <TerminalsOnQuit />}
        {isDesktopRuntime() ? <DesktopAlerts /> : systemAlertsSupported && (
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
      <Segmented
        label={t('settings.directLayout')}
        value={layout}
        onChange={choose}
        options={(['list', 'tabs'] as const).map((value) => ({ value, label: t(`settings.directLayout.${value}`) }))}
      />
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

const ALERT_PARTS = ['sound', 'done', 'titles'] as const

function DesktopAlerts() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const key = ['desktop-alerts']
  const status = useQuery({ queryKey: key, queryFn: desktopApi.alerts })
  const change = useMutation({
    mutationFn: desktopApi.setAlerts,
    onSuccess: (next) => qc.setQueryData(key, next),
  })
  const alerts = status.data
  const error = (change.error ?? status.error)?.message
    ?? (alerts?.enabled && alerts.permission !== 'allowed' ? t(`settings.alerts.${alerts.permission}`) : undefined)
  return (
    <section className="rounded-lg border border-line bg-panel/40">
      <RowBody title={t('work.alerts')} hint={t('settings.alertsHint')} error={error}>
        <Switch
          checked={alerts?.enabled ?? false}
          disabled={!alerts || change.isPending}
          onChange={(enabled) => alerts && change.mutate({ ...alerts, enabled })}
          aria-label={t('work.alerts')}
        />
      </RowBody>
      {alerts?.enabled && ALERT_PARTS.map((part) => (
        <div key={part} className="flex items-center justify-between gap-6 border-t border-line px-4 py-3">
          <div className="min-w-0">
            <h3 className="text-base">{t(`settings.alerts.${part}`)}</h3>
            <p className="mt-0.5 text-sm text-muted">{t(`settings.alerts.${part}Hint`)}</p>
          </div>
          <Switch
            checked={alerts[part]}
            disabled={change.isPending}
            onChange={(on) => change.mutate({ ...alerts, [part]: on })}
            aria-label={t(`settings.alerts.${part}`)}
          />
        </div>
      ))}
    </section>
  )
}

function TerminalsOnQuit() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const key = ['desktop-terminals-on-quit']
  const status = useQuery({ queryKey: key, queryFn: desktopApi.terminalsOnQuit })
  const change = useMutation({
    mutationFn: desktopApi.setTerminalsOnQuit,
    scope: { id: 'desktop-terminals-on-quit' }, // one after the other, so the last choice stays
    onSuccess: (next) => qc.setQueryData(key, next),
  })
  const error = change.error ?? status.error
  return (
    <Row title={t('settings.terminalsOnQuit')} hint={t('settings.terminalsOnQuitHint')} error={error?.message}>
      <Segmented
        label={t('settings.terminalsOnQuit')}
        value={status.data?.mode ?? ''}
        onChange={(mode) => change.mutate(mode)}
        options={(['ask', 'keep', 'end'] as const).map((value) => ({ value, label: t(`settings.terminalsOnQuit.${value}`) }))}
      />
    </Row>
  )
}

interface RowProps { title: string; hint: string; error?: string; children: ReactNode }

function Row(props: RowProps) {
  return <section className="rounded-lg border border-line bg-panel/40"><RowBody {...props} /></section>
}

function RowBody({ title, hint, error, children }: RowProps) {
  return (
    <div className="flex items-center justify-between gap-6 p-4">
      <div className="min-w-0">
        <h2 className="text-base font-medium">{title}</h2>
        <p className="mt-1 text-sm text-muted">{hint}</p>
        {error && <p className="mt-1 text-sm text-err">{error}</p>}
      </div>
      {children}
    </div>
  )
}
