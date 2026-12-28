import { useEffect, useRef, useState, type RefObject } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ArrowLeft, ExternalLink, Globe, Loader2, MousePointerClick, RefreshCw, Smartphone, X } from 'lucide-react'
import { api, type LocalPort, type PreviewSource } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { parsePreviewTarget, pickedName, previewHost, readPreviewMessage, type PickedElement } from '../lib/preview'
import { cn } from '../lib/utils'
import { isDesktopRuntime } from './app-topbar'
import { Button } from './ui/button'
import { Input } from './ui/input'

type Target = { port: number; path: string }

/** Takes what should change about an element. False when it could not be taken. */
export type OnPick = (wish: string, port: number, element: PickedElement) => boolean

/**
 * Shows a dev server that runs on the session's machine: pick one of the
 * ports programs listen on there, and it opens here through the plane.
 */
export function PreviewPanel({ source, id, onHide, onPick, pickTarget = 'chat' }: {
  source: PreviewSource
  id: string
  onHide?: () => void
  /** Lets the person point at an element and say what to change. */
  onPick?: OnPick
  /** Where that goes, to name it. */
  pickTarget?: 'chat' | 'terminal'
}) {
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
  const frame = useRef<HTMLIFrameElement>(null)
  const pick = usePick(frame, shown?.url)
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
          {onPick && (
            <Button size="sm" variant="ghost" type="button" aria-pressed={pick.picking} className={pick.picking ? 'bg-panel2 text-fg' : undefined} title={t('preview.pick')} aria-label={t('preview.pick')} onClick={() => (pick.picking ? pick.clear() : pick.start())}>
              <MousePointerClick className="h-3.5 w-3.5" />
            </Button>
          )}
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
          <iframe ref={frame} key={shown.url} src={shown.url} title={t('preview.title')} referrerPolicy="no-referrer"
            sandbox="allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads"
            className={cn('h-full border-0 bg-white', phone ? 'w-[390px] max-w-full' : 'w-full')} />
        </div>
        {onPick && <PickBar key={pick.count} pick={pick} target={pickTarget} onSend={(wish, element) => onPick(wish, shown.port, element)} />}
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

// How long a page has to answer that it can be picked from.
const PICK_ANSWER = 2000

function usePick(frame: RefObject<HTMLIFrameElement | null>, url?: string) {
  const [picking, setPicking] = useState(false)
  const [element, setElement] = useState<PickedElement>()
  const [silent, setSilent] = useState(false)
  const [count, setCount] = useState(0)
  const wanted = useRef(false)
  const timer = useRef(0)
  const origin = url && new URL(url).origin
  const tell = (on: boolean) => {
    if (origin) frame.current?.contentWindow?.postMessage({ tandemesh: 'pick', on }, origin)
  }
  const want = (on: boolean) => {
    wanted.current = on
    setPicking(on)
    window.clearTimeout(timer.current)
    if (on) timer.current = window.setTimeout(() => {
      tell(false) // it may still start late, and take the next click
      want(false)
      setSilent(true)
    }, PICK_ANSWER)
  }
  const reset = (on: boolean) => {
    want(on)
    setElement(undefined)
    setSilent(false)
    setCount((n) => n + 1)
  }
  useEffect(() => {
    reset(false)
    const listen = (event: MessageEvent) => {
      if (event.source !== frame.current?.contentWindow || event.origin !== origin) return
      const message = readPreviewMessage(event.data)
      if (!message) return
      if (message.event === 'ready') {
        if (wanted.current) tell(true) // the page was loaded anew
      } else if (message.event === 'picking') window.clearTimeout(timer.current)
      else if (wanted.current) {
        // Only while asked for: a page may send this whenever it likes.
        want(false)
        if (message.event === 'picked') setElement(message.element)
      }
    }
    window.addEventListener('message', listen)
    return () => {
      window.removeEventListener('message', listen)
      window.clearTimeout(timer.current)
    }
    // One listener per page shown; what it calls only touches refs and state.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [origin, url])
  const clear = () => { reset(false); tell(false) }
  // The page hears Esc itself once it has the keyboard; until then this does.
  useEffect(() => {
    if (!picking) return
    const stop = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      event.stopPropagation()
      clear()
    }
    window.addEventListener('keydown', stop, true)
    return () => window.removeEventListener('keydown', stop, true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [picking, origin])
  return { picking, element, silent, count, start: () => { reset(true); tell(true) }, clear }
}

/** Under the page: what to do now, or the element and what to change about it. */
function PickBar({ pick, target, onSend }: { pick: ReturnType<typeof usePick>; target: 'chat' | 'terminal'; onSend: (wish: string, element: PickedElement) => boolean }) {
  const { t } = useI18n()
  const [wish, setWish] = useState('')
  const [sent, setSent] = useState<boolean>()
  const { element } = pick
  if (!element) {
    if (!pick.picking && !pick.silent) return null
    return <p role="status" className="shrink-0 border-t border-line px-3 py-2 text-sm text-muted">{t(pick.picking ? 'preview.pickHint' : 'preview.pickSilent')}</p>
  }
  const { tag, words } = pickedName(element)
  return (
    <form className="shrink-0 space-y-2 border-t border-line px-3 py-2" onSubmit={(event) => {
      event.preventDefault()
      if (!wish.trim()) return
      const taken = onSend(wish, element)
      setSent(taken)
      if (taken) setWish('')
    }}>
      <div className="flex items-center gap-2 text-sm">
        <span className="shrink-0 font-mono text-xs text-muted">{tag}</span>
        <span className="min-w-0 flex-1 truncate">{words}</span>
        <Button size="icon-xs" variant="ghost" type="button" title={t('preview.pickClear')} aria-label={t('preview.pickClear')} onClick={pick.clear}><X className="h-3 w-3" /></Button>
      </div>
      <div className="flex gap-2">
        <Input autoFocus className="h-8 min-w-0 flex-1" value={wish} placeholder={t('preview.pickWish')} aria-label={t('preview.pickWish')} onChange={(event) => { setWish(event.target.value); setSent(undefined) }} />
        <Button size="sm" type="submit" variant="primary" className="h-8" disabled={!wish.trim()}>{t(target === 'chat' ? 'preview.pickToChat' : 'preview.pickToTerminal')}</Button>
      </div>
      {sent !== undefined && (
        <p role="status" className={cn('text-xs', sent ? 'text-muted' : 'text-err')}>
          {t(!sent ? 'preview.pickNoControl' : target === 'chat' ? 'preview.pickedChat' : 'preview.pickedTerminal')}
        </p>
      )}
    </form>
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
