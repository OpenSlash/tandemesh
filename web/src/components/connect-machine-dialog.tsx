import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Laptop, RefreshCw, Terminal } from 'lucide-react'
import { api, type AgentdInstaller, type MobileHost } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogTrigger } from './ui/dialog'
import { cn } from '../lib/utils'

export type HostOS = 'windows' | 'macos' | 'linux'

/** The installer platform of a machine, from the os= label agentd reports. */
export function machineOS(labels: string[] = []): HostOS | undefined {
  const os = labels.find((label) => label.startsWith('os='))?.slice(3)
  return os === 'darwin' ? 'macos' : os === 'windows' || os === 'linux' ? os : undefined
}

/**
 * Shows the command that installs agentd on a machine and joins it. With
 * upgrade set, it reinstalls agentd on a machine already joined.
 */
export function ConnectMachineDialog({
  trigger,
  defaultOs,
  upgrade,
}: { trigger?: ReactNode; defaultOs?: HostOS; upgrade?: string } = {}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [os, setOs] = useState<HostOS>(defaultOs ?? 'windows')
  const [copied, setCopied] = useState(false)
  const generated = useRef(false)

  const { data: info } = useQuery({
    queryKey: ['system-info'],
    queryFn: api.systemInfo,
    enabled: open,
  })
  const token = useMutation({ mutationFn: api.machineJoinToken })
  const lanHosts = useMemo(() => sortHosts(info?.hosts ?? []), [info])
  const [picked, setPicked] = useState('')
  const baseURL = useMemo(() => {
    if (typeof window === 'undefined') return 'http://localhost:8080'
    const host = window.location.hostname
    const browserLoopback = host === 'localhost' || host === '127.0.0.1'
    const configured = info?.baseUrl
    if (!configured) {
      return `${window.location.protocol}//${host}:8080`
    }
    const configuredLoopback = /localhost|127\.0\.0\.1/.test(configured)
    if (!configuredLoopback) return configured
    // Another machine cannot reach loopback: offer the plane's LAN addresses.
    if (lanHosts.length) return lanHosts.find((h) => h.url === picked)?.url ?? lanHosts[0].url
    if (!browserLoopback) return `${window.location.protocol}//${host}:8080`
    return configured
  }, [info, lanHosts, picked])

  useEffect(() => {
    if (!open) {
      generated.current = false
      setCopied(false)
      return
    }
    if (!generated.current) {
      generated.current = true
      token.mutate()
    }
  }, [open])

  const viaTailnet = lanHosts.find((h) => h.url === baseURL)?.builtin === true
  const command = connectCommand(os, baseURL, token.data?.token ?? '…', info?.agentdInstaller, viaTailnet)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setCopied(false)
    }
  }

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['machines'] })
    setOpen(false)
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {trigger ?? (
          <Button variant="primary" size="sm">
            <Laptop className="h-3.5 w-3.5" />
            {t('machines.connect')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent
        title={upgrade ? t('machines.upgradeTitle', { name: upgrade }) : t('machines.connectTitle')}
        description={upgrade ? t('machines.upgradeHint') : t('machines.connectHint')}
        className="w-[620px]"
      >
        {/* Upgrading a machine whose system is known: only its command. */}
        {!(upgrade && defaultOs) && (
        <div className="flex gap-1 rounded-md bg-panel2 p-1">
          {(['windows', 'macos', 'linux'] as HostOS[]).map((value) => (
            <button
              key={value}
              onClick={() => setOs(value)}
              className={cn(
                'h-7 flex-1 rounded text-[11.5px]',
                os === value ? 'bg-panel text-fg shadow-sm' : 'text-muted hover:text-fg',
              )}
            >
              {value === 'windows' ? 'Windows' : value === 'macos' ? 'macOS' : 'Linux'}
            </button>
          ))}
        </div>
        )}

        <div className="mt-3 rounded-lg border border-line bg-panel/40 p-3">
          <div className="flex items-center gap-1.5 text-[11.5px] font-medium">
            <Terminal className="h-3.5 w-3.5 text-muted" />
            {t('machines.connectCommand')}
            {lanHosts.length > 1 && baseURL !== info?.baseUrl ? (
              <select
                value={baseURL}
                onChange={(e) => setPicked(e.target.value)}
                className="ml-auto h-6 rounded border border-line bg-panel px-1 text-[11px] font-normal"
                title={t('machines.planeAddress')}
              >
                {lanHosts.map((h) => (
                  <option key={h.url} value={h.url}>
                    {h.host} ({h.name})
                  </option>
                ))}
              </select>
            ) : null}
          </div>
          <div className="mt-2 rounded-md bg-[#111] p-3">
            <code className="block break-all font-mono text-[11px] leading-5 text-[#d8e0e8]">
              {command}
            </code>
            <div className="mt-2 flex items-center justify-between gap-2">
              <span className="text-[10px] text-[#8b98a5]">
                {token.data ? t('machines.tokenExpires') : t('machines.tokenLoading')}
              </span>
              <button
                onClick={copy}
                disabled={!token.data}
                className="inline-flex h-6 items-center gap-1 rounded border border-white/15 px-2 text-[10.5px] text-[#d8e0e8] hover:bg-white/10 disabled:opacity-40"
              >
                {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                {copied ? t('machines.copied') : t('machines.copy')}
              </button>
            </div>
          </div>
          {viaTailnet && <p className="mt-2 text-[10.5px] text-muted">{t('machines.connectTailnet')}</p>}
          <div className="mt-2 flex items-center justify-between gap-2">
            <p className="text-[10.5px] text-muted">{t('machines.connectBinaryNote')}</p>
            <Button
              size="sm"
              variant="ghost"
              disabled={token.isPending}
              onClick={() => token.mutate()}
            >
              <RefreshCw className={cn('h-3 w-3', token.isPending && 'animate-spin')} />
              {t('machines.regenerateToken')}
            </Button>
          </div>
        </div>

        <ol className="mt-3 space-y-1.5 text-[11.5px] text-muted">
          <li>1. {t('machines.connectStep1')}</li>
          <li>2. {t('machines.connectStep2')}</li>
          <li>3. {t('machines.connectStep3')}</li>
        </ol>

        <div className="mt-4 flex items-center justify-between gap-2 border-t border-line pt-3">
          <p className="text-[10.5px] text-muted">{t('machines.connectDetectHint')}</p>
          <Button size="sm" variant="primary" onClick={refresh}>
            {t('machines.iHaveRunIt')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}

/** Every address but loopback: home networks first, proxy fake-IP ranges (198.18/15) last. */
function sortHosts(hosts: MobileHost[]): MobileHost[] {
  const rank = (ip: string) =>
    ip.startsWith('192.168.') ? 0
    : ip.startsWith('10.') ? 1
    : /^172\.(1[6-9]|2\d|3[01])\./.test(ip) ? 2
    : /^198\.1[89]\./.test(ip) ? 9
    : 5
  return hosts.filter((h) => !/^(127\.|localhost$)/.test(h.host)).sort((a, b) => rank(a.host) - rank(b.host))
}

/**
 * The installer comes from the release matching the plane (GitHub, or a
 * mirror); the plane only passes its address and a one-time join token.
 */
export function connectCommand(
  os: HostOS,
  plane: string,
  token: string,
  installer?: AgentdInstaller,
  tailscale = false,
): string {
  const sh = installer?.sh ?? 'https://raw.githubusercontent.com/OpenSlash/tandemesh/main/scripts/install-agentd.sh'
  const ps1 = installer?.ps1 ?? 'https://raw.githubusercontent.com/OpenSlash/tandemesh/main/scripts/install-agentd.ps1'
  if (os === 'windows') {
    const q = (v: string) => `'${v.replace(/'/g, "''")}'`
    const opts = [
      `-Plane ${q(plane)}`,
      `-Token ${q(token)}`,
      installer?.version && `-Version ${q(installer.version)}`,
      installer?.releaseUrl && `-ReleaseUrl ${q(installer.releaseUrl)}`,
      tailscale && '-Tailscale',
    ].filter(Boolean)
    return `powershell -NoProfile -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create((irm ${q(ps1)}))) ${opts.join(' ')}"`
  }
  const q = (v: string) => `'${v.replace(/'/g, `'\\''`)}'`
  const opts = [
    `--plane ${q(plane)}`,
    `--token ${q(token)}`,
    installer?.version && `--version ${installer.version}`,
    installer?.releaseUrl && `--release-url ${q(installer.releaseUrl)}`,
    tailscale && '--tailscale',
  ].filter(Boolean)
  return `curl -fsSL ${q(sh)} | sh -s -- ${opts.join(' ')}`
}
