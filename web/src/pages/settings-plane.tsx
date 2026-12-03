import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Copy, Eye, EyeOff } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { api } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { isDesktopRuntime } from '../components/app-topbar'
import { PlaneForm } from '../components/plane-setup'

export default function SettingsPlanePage() {
  const { t } = useI18n()
  const desktop = isDesktopRuntime()
  const plane = useQuery({ queryKey: ['desktop-plane'], queryFn: desktopApi.plane, enabled: desktop, refetchInterval: 5000 })
  const info = useQuery({ queryKey: ['system-info'], queryFn: api.systemInfo })
  const status = plane.data

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-[18px] font-semibold tracking-tight">{t('settings.plane')}</h1>
      <p className="mt-0.5 text-[12px] text-muted">{t('settings.planeHint')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-[13px] font-medium">{t('plane.current')}</h2>
        <dl className="mt-2 grid grid-cols-[120px_1fr] gap-y-1.5 text-[12px]">
          <dt className="text-muted">{t('plane.location')}</dt>
          <dd>{status ? t(`plane.${status.mode}`) : desktop ? '…' : t('plane.browser')}</dd>
          {status?.url && (
            <>
              <dt className="text-muted">{t('plane.url')}</dt>
              <dd className="break-all font-mono text-[11.5px]">{status.url}</dd>
            </>
          )}
          <dt className="text-muted">{t('plane.version')}</dt>
          <dd className="font-mono text-[11.5px]">{info.data?.version ?? '…'}</dd>
          {status && (
            <>
              <dt className="text-muted">{t('plane.thisComputer')}</dt>
              <dd className={status.agentd ? 'text-ok' : 'text-warn'}>
                {status.agentd ? t('plane.agentdJoined') : t('plane.agentdJoining')}
                {status.agentdError && <span className="ml-2 text-[11px] text-muted">{status.agentdError}</span>}
              </dd>
            </>
          )}
        </dl>
      </section>

      {status?.mode === 'local' && status.accessToken && (
        <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
          <h2 className="text-[13px] font-medium">{t('plane.share')}</h2>
          <p className="mt-1 text-[11.5px] leading-5 text-muted">{t('plane.shareHint')}</p>
          <div className="mt-2 flex flex-col gap-1 font-mono text-[11.5px]">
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

      {desktop && status && (
        <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
          <h2 className="text-[13px] font-medium">{t('plane.move')}</h2>
          {status.switchable ? (
            <div className="mt-3">
              <PlaneForm current={status} />
            </div>
          ) : (
            <p className="mt-1 text-[11.5px] text-muted">{t('plane.pinned')}</p>
          )}
        </section>
      )}
    </div>
  )
}

function Secret({ value }: { value: string }) {
  const { t } = useI18n()
  const [shown, setShown] = useState(false)
  const [copied, setCopied] = useState(false)
  return (
    <div className="mt-3 flex items-center gap-2 text-[11.5px]">
      <span className="text-muted">{t('plane.accessToken')}</span>
      <code className="min-w-0 flex-1 truncate rounded bg-panel2 px-2 py-1 font-mono">
        {shown ? value : '•'.repeat(24)}
      </code>
      <button type="button" className="text-muted hover:text-fg" onClick={() => setShown(!shown)} title={t('plane.reveal')}>
        {shown ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
      </button>
      <button
        type="button"
        className="text-muted hover:text-fg"
        title={t('machines.copy')}
        onClick={() => {
          void navigator.clipboard.writeText(value).then(() => {
            setCopied(true)
            setTimeout(() => setCopied(false), 2000)
          })
        }}
      >
        {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
      </button>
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
      <h2 className="text-[13px] font-medium">{t('plane.aiTools')}</h2>
      <p className="mt-1 text-[11.5px] leading-5 text-muted">
        {t('plane.aiToolsHint')}{' '}
        <a className="text-accent2 hover:underline" href={mcpDocsURL} target="_blank" rel="noreferrer">
          {t('plane.aiToolsDocs')}
        </a>
      </p>
      <div className="mt-3 flex gap-1 rounded-md bg-panel2 p-1">
        {(['claude', 'codex', 'other'] as AIClient[]).map((value) => (
          <button
            key={value}
            type="button"
            onClick={() => {
              setClient(value)
              setCopied(false)
            }}
            className={`h-7 flex-1 rounded text-[11.5px] ${client === value ? 'bg-panel text-fg shadow-sm' : 'text-muted hover:text-fg'}`}
          >
            {t(`plane.aiClient.${value}`)}
          </button>
        ))}
      </div>
      <p className="mt-2 text-[11px] leading-5 text-muted">{t(`plane.aiClientHint.${client}`)}</p>
      <div className="mt-2 rounded-md bg-[#111] p-3">
        <pre className="whitespace-pre-wrap break-all font-mono text-[11px] leading-5 text-[#d8e0e8]">
          {mcpSetup(client, endpoint, '•'.repeat(12))}
        </pre>
        <div className="mt-2 flex justify-end">
          <button
            type="button"
            className="inline-flex h-6 items-center gap-1 rounded border border-white/15 px-2 text-[10.5px] text-[#d8e0e8] hover:bg-white/10"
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
