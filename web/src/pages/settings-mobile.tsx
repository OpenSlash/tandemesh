import { useEffect, useMemo, useState } from 'react'
import QRCode from 'qrcode'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, ExternalLink, Loader2, Network, Smartphone, Trash2 } from 'lucide-react'
import { api, type MobileDevice, type MobileHost, type TailscaleStatus } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { useI18n } from '../lib/i18n'
import { Button } from '../components/ui/button'

function formatWhen(value: number) {
  return value ? new Date(value).toLocaleString() : '—'
}

// Shows the embedded tailnet node. Members without the admin role get 403
// and see nothing: the login URL would join the node to their tailnet.
function TailscaleSection() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const inDesktop = Boolean((window as unknown as { wails?: unknown }).wails)
  // Only a plane this desktop runs itself can be switched from here.
  const { data: desktopPlane } = useQuery({
    queryKey: ['desktop-plane'],
    queryFn: desktopApi.plane,
    enabled: inDesktop,
  })
  const switchable = desktopPlane?.mode === 'local' && desktopPlane.switchable
  const [controlUrl, setControlUrl] = useState<string | null>(null)
  const toggle = useMutation({
    mutationFn: (enabled: boolean) =>
      desktopApi.setTailscale({ enabled, controlUrl: (controlUrl ?? desktopPlane?.tailscale?.controlUrl ?? '').trim() }),
    onSuccess: (plane) => {
      qc.setQueryData(['desktop-plane'], plane)
      void qc.invalidateQueries({ queryKey: ['tailscale'] })
    },
  })
  const { data, isError } = useQuery({
    queryKey: ['tailscale'],
    queryFn: api.tailscale,
    // Poll while waiting on a login so the card turns green on its own.
    refetchInterval: (query) => {
      const state = (query.state.data as TailscaleStatus | undefined)?.state
      return state === 'starting' || state === 'needs_login' ? 3000 : false
    },
  })
  if (isError || !data) return null
  return (
    <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
      <h2 className="flex items-center gap-2 text-[13px] font-medium">
        <Network className="h-3.5 w-3.5 text-muted" />
        {t('tailscale.title')}
      </h2>
      <p className="mt-0.5 text-[11.5px] text-muted">{t('tailscale.hint')}</p>
      <div className="mt-3 text-[11.5px]">
        {switchable && (
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <Button
              variant={desktopPlane?.tailscale?.enabled ? 'secondary' : 'primary'}
              size="sm"
              disabled={toggle.isPending}
              onClick={() => toggle.mutate(!desktopPlane?.tailscale?.enabled)}
            >
              {toggle.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
              {desktopPlane?.tailscale?.enabled ? t('tailscale.turnOff') : t('tailscale.turnOn')}
            </Button>
            {!desktopPlane?.tailscale?.enabled && (
              <input
                className="min-w-[240px] flex-1 rounded-md border border-line bg-panel px-2 py-1 font-mono text-[11px]"
                placeholder={t('tailscale.controlPlaceholder')}
                value={controlUrl ?? desktopPlane?.tailscale?.controlUrl ?? ''}
                onChange={(event) => setControlUrl(event.target.value)}
              />
            )}
            <p className="w-full text-[10.5px] text-muted">{t('tailscale.restartHint')}</p>
            {toggle.error && <p className="w-full text-[11px] text-err">{String(toggle.error.message)}</p>}
          </div>
        )}
        {data.state === 'off' && !switchable && <p className="text-muted">{t('tailscale.off')}</p>}
        {data.state === 'starting' && <p className="text-muted">{t('tailscale.starting')}</p>}
        {data.state === 'error' && <p className="text-err">{t('tailscale.error', { error: data.error ?? '' })}</p>}
        {data.state === 'needs_login' && (
          <div className="flex items-center gap-3">
            <p className="text-muted">{t('tailscale.needsLogin')}</p>
            {data.loginUrl && (
              <a
                className="inline-flex items-center gap-1 text-[11.5px] text-accent2 hover:underline"
                href={data.loginUrl}
                target="_blank"
                rel="noreferrer"
              >
                <ExternalLink className="h-3.5 w-3.5" />
                {t('tailscale.signIn')}
              </a>
            )}
          </div>
        )}
        {data.state === 'running' && (
          <div>
            <p className="text-ok">
              {t('tailscale.running')}
              {data.dnsName ? ` · ${data.dnsName}` : ''}
            </p>
            {(data.urls ?? []).map((url) => (
              <p key={url} className="mt-1 font-mono text-[11px] text-muted">{url}</p>
            ))}
          </div>
        )}
        {data.state !== 'off' && data.controlUrl && (
          <p className="mt-2 text-[10.5px] text-muted">{t('tailscale.control', { url: data.controlUrl })}</p>
        )}
      </div>
    </section>
  )
}

export default function SettingsMobilePage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [pairing, setPairing] = useState<{
    code: string
    expiresAt: number
    hosts: MobileHost[]
    fallbackHost: string
  } | null>(null)
  const [selectedHost, setSelectedHost] = useState('')
  const [copied, setCopied] = useState(false)
  const [qr, setQr] = useState('')
  const [qrError, setQrError] = useState('')
  const [remaining, setRemaining] = useState(0)

  const { data: devicesData, isLoading } = useQuery({
    queryKey: ['mobile-devices'],
    queryFn: api.mobileDevices,
  })
  const devices = devicesData?.items ?? []

  const createPairing = useMutation({
    mutationFn: () => api.createMobilePairing(),
    onSuccess: (result) => {
      const fallbackHost = window.location.origin
      const hosts = result.hosts?.length
        ? result.hosts
        : [
            {
              url: fallbackHost,
              host: window.location.hostname,
              kind: 'local',
              name: 'This device',
              port: window.location.port,
            },
          ]
      setPairing({ ...result, hosts, fallbackHost })
      setSelectedHost(hosts[0]?.url ?? fallbackHost)
      setCopied(false)
    },
  })

  const revoke = useMutation({
    mutationFn: (id: string) => api.revokeMobileDevice(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['mobile-devices'] }),
  })

  const deepLink = useMemo(() => {
    if (!pairing) return ''
    const host = selectedHost || pairing.fallbackHost
    const transport =
      pairing.hosts.find((entry) => entry.url === host)?.kind ?? 'lan'
    const hostList = pairing.hosts.map((entry) => entry.url).join('|')
    return `tandemesh://pair?host=${encodeURIComponent(host)}&code=${encodeURIComponent(pairing.code)}&transport=${encodeURIComponent(transport)}&hosts=${encodeURIComponent(hostList)}`
  }, [pairing, selectedHost])

  useEffect(() => {
    if (!deepLink || !pairing) {
      setQr('')
      return
    }
    let cancelled = false
    setQrError('')
    const render = (value: string) =>
      QRCode.toDataURL(value, {
        margin: 1,
        width: 280,
        color: { dark: '#0b0d12', light: '#e5e7eb' },
      })
    const compactLink = `tandemesh://pair?host=${encodeURIComponent(selectedHost || pairing.fallbackHost)}&code=${encodeURIComponent(pairing.code)}`
    void render(deepLink)
      .catch(() => render(compactLink))
      .then((value) => {
        if (!cancelled) setQr(value)
      })
      .catch(() => {
        if (!cancelled) setQrError(String(t('mobile.qrError')))
      })
    return () => {
      cancelled = true
    }
  }, [deepLink, pairing, selectedHost, t])

  useEffect(() => {
    if (!pairing) return
    const update = () => setRemaining(Math.max(0, Math.floor((pairing.expiresAt - Date.now()) / 1000)))
    update()
    const timer = window.setInterval(update, 1000)
    return () => window.clearInterval(timer)
  }, [pairing])

  const copy = async () => {
    if (!deepLink) return
    try {
      await navigator.clipboard.writeText(deepLink)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      setCopied(false)
    }
  }

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="flex items-center gap-2 text-[18px] font-semibold tracking-tight">
        <Smartphone className="h-4 w-4 text-muted" />
        {t('mobile.title')}
      </h1>
      <p className="mt-0.5 text-[12px] text-muted">{t('mobile.subtitle')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="text-[13px] font-medium">{t('mobile.pairDevice')}</h2>
            <p className="mt-0.5 text-[11.5px] text-muted">{t('mobile.pairHint')}</p>
          </div>
          <Button variant="primary" size="sm" onClick={() => createPairing.mutate()} disabled={createPairing.isPending}>
            {createPairing.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
            {t('mobile.generate')}
          </Button>
        </div>

        {createPairing.error && (
          <p className="mt-3 text-[11.5px] text-err">{String(createPairing.error.message)}</p>
        )}

        {pairing && (
          <div className="mt-4 rounded-md border border-line2 bg-panel2/40 p-4">
            <div className="flex items-start justify-between gap-4">
              <div className="min-w-0 flex-1">
                <p className="text-[10.5px] uppercase tracking-wider text-muted">{t('mobile.code')}</p>
                <p className="mt-1 font-mono text-[24px] font-semibold tracking-[0.2em]">{pairing.code}</p>
                <p className="mt-1 text-[11px] text-muted">
                  {remaining > 0 ? t('mobile.expiresIn', { seconds: remaining }) : t('mobile.expired')}
                </p>

                <p className="mt-4 text-[10.5px] uppercase tracking-wider text-muted">{t('mobile.host')}</p>
                <div className="mt-1.5 flex flex-col gap-1">
                  {pairing.hosts.map((entry, index) => (
                    <button
                      key={entry.url}
                      type="button"
                      onClick={() => setSelectedHost(entry.url)}
                      className={`flex items-center gap-2 rounded-md border px-2 py-1.5 text-left text-[11px] ${
                        selectedHost === entry.url
                          ? 'border-accent/60 bg-accent/10 text-fg'
                          : 'border-line bg-panel text-muted hover:text-fg'
                      }`}
                    >
                      <span className="w-3 text-center">{selectedHost === entry.url ? '●' : '○'}</span>
                      <span className="min-w-0 flex-1 truncate font-mono">{entry.url}</span>
                      <span className="rounded bg-panel2 px-1 text-[9.5px] uppercase">{entry.kind}</span>
                      {index === 0 && (
                        <span className="rounded bg-ok/10 px-1 text-[9.5px] text-ok">{t('mobile.recommended')}</span>
                      )}
                    </button>
                  ))}
                </div>
                <p className="mt-1 text-[10.5px] text-muted">{t('mobile.hostHint')}</p>
              </div>

              <div className="shrink-0 text-center">
                {qr ? (
                  <img src={qr} alt={t('mobile.qrAlt')} className="h-[240px] w-[240px] rounded-md" />
                ) : qrError ? (
                  <p className="max-w-[180px] text-[10.5px] text-err">{qrError}</p>
                ) : null}
                <p className="mt-1 text-[10px] text-muted">{t('mobile.scanHint')}</p>
              </div>
            </div>

            <div className="mt-3 flex items-center gap-2">
              <Button variant="secondary" size="sm" onClick={copy}>
                {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? t('mobile.copied') : t('mobile.copyLink')}
              </Button>
              <span className="truncate font-mono text-[10.5px] text-muted">{deepLink}</span>
            </div>
          </div>
        )}
      </section>

      <TailscaleSection />

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-[13px] font-medium">{t('mobile.devices')}</h2>
        <p className="mt-0.5 text-[11.5px] text-muted">{t('mobile.devicesHint')}</p>
        {isLoading ? (
          <p className="mt-3 text-[11.5px] text-muted">{t('mobile.loading')}</p>
        ) : devices.length === 0 ? (
          <p className="mt-3 text-[11.5px] text-muted">{t('mobile.noDevices')}</p>
        ) : (
          <div className="mt-3 divide-y divide-line rounded-md border border-line">
            {devices.map((device: MobileDevice) => (
              <div key={device.id} className="flex items-center gap-3 px-3 py-2">
                <Smartphone className="h-3.5 w-3.5 text-muted" />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[12px]">{device.name || device.id}</p>
                  <p className="text-[10.5px] text-muted">
                    {device.platform || 'unknown'} · {formatWhen(device.createdAt)} · {formatWhen(device.lastUsedAt)}
                  </p>
                </div>
                {device.revokedAt ? (
                  <span className="text-[10.5px] text-muted">{t('mobile.revoked')}</span>
                ) : (
                  <button
                    className="text-muted hover:text-err"
                    title={t('mobile.revoke')}
                    onClick={() => revoke.mutate(device.id)}
                    disabled={revoke.isPending}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  )
}
