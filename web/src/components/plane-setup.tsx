import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { CheckCircle2, Cloud, Laptop, Loader2 } from 'lucide-react'
import { desktopApi, type DesktopPlane, type DesktopPlaneInput } from '../lib/desktop'
import { ApiError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Input } from './ui/input'

/**
 * Chooses where the desktop's plane runs: on this computer, or on a LAN
 * server or in the cloud. Applying it reloads the page against the new plane.
 */
export function PlaneForm({ current, submitLabel }: { current?: DesktopPlane; submitLabel?: string }) {
  const { t } = useI18n()
  const [mode, setMode] = useState<'local' | 'remote'>(current?.mode ?? 'local')
  const [url, setUrl] = useState(current?.mode === 'remote' ? (current.url ?? '') : '')
  const [credential, setCredential] = useState('')
  // Leaving the local plane offers to bring its data along.
  const canMigrate = current?.mode === 'local' && current.configured
  const [migrate, setMigrate] = useState(true)
  const [history, setHistory] = useState(false)
  const input: DesktopPlaneInput = mode === 'local' ? { mode } : { mode, url: url.trim(), credential }
  const keepsCredential = current?.mode === 'remote' && url.trim() === current.url

  const test = useMutation({ mutationFn: () => desktopApi.testPlane(input) })
  const apply = useMutation({
    mutationFn: () =>
      desktopApi.setPlane(mode === 'remote' && canMigrate ? { ...input, migrate, history: migrate && history } : input),
    // Every cached query belongs to the old plane.
    onSuccess: () => window.location.assign('/'),
  })
  const failure = (error: unknown) =>
    error instanceof ApiError && error.status === 401 ? t('plane.badCredential') : error instanceof Error ? error.message : ''
  const unchanged = mode === current?.mode && (mode === 'local' || (keepsCredential && !credential))

  const option = (value: 'local' | 'remote', Icon: typeof Laptop) => (
    <button
      type="button"
      onClick={() => {
        setMode(value)
        test.reset()
      }}
      className={cn(
        'flex flex-1 flex-col items-start gap-1.5 rounded-lg border p-3 text-left transition-colors',
        mode === value ? 'border-accent bg-accent/5' : 'border-line hover:bg-panel2/60',
      )}
    >
      <span className="flex items-center gap-1.5 text-[13px] font-medium">
        <Icon className="h-4 w-4 text-muted" />
        {t(`plane.${value}`)}
      </span>
      <span className="text-[11.5px] leading-5 text-muted">{t(`plane.${value}Hint`)}</span>
    </button>
  )

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault()
        apply.mutate()
      }}
    >
      <div className="flex gap-2">
        {option('local', Laptop)}
        {option('remote', Cloud)}
      </div>

      {mode === 'remote' && (
        <div className="flex flex-col gap-2 rounded-lg border border-line bg-panel/40 p-3">
          <label className="text-[11.5px] text-muted">
            {t('plane.url')}
            <Input
              className="mt-1"
              value={url}
              onChange={(e) => {
                setUrl(e.target.value)
                test.reset()
              }}
              placeholder="https://plane.example.com"
              autoFocus
            />
          </label>
          <label className="text-[11.5px] text-muted">
            {t('plane.credential')}
            <Input
              className="mt-1"
              type="password"
              value={credential}
              onChange={(e) => {
                setCredential(e.target.value)
                test.reset()
              }}
              placeholder={keepsCredential ? t('plane.credentialKept') : ''}
            />
          </label>
          <p className="text-[11px] leading-5 text-muted">{t('plane.credentialHint')}</p>
          {canMigrate && (
            <div className="flex flex-col gap-1 border-t border-line pt-2 text-[12px]">
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={migrate} onChange={(e) => setMigrate(e.target.checked)} />
                {t('plane.migrate')}
              </label>
              <label className={cn('flex items-center gap-2 pl-5', !migrate && 'opacity-50')}>
                <input type="checkbox" checked={history} disabled={!migrate} onChange={(e) => setHistory(e.target.checked)} />
                {t('plane.migrateHistory')}
              </label>
              <p className="pl-5 text-[11px] leading-5 text-muted">{t('plane.migrateHint')}</p>
            </div>
          )}
          <div className="flex items-center gap-2">
            <Button type="button" size="sm" disabled={!url.trim() || test.isPending} onClick={() => test.mutate()}>
              {test.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              {t('plane.test')}
            </Button>
            {test.data && (
              <span className="inline-flex items-center gap-1 text-[11.5px] text-ok">
                <CheckCircle2 className="h-3.5 w-3.5" />
                {t('plane.reachable', { version: test.data.version })}
              </span>
            )}
            {test.error && <span className="text-[11.5px] text-err">{failure(test.error)}</span>}
          </div>
        </div>
      )}

      <p className="text-[11px] leading-5 text-muted">{t(mode === 'remote' ? 'plane.remoteNote' : 'plane.localNote')}</p>
      <div className="flex items-center justify-end gap-2">
        {apply.error && <span className="mr-auto text-[11.5px] text-err">{failure(apply.error)}</span>}
        <Button
          type="submit"
          variant="primary"
          size="sm"
          disabled={apply.isPending || unchanged || (mode === 'remote' && !url.trim())}
        >
          {apply.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          {apply.isPending && mode === 'remote' && canMigrate && migrate ? t('plane.migrating') : (submitLabel ?? t('plane.apply'))}
        </Button>
      </div>
    </form>
  )
}

/** First launch of the desktop app: where should the plane run? */
export function PlaneOnboarding({ current, error }: { current?: DesktopPlane; error?: boolean }) {
  const { t } = useI18n()
  return (
    <div className="flex h-full items-center justify-center overflow-y-auto bg-bg p-6">
      <div className="w-[560px] max-w-full rounded-xl border border-line bg-panel/60 p-6">
        <h1 className="text-[17px] font-semibold tracking-tight">{t(error ? 'plane.unreachableTitle' : 'plane.welcome')}</h1>
        <p className="mt-1 text-[12px] leading-5 text-muted">
          {error ? t('plane.unreachableHint', { url: current?.url ?? '' }) : t('plane.welcomeHint')}
        </p>
        <div className="mt-4">
          <PlaneForm current={error ? current : undefined} submitLabel={error ? undefined : t('plane.start')} />
        </div>
      </div>
    </div>
  )
}
