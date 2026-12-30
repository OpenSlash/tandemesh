import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Check, Copy, ExternalLink, Eye, EyeOff, Loader2, Network } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { api, type StorageStatus, type TailscaleStatus } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { formatSize } from '../lib/utils'
import { desktopApi, type DesktopPlane } from '../lib/desktop'
import { Button } from '../components/ui/button'
import { Switch } from '../components/ui/switch'
import { isDesktopRuntime } from '../components/app-topbar'
import { PlaneForm } from '../components/plane-setup'
import { confirmAction } from '../components/ui/ask'
import { Input } from '../components/ui/input'
import { Segmented } from '../components/ui/segmented'

export default function SettingsPlanePage() {
  const { t } = useI18n()
  const desktop = isDesktopRuntime()
  const plane = useQuery({ queryKey: ['desktop-plane'], queryFn: desktopApi.plane, enabled: desktop, refetchInterval: 5000 })
  const info = useQuery({ queryKey: ['system-info'], queryFn: api.systemInfo })
  const status = plane.data

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-xl font-semibold tracking-tight">{t('settings.plane')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('settings.planeHint')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('plane.current')}</h2>
        <dl className="mt-2 grid grid-cols-[120px_1fr] gap-y-1.5 text-sm">
          <dt className="text-muted">{t('plane.location')}</dt>
          <dd>{status ? t(`plane.${status.mode}`) : desktop ? '…' : t('plane.browser')}</dd>
          {status?.url && (
            <>
              <dt className="text-muted">{t('plane.url')}</dt>
              <dd className="break-all font-mono text-sm">{status.url}</dd>
            </>
          )}
          <dt className="text-muted">{t('plane.version')}</dt>
          <dd className="font-mono text-sm">{info.data?.version ?? '…'}</dd>
          {status && (
            <>
              <dt className="text-muted">{t('plane.thisComputer')}</dt>
              <dd className={status.agentd ? 'text-ok' : 'text-warn'}>
                {status.agentd ? t('plane.agentdJoined') : t('plane.agentdJoining')}
                {status.agentdError && <span className="ml-2 text-xs text-muted">{status.agentdError}</span>}
              </dd>
            </>
          )}
        </dl>
      </section>

      {status?.mode === 'remote' ? <RemoteTailscaleSection status={status} /> : <TailscaleSection />}

      {status?.mode === 'local' && status.accessToken && (
        <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
          <h2 className="text-base font-medium">{t('plane.share')}</h2>
          <p className="mt-1 text-sm leading-5 text-muted">{t('plane.shareHint')}</p>
          <div className="mt-2 flex flex-col gap-1 font-mono text-sm">
            {(info.data?.hosts ?? []).map((h) => (
              <span key={h.url}>
                {h.url} <span className="text-muted">({h.name})</span>
              </span>
            ))}
          </div>
          <Secret value={status.accessToken} />
        </section>
      )}

      {status?.mode === 'local' && status.accessToken && status.localUrl && (
        <AIToolsSection base={status.localUrl} token={status.accessToken} />
      )}

      <StorageSection />

      {desktop && status && (
        <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
          <h2 className="text-base font-medium">{t('plane.move')}</h2>
          {status.switchable ? (
            <div className="mt-3">
              <PlaneForm current={status} />
            </div>
          ) : (
            <p className="mt-1 text-sm text-muted">{t('plane.pinned')}</p>
          )}
        </section>
      )}
    </div>
  )
}

// The plane's database: how long run details stay, and giving free space back.
// Members without the admin role get 403 and see nothing.
function StorageSection() {
  const { t } = useI18n()
  const qc = useQueryClient()
  // Deleting goes on in the background after a choice, so the size is read again.
  const { data, isError } = useQuery({ queryKey: ['storage'], queryFn: api.storage, refetchInterval: 15000 })
  const onSuccess = (next: StorageStatus) => qc.setQueryData(['storage'], next)
  const retain = useMutation({ mutationFn: api.setRunRetention, onSuccess })
  const compact = useMutation({ mutationFn: api.compactStorage, onSuccess })
  if (isError || !data) return null

  const choose = async (days: number) => {
    const current = data.runRetentionDays
    const deletesMore = days > 0 && (current === 0 || days < current)
    const runs = data.choices.find((choice) => choice.days === days)?.runs ?? 0
    if (deletesMore && !(await confirmAction({ action: t('storage.confirmAction'), message: t('storage.confirm', { days, count: runs }), danger: true }))) return
    retain.mutate(days)
  }
  const askCompact = async () => {
    if (await confirmAction({ action: t('storage.compact'), message: t('storage.compactConfirm') })) compact.mutate()
  }
  const error = retain.error ?? compact.error
  return (
    <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
      <h2 className="text-base font-medium">{t('storage.title')}</h2>
      <p className="mt-0.5 text-sm text-muted">
        {t(data.compactable ? 'storage.size' : 'storage.sizeOnly', { size: formatSize(data.sizeBytes), free: formatSize(data.freeBytes) })}
      </p>
      <div className="mt-3 divide-y divide-line border-t border-line text-sm">
        <SettingRow label={t('storage.retention')} hint={t('storage.retentionHint')}>
          <Segmented
            label={t('storage.retention')}
            value={String(data.runRetentionDays)}
            options={data.choices.map(({ days }) => ({ value: String(days), label: days ? t('storage.days', { count: days }) : t('storage.off') }))}
            onChange={(days) => void choose(Number(days))}
          />
        </SettingRow>
        {data.compactable && (
          <SettingRow label={t('storage.compact')} hint={t('storage.compactHint')}>
            <Button size="sm" disabled={compact.isPending} onClick={() => void askCompact()}>
              {compact.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              {t('storage.compact')}
            </Button>
          </SettingRow>
        )}
      </div>
      {error && <p role="alert" className="mt-1 text-xs text-err">{errorMessage(error)}</p>}
    </section>
  )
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
  const saved = desktopPlane?.tailscale
  const funnelOn = Boolean(saved?.funnel || saved?.funnelGuests)
  const [controlUrl, setControlUrl] = useState<string | null>(null)
  const [hostname, setHostname] = useState<string | null>(null)
  const toggle = useMutation({
    mutationFn: ({ enabled, funnel, funnelGuests }: { enabled: boolean; funnel?: boolean; funnelGuests?: boolean }) =>
      desktopApi.setTailscale({
        enabled,
        controlUrl: (controlUrl ?? saved?.controlUrl ?? '').trim(),
        hostname: (hostname ?? saved?.hostname ?? '').trim(),
        funnel: enabled && (funnel ?? Boolean(saved?.funnel)),
        funnelGuests: enabled && (funnelGuests ?? Boolean(saved?.funnelGuests)),
      }),
    onSuccess: (plane) => {
      qc.setQueryData(['desktop-plane'], plane)
      void qc.invalidateQueries({ queryKey: ['tailscale'] })
    },
  })
  const logout = useMutation({
    mutationFn: api.tailscaleLogout,
    onSuccess: (status) => qc.setQueryData(['tailscale'], status),
  })
  const { data, isError } = useQuery({
    queryKey: ['tailscale'],
    queryFn: api.tailscale,
    // Poll while waiting on a login or on Funnel so the card turns green on its own.
    refetchInterval: (query) => {
      const node = query.state.data as TailscaleStatus | undefined
      const opening = funnelOn && node?.state === 'running' && !node.funnelUrl
      return node?.state === 'starting' || node?.state === 'needs_login' || opening ? 3000 : false
    },
  })
  if (isError || !data) return null
  const editable = switchable && !saved?.enabled
  return (
    <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
      <div className="flex items-center gap-2">
        <h2 className="flex flex-1 items-center gap-2 text-base font-medium">
          <Network className="h-3.5 w-3.5 text-muted" />
          {t('tailscale.title')}
        </h2>
        {toggle.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin text-muted" />}
        {switchable && (
          <Switch
            aria-label={t('tailscale.title')}
            checked={Boolean(saved?.enabled)}
            disabled={toggle.isPending}
            onChange={(on) => toggle.mutate({ enabled: on })}
          />
        )}
      </div>
      <p className="mt-0.5 text-sm text-muted">{t('tailscale.hint')}</p>
      {data.state === 'off' && !switchable && <p className="mt-3 text-sm text-muted">{t('tailscale.off')}</p>}
      <div className="mt-3 divide-y divide-line border-t border-line text-sm">
        {data.state !== 'off' && (
          <NodeAccount
            node={data}
            needsLogin={t('tailscale.needsLogin')}
            onLogout={() => logout.mutate()}
            loggingOut={logout.isPending}
            error={logout.error?.message}
          />
        )}
        {(switchable || data.state !== 'off') && (
          <>
            <SettingRow label={t('tailscale.controlServer')}>
              {editable ? (
                <Input
                  className="h-7 w-[260px] font-mono text-sm"
                  placeholder={t('tailscale.controlPlaceholder')}
                  value={controlUrl ?? saved?.controlUrl ?? ''}
                  onChange={(event) => setControlUrl(event.target.value)}
                />
              ) : (
                <span className="font-mono text-xs text-muted">{data.controlUrl || 'Tailscale'}</span>
              )}
            </SettingRow>
            <SettingRow label={t('tailscale.hostname')} hint={t('tailscale.hostnameHint')}>
              {editable ? (
                <Input
                  className="h-7 w-[260px] font-mono text-sm"
                  placeholder={desktopPlane?.tailnetName}
                  value={hostname ?? saved?.hostname ?? ''}
                  onChange={(event) => setHostname(event.target.value)}
                />
              ) : (
                <span className="font-mono text-xs text-muted">{data.hostname || saved?.hostname || desktopPlane?.tailnetName}</span>
              )}
            </SettingRow>
          </>
        )}
        {switchable && saved?.enabled && (
          <SettingRow label={t('tailscale.funnelGuests')} hint={t('tailscale.funnelGuestsHint')}>
            <Switch
              aria-label={t('tailscale.funnelGuests')}
              checked={Boolean(saved?.funnelGuests)}
              disabled={toggle.isPending}
              onChange={(on) => toggle.mutate({ enabled: true, funnelGuests: on })}
            />
          </SettingRow>
        )}
        {switchable && saved?.enabled && (
          <SettingRow label={t('tailscale.funnel')} hint={t('tailscale.funnelHint')}>
            <Switch
              aria-label={t('tailscale.funnel')}
              checked={Boolean(saved?.funnel)}
              disabled={toggle.isPending}
              onChange={(on) => toggle.mutate({ enabled: true, funnel: on })}
            />
          </SettingRow>
        )}
        {funnelOn && data.funnelUrl && (
          <SettingRow label={t(saved?.funnel ? 'tailscale.funnelUrl' : 'guests.publicAddress')} hint={saved?.funnel ? t('tailscale.funnelUrlHint') : undefined}>
            <span className="font-mono text-xs text-muted">{data.funnelUrl}</span>
          </SettingRow>
        )}
        {funnelOn && data.funnelError && (data.funnelSetupUrl ? (
          <p className="py-2 text-xs text-warn">
            {t('tailscale.funnelAllowHint')}{' '}
            <a className="text-accent2 underline" href={data.funnelSetupUrl} target="_blank" rel="noreferrer">{t('tailscale.funnelAllow')}</a>
          </p>
        ) : (
          <p className="py-2 text-xs text-err">
            {t('tailscale.funnelError', { error: data.funnelError })}
          </p>
        ))}
        {data.state === 'running' && (data.urls ?? []).length > 0 && (
          <SettingRow label={t('tailscale.addresses')}>
            <div className="flex flex-col items-end gap-0.5">
              {(data.urls ?? []).map((url) => (
                <span key={url} className="font-mono text-xs text-muted">{url}</span>
              ))}
            </div>
          </SettingRow>
        )}
      </div>
      {switchable && <p className="mt-2 text-xs text-muted">{t('tailscale.restartHint')}</p>}
      {toggle.error && <p className="mt-1 text-xs text-err">{String(toggle.error.message)}</p>}
    </section>
  )
}

// The node this desktop reaches a remote plane through. It is switched in the
// connection form below, since it decides how the plane is reached.
function RemoteTailscaleSection({ status }: { status: DesktopPlane }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const logout = useMutation({
    mutationFn: desktopApi.logoutRemoteTailscale,
    onSuccess: (plane) => qc.setQueryData(['desktop-plane'], plane),
  })
  const node = status.remoteTailnet
  if (!status.remoteTailscale?.enabled || !node) return null
  return (
    <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
      <h2 className="flex items-center gap-2 text-base font-medium">
        <Network className="h-3.5 w-3.5 text-muted" />
        {t('tailscale.title')}
      </h2>
      <p className="mt-0.5 text-sm text-muted">{t('tailscale.remoteHint')}</p>
      <div className="mt-3 divide-y divide-line border-t border-line text-sm">
        <NodeAccount
          node={node}
          needsLogin={t('tailscale.needsLoginRemote')}
          onLogout={() => logout.mutate()}
          loggingOut={logout.isPending}
          error={logout.error?.message}
        />
        <SettingRow label={t('tailscale.controlServer')}>
          <span className="font-mono text-xs text-muted">{node.controlUrl || 'Tailscale'}</span>
        </SettingRow>
        <SettingRow label={t('tailscale.hostname')}>
          <span className="font-mono text-xs text-muted">{node.hostname || status.tailnetName}</span>
        </SettingRow>
      </div>
    </section>
  )
}

function SettingRow({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 py-2">
      <div className="min-w-0 flex-1">
        <p className="text-fg">{label}</p>
        {hint && <p className="text-xs text-muted">{hint}</p>}
      </div>
      {children}
    </div>
  )
}

// Who the node is signed in as, with a way out; or what it waits for.
function NodeAccount({
  node,
  needsLogin,
  onLogout,
  loggingOut,
  error,
}: {
  node: TailscaleStatus
  needsLogin: string
  onLogout: () => void
  loggingOut: boolean
  error?: string
}) {
  const { t } = useI18n()
  return (
    <div className="py-2">
      {(node.state === 'starting' || node.state === 'off') && <p className="text-muted">{t('tailscale.starting')}</p>}
      {node.state === 'error' && <p className="text-err">{t('tailscale.error', { error: node.error ?? '' })}</p>}
      {node.state === 'needs_login' && (
        <div className="flex flex-wrap items-center gap-3">
          <p className="flex-1 text-muted">{needsLogin}</p>
          {node.loginUrl && (
            <a className="inline-flex items-center gap-1 text-accent2 hover:underline" href={node.loginUrl} target="_blank" rel="noreferrer">
              <ExternalLink className="h-3.5 w-3.5" />
              {t('tailscale.signIn')}
            </a>
          )}
        </div>
      )}
      {node.state === 'running' && (
        <div className="flex items-center gap-3">
          <div className="min-w-0 flex-1">
            <p className="inline-flex items-center gap-1 text-ok">
              <CheckCircle2 className="h-3.5 w-3.5" />
              {t('tailscale.signedIn')}
            </p>
            {node.account && <p className="text-xs text-muted">{t('tailscale.signedInAs', { account: node.account })}</p>}
          </div>
          <Button
            variant="secondary"
            size="sm"
            disabled={loggingOut}
            onClick={async () => {
              if (await confirmAction({ action: t('tailscale.signOut'), message: t('tailscale.signOutConfirm'), danger: true })) onLogout()
            }}
          >
            {loggingOut && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {t('tailscale.signOut')}
          </Button>
        </div>
      )}
      {error && <p className="mt-1 text-xs text-err">{error}</p>}
    </div>
  )
}

function Secret({ value }: { value: string }) {
  const { t } = useI18n()
  const [shown, setShown] = useState(false)
  const [copied, setCopied] = useState(false)
  return (
    <div className="mt-3 flex items-center gap-2 text-sm">
      <span className="text-muted">{t('plane.accessToken')}</span>
      <code className="min-w-0 flex-1 truncate rounded bg-panel2 px-2 py-1 font-mono">
        {shown ? value : '•'.repeat(24)}
      </code>
      <Button size="icon-inline" variant="ghost" type="button" onClick={() => setShown(!shown)} title={t('plane.reveal')} aria-label={t('plane.reveal')}>
        {shown ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
      </Button>
      <Button
        size="icon-inline"
        variant="ghost"
        type="button"
        title={t('machines.copy')}
        aria-label={t('machines.copy')}
        onClick={() => {
          void navigator.clipboard.writeText(value).then(() => {
            setCopied(true)
            setTimeout(() => setCopied(false), 2000)
          })
        }}
      >
        {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
      </Button>
    </div>
  )
}

/** MCP clients the settings page has instructions for. */
type AIClient = 'claude' | 'codex' | 'other'

/**
 * The setup for one MCP client. secret is the access token, or a mask for
 * display; the copy button gets the real one.
 */
function mcpSetup(client: AIClient, endpoint: string, secret: string): string {
  switch (client) {
    case 'claude':
      return `claude mcp add --transport http tandemesh '${endpoint}' --header 'Authorization: Bearer ${secret}'`
    case 'codex':
      // Codex starts MCP servers in a long-lived background process, which
      // never sees a token exported in a shell later; the header goes in its config.
      return `[mcp_servers.tandemesh]\nurl = "${endpoint}"\nhttp_headers = { Authorization = "Bearer ${secret}" }`
    case 'other':
      return JSON.stringify(
        { mcpServers: { tandemesh: { url: endpoint, headers: { Authorization: `Bearer ${secret}` } } } },
        null,
        2,
      )
  }
}

const mcpDocsURL = 'https://github.com/OpenSlash/tandemesh/blob/main/docs/mcp.md'

/**
 * How an AI tool on this computer (Claude Code, Codex, ...) operates the
 * plane: its MCP endpoint with the access token.
 */
function AIToolsSection({ base, token }: { base: string; token: string }) {
  const { t } = useI18n()
  const [client, setClient] = useState<AIClient>('claude')
  const [copied, setCopied] = useState(false)
  const endpoint = `${base.replace(/\/$/, '')}/api/v1/mcp`
  return (
    <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
      <h2 className="text-base font-medium">{t('plane.aiTools')}</h2>
      <p className="mt-1 text-sm leading-5 text-muted">
        {t('plane.aiToolsHint')}{' '}
        <a className="text-accent2 hover:underline" href={mcpDocsURL} target="_blank" rel="noreferrer">
          {t('plane.aiToolsDocs')}
        </a>
      </p>
      <Segmented
        fill
        className="mt-3"
        value={client}
        onChange={(value) => {
          setClient(value)
          setCopied(false)
        }}
        options={(['claude', 'codex', 'other'] as AIClient[]).map((value) => ({ value, label: t(`plane.aiClient.${value}`) }))}
      />
      <p className="mt-2 text-xs leading-5 text-muted">{t(`plane.aiClientHint.${client}`)}</p>
      <div className="mt-2 rounded-md bg-[#111] p-3">
        <pre className="whitespace-pre-wrap break-all font-mono text-xs leading-5 text-[#d8e0e8]">
          {mcpSetup(client, endpoint, '•'.repeat(12))}
        </pre>
        <div className="mt-2 flex justify-end">
          <button
            type="button"
            className="inline-flex h-6 items-center gap-1 rounded border border-white/15 px-2 text-xs text-[#d8e0e8] hover:bg-white/10"
            onClick={() => {
              void navigator.clipboard.writeText(mcpSetup(client, endpoint, token)).then(() => {
                setCopied(true)
                setTimeout(() => setCopied(false), 2000)
              })
            }}
          >
            {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
            {copied ? t('machines.copied') : t('machines.copy')}
          </button>
        </div>
      </div>
    </section>
  )
}
