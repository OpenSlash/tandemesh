import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ArrowLeft, ExternalLink, Globe, Loader2, RefreshCw, Smartphone, X } from 'lucide-react'
import { api, type LocalPort, type PreviewSource } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { parsePreviewTarget, previewHost } from '../lib/preview'
import { cn } from '../lib/utils'
import { isDesktopRuntime } from './app-topbar'
import { Button } from './ui/button'
import { Input } from './ui/input'

type Target = { port: number; path: string }

/**
 * Shows a dev server that runs on the session's machine: pick one of the
 * ports programs listen on there, and it opens here through the plane.
 */
export function PreviewPanel({ source, id, onHide }: { source: PreviewSource; id: string; onHide?: () => void }) {
  const { t } = useI18n()
  const [typed, setTyped] = useState('')
  const [shown, setShown] = useState<Target & { url: string }>()
  const [address, setAddress] = useState('')
  const [phone, setPhone] = useState(false)
  const desktop = isDesktopRuntime()
  const { data: plane, isPending: planePending } = useQuery({ queryKey: ['desktop-plane'], queryFn: desktopApi.plane, enabled: desktop })
  const host = desktop && planePending ? undefined : previewHost(window.location, plane)
  const { data, isFetching, error, refetch } = useQuery({
    queryKey: ['preview-ports', source, id],
    queryFn: () => api.localPorts(source, id),
    enabled: !shown && !!host,
    refetchOnWindowFocus: false,
    retry: false,
    refetchInterval: (query) => (query.state.error ? false : 10000),
  })
  const here = data?.items.filter((item) => item.here) ?? []
  const others = data?.items.filter((item) => !item.here) ?? []

  const link = async ({ port, path }: Target) => {
    const opened = await api.openPreview(source, id, port, path)
    return `${host!.protocol}//${host!.hostname}:${opened.listenPort}${opened.path}`
  }
  const outside = async (target: Target) => {
    // A tab opened after waiting would be blocked as a popup.
    const tab = desktop ? null : window.open('', '_blank')
    if (tab) tab.opener = null
    try {
      const url = await link(target)
      if (tab) tab.location.replace(url)
      else await desktopApi.openUrl(url)
    } catch (reason) {
      tab?.close()
      throw reason
    }
  }
  const show = useMutation({
    mutationFn: async (target: Target) => {
      if (host?.foreign) return outside(target)
      const url = await link(target)
      setShown({ ...target, url })
      setAddress(`localhost:${target.port}${target.path}`)
    },
  })
  const openOutside = useMutation({ mutationFn: outside })
  const failure = show.error ?? openOutside.error
  const target = parsePreviewTarget(typed)
  const next = parsePreviewTarget(address)

  if (shown) {
    return (
      <div className="flex h-full min-h-0 flex-1 flex-col">
        <form className="flex h-11 shrink-0 items-center gap-1 border-b border-line px-3" onSubmit={(event) => { event.preventDefault(); if (next) show.mutate(next) }}>
          <Button size="sm" variant="ghost" type="button" title={t('preview.ports')} aria-label={t('preview.ports')} onClick={() => { setShown(undefined); show.reset(); openOutside.reset() }}>
            <ArrowLeft className="h-3.5 w-3.5" />
          </Button>
          <Input className="h-7 min-w-0 flex-1 font-mono text-xs" value={address} spellCheck={false} aria-label={t('preview.address')} aria-invalid={!next} onChange={(event) => setAddress(event.target.value)} />
          <Button size="sm" variant="ghost" type="submit" disabled={!next || show.isPending} title={t('files.refresh')} aria-label={t('files.refresh')}>
            <RefreshCw className={cn('h-3.5 w-3.5', show.isPending && 'animate-spin')} />
          </Button>
          <Button size="sm" variant="ghost" type="button" aria-pressed={phone} className={phone ? 'bg-panel2 text-fg' : undefined} title={t('preview.phone')} aria-label={t('preview.phone')} onClick={() => setPhone(!phone)}>
            <Smartphone className="h-3.5 w-3.5" />
          </Button>
          <Button size="sm" variant="ghost" type="button" disabled={!next || openOutside.isPending} title={t('preview.browser')} aria-label={t('preview.browser')} onClick={() => next && openOutside.mutate(next)}>
            <ExternalLink className="h-3.5 w-3.5" />
          </Button>
          {onHide && (
            <Button size="sm" variant="ghost" type="button" title={t('preview.hide')} aria-label={t('preview.hide')} onClick={onHide}>
              <X className="h-3.5 w-3.5" />
            </Button>
          )}
        </form>
        {failure && <p role="alert" className="border-b border-line px-3 py-2 text-sm text-err">{errorMessage(failure)}</p>}
        <div className="flex min-h-0 flex-1 justify-center bg-panel2">
          {/* The page may do what a page does, but not navigate the panel away. */}
          <iframe key={shown.url} src={shown.url} title={t('preview.title')} referrerPolicy="no-referrer"
            sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads"
            className={cn('h-full border-0 bg-white', phone ? 'w-[390px] max-w-full' : 'w-full')} />
        </div>
      </div>
    )
  }
  return (
    <div className="flex h-full min-h-0 flex-1 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-line px-3">
        <div className="min-w-0 flex-1 text-base font-medium">{t('preview.title')}</div>
        <Button size="sm" variant="ghost" title={t('files.refresh')} aria-label={t('files.refresh')} disabled={!host} onClick={() => void refetch()}>
          <RefreshCw className={cn('h-3.5 w-3.5', isFetching && 'animate-spin')} />
        </Button>
        {onHide && (
          <Button size="sm" variant="ghost" title={t('preview.hide')} aria-label={t('preview.hide')} onClick={onHide}>
            <X className="h-3.5 w-3.5" />
          </Button>
        )}
      </div>
      <div className="min-h-0 flex-1 space-y-4 overflow-auto p-3 text-sm">
        {!host ? (
          !(desktop && planePending) && <p className="text-muted">{t('preview.unreachable')}</p>
        ) : (
          <>
            <p className="text-muted">{t(host.foreign ? 'preview.introBrowser' : 'preview.intro')}</p>
            <form className="flex gap-2" onSubmit={(event) => { event.preventDefault(); if (target) show.mutate(target) }}>
              <Input className="min-w-0 flex-1 font-mono" value={typed} placeholder="localhost:3000" spellCheck={false} aria-label={t('preview.address')} onChange={(event) => setTyped(event.target.value)} />
              <Button type="submit" variant="outline" disabled={!target || show.isPending}>{t('preview.open')}</Button>
            </form>
            {(failure || error) && <p role="alert" className="text-err">{errorMessage(failure ?? error)}</p>}
            {!data ? !error && <Loader2 className="h-4 w-4 animate-spin text-muted" /> : (
              <>
                {here.length > 0 ? <PortList items={here} disabled={show.isPending} onPick={(port) => show.mutate({ port, path: '/' })} /> : <p className="text-muted">{t('preview.none')}</p>}
                {others.length > 0 && (
                  <details>
                    <summary className="cursor-pointer text-muted hover:text-fg">{t('preview.others', { count: others.length })}</summary>
                    <div className="mt-2"><PortList items={others} disabled={show.isPending} onPick={(port) => show.mutate({ port, path: '/' })} /></div>
                  </details>
                )}
              </>
            )}
          </>
        )}
      </div>
    </div>
  )
}

function PortList({ items, disabled, onPick }: { items: LocalPort[]; disabled: boolean; onPick: (port: number) => void }) {
  return (
    <ul className="space-y-1">
      {items.map((item) => (
        <li key={item.port}>
          <button type="button" disabled={disabled} onClick={() => onPick(item.port)}
            className="flex w-full items-center gap-2 rounded-lg border border-line px-3 py-2 text-left hover:bg-panel2 disabled:opacity-60">
            <Globe className="h-3.5 w-3.5 shrink-0 text-muted" />
            <span className="font-mono">localhost:{item.port}</span>
            <span className="ml-auto truncate text-xs text-muted">{item.process}</span>
          </button>
        </li>
      ))}
    </ul>
  )
}
