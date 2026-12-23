import { useI18n, formatDateTime, formatTime } from '../lib/i18n'
import { useEffect, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Boxes, MessageSquare, FileText, Mail, Bot, Plug, Plus, Copy, RefreshCw, Trash2 } from 'lucide-react'
import { api, hasFeature, type Connection, type ConnectionBinding, type Provider } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { cn } from '../lib/utils'
import { OAuthAppForm, OAuthAppsDialog } from '../components/oauth-apps-dialog'
import { openFlow } from '../lib/desktop'
import { ResourcePicker, connectionScope, type ResourceSelection } from '../components/resource-picker'
import { ProviderIcon } from '../components/provider-icon'
import { Drawer } from '../components/ui/drawer'
import { errorMessage } from '../lib/errors'
import { Switch } from '../components/ui/switch'
import { Select } from '../components/ui/select'
import { askText, confirmAction } from '../components/ui/ask'
import { Textarea } from '../components/ui/textarea'

const GROUPS: { kind: Provider['kind']; labelKey: string; icon: typeof Boxes }[] = [
  { kind: 'task', labelKey: 'providers.groupTask', icon: Boxes },
  { kind: 'chat', labelKey: 'providers.groupChat', icon: MessageSquare },
  { kind: 'doc', labelKey: 'providers.groupDocs', icon: FileText },
  { kind: 'email', labelKey: 'providers.groupEmail', icon: Mail },
  { kind: 'agent', labelKey: 'providers.groupAgent', icon: Bot },
]

// The secret webhooks are verified with; stored apart from the credential.
const WEBHOOK_SECRET = 'webhookSecret'

export default function ProvidersPage() {
  const { t } = useI18n()
  const { workspaceId, workspaces } = useWorkspace()
  const qc = useQueryClient()
  const { data, isLoading, error } = useQuery({ queryKey: ['providers'], queryFn: api.providers })
  // A flow finished in the system browser shows up as a new connection.
  const [waiting, setWaiting] = useState<{ provider: string; seen: Record<string, string> } | null>(null)
  const { data: connectionsData } = useQuery({
    queryKey: ['connections', workspaceId],
    queryFn: () => api.connections(workspaceId),
    refetchInterval: waiting ? 3000 : false,
  })
  const { data: capabilities } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities })
  const { data: me } = useQuery({ queryKey: ['me', workspaceId], queryFn: () => api.me(workspaceId) })
  const showWebhook = capabilities?.webhook ?? false
  const { data: importsData } = useQuery({
    queryKey: ['imports', workspaceId],
    queryFn: () => api.imports(workspaceId),
    refetchInterval: 5000,
  })
  const { data: importRuntime } = useQuery({
    queryKey: ['import-runtime'],
    queryFn: () => api.importRuntime(),
    refetchInterval: 5000,
  })
  const { data: githubOAuth } = useQuery({
    queryKey: ['github-oauth'],
    queryFn: api.githubOAuthStatus,
    retry: false,
  })
  const { data: oauthStatus } = useQuery({
    queryKey: ['oauth-status'],
    queryFn: api.oauthStatus,
    retry: false,
  })
  const oauthProviders = oauthStatus?.providers ?? []
  const connections = connectionsData?.items ?? []
  const jiraConnection = connections.find((connection) => connection.provider === 'jira')
  const gitlabConnection = connections.find((connection) => connection.provider === 'gitlab')
  const imports = importsData?.items ?? []
  const items = data?.items ?? []
  const [results, setResults] = useState<Record<string, string>>({})
  const [connectFor, setConnectFor] = useState('')
  const [oauthOpen, setOauthOpen] = useState(false)
  const [oauthProvider, setOauthProvider] = useState('')
  const [detailsFor, setDetailsFor] = useState('')
  const [authKind, setAuthKind] = useState('token')
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [token, setToken] = useState('')
  const [baseUrl, setBaseUrl] = useState('')
  const [instance, setInstance] = useState('')
  const [syncDirection, setSyncDirection] = useState('read_write')
  const [webhookSecret, setWebhookSecret] = useState('')
  const [connectionName, setConnectionName] = useState('')
  const [syncState, setSyncState] = useState<Record<string, string>>({})
  const [reauthFor, setReauthFor] = useState<Connection | null>(null)
  const [reauthToken, setReauthToken] = useState('')
  const [editFor, setEditFor] = useState<Connection | null>(null)
  const [editName, setEditName] = useState('')
  const [editBaseUrl, setEditBaseUrl] = useState('')
  const [editInstance, setEditInstance] = useState('')
  const [editEnabled, setEditEnabled] = useState(true)
  const [editFields, setEditFields] = useState<Record<string, string>>({})
  const [editSettings, setEditSettings] = useState<Record<string, string>>({})
  const [connectMsg, setConnectMsg] = useState('')
  const [bindingsFor, setBindingsFor] = useState<Connection | null>(null)
  const [bindingSelection, setBindingSelection] = useState<ResourceSelection>({ instances: [], names: {} })
  const [bindingDirection, setBindingDirection] = useState<'read' | 'read_write'>('read_write')
  const [bindingBacklink, setBindingBacklink] = useState(false)
  const [bindingTrusted, setBindingTrusted] = useState(false)
  const [bindingAccountID, setBindingAccountID] = useState('')
  const [bindingWorkspace, setBindingWorkspace] = useState('')
  const [accountsFor, setAccountsFor] = useState<Connection | null>(null)
  const [accountToken, setAccountToken] = useState('')
  const [accountKind, setAccountKind] = useState('user')
  const [accountLogin, setAccountLogin] = useState('')
  const [accountEmail, setAccountEmail] = useState('')
  const activeProvider = items.find((provider) => provider.id === connectFor)
  const openBindings = (connection: Connection) => {
    setBindingsFor(connection)
    setBindingDirection(connection.syncDirection === 'read' ? 'read' : 'read_write')
    setBindingAccountID('')
    setBindingBacklink(false)
    setBindingTrusted(false)
  }
  // A connection that is new, or updated by installing again, is where the
  // flow landed.
  const startFlow = async (provider: string, path: string) => {
    if (await openFlow(path)) {
      const seen: Record<string, string> = {}
      for (const c of connections) if (c.provider === provider) seen[c.id] = c.updatedAt
      setWaiting({ provider, seen })
    }
  }
  const landed = (connection: Connection) => {
    setConnectFor('')
    setDetailsFor(connection.provider)
    // An installed GitHub App or an authorized account binds nothing until
    // its resources are picked.
    if (items.find((p) => p.id === connection.provider)?.kind === 'task') openBindings(connection)
  }
  useEffect(() => {
    if (!waiting) return
    const done = connections.find((c) => c.provider === waiting.provider && waiting.seen[c.id] !== c.updatedAt)
    if (!done) return
    setWaiting(null)
    landed(done)
  }, [connections, waiting])
  // The web console returns from installing with ?bind=<connection>.
  const bindParam = new URLSearchParams(window.location.search).get('bind')
  useEffect(() => {
    const connection = bindParam ? connections.find((c) => c.id === bindParam) : undefined
    if (!connection) return
    window.history.replaceState(null, '', window.location.pathname)
    landed(connection)
  }, [bindParam, connections])
  const openConnect = (p: Provider) => {
    setConnectFor(p.id)
    // The default tab sets its OAuth app (or GitHub App) up when missing.
    setAuthKind(p.authOptions?.find((option) => option.default)?.kind ?? p.authOptions?.[0]?.kind ?? p.auth)
    setConnectMsg('')
    setShowAdvanced(false)
    setFields({})
    setToken('')
    setBaseUrl('')
    setInstance('')
    setSyncDirection('read_write')
    setConnectionName('')
    setWebhookSecret('')
  }
  // GitHub App and OAuth hand off to GitHub; only the token is typed here.
  const githubFlow = connectFor === 'github' && authKind !== 'token'
  // Authorizing hands off to the platform, which returns to the bindings
  // dialog, so resources and secrets are not typed beforehand.
  const oauthFlow = authKind === 'oauth2' && oauthProviders.includes(connectFor)
  const oauthSetup = authKind === 'oauth2' && !oauthProviders.includes(connectFor)
  const authOptions = activeProvider?.authOptions ?? []
  const selectedAuth = authOptions.find((option) => option.kind === authKind)
  // A site address (Jira) is typed as a credential; any other instance is a
  // resource, bound after connecting.
  const credentialField = (field: { key: string; type?: string }) =>
    (showWebhook || field.key !== 'webhookSecret') && !(field.key === 'instance' && field.type !== 'url')
  // An auth option lists its own fields, even when none remain to type.
  const configFields = selectedAuth
    ? (selectedAuth.fields ?? []).filter(credentialField)
    : (activeProvider?.configFields ?? []).filter(
        (field) => credentialField(field) && !(authKind !== 'token' && authKind !== 'bot' && field.key === 'token'),
      )
  const instanceField = configFields.find((field) => field.key === 'instance')
  const fieldValue = (key: string) => {
    if (fields[key] !== undefined) return fields[key]
    if (key === 'token') return token
    if (key === 'baseUrl') return baseUrl
    if (key === 'instance') return instance
    if (key === 'webhookSecret') return webhookSecret
    return ''
  }
  const setFieldValue = (key: string, value: string) => {
    setFields((prev) => ({ ...prev, [key]: value }))
    if (key === 'token') setToken(value)
    if (key === 'baseUrl') setBaseUrl(value)
    if (key === 'instance') setInstance(value)
    if (key === 'webhookSecret') setWebhookSecret(value)
  }
  const configReady = configFields.length > 0
    ? configFields.every((field) => !field.required || fieldValue(field.key).trim() !== '')
    : Boolean(token)
  const probe = useMutation({
    mutationFn: async (id: string) => ({ id, result: await api.probeProvider(id) }),
    onSuccess: ({ id, result }) =>
      setResults((prev) => ({ ...prev, [id]: result.ok ? 'ok' : result.error || 'failed' })),
    onError: (err, id) => setResults((prev) => ({ ...prev, [id]: errorMessage(err) })),
  })
  const connect = useMutation({
    // Connecting checks and saves the credential; resources are picked
    // afterwards in the bindings dialog, as after OAuth or the GitHub App.
    mutationFn: () =>
      api.connectProvider({
        provider: connectFor,
        token,
        baseUrl: baseUrl || undefined,
        instance: instanceField?.type === 'url' ? instance || undefined : undefined,
        name: connectionName || undefined,
        workspaceId,
        webhookSecret: webhookSecret || undefined,
        fields: { ...fields, syncDirection: syncDirection },
      }),
    onSuccess: (created) => {
      qc.invalidateQueries({ queryKey: ['connections', workspaceId] })
      qc.invalidateQueries({ queryKey: ['connections', 'all'] })
      setToken('')
      setWebhookSecret('')
      setConnectionName('')
      if (activeProvider?.kind === 'task' && created.connection) {
        landed(created.connection)
      } else {
        setConnectMsg(t('providers.connectedChat'))
        setConnectFor('')
      }
    },
    onError: (err) => setConnectMsg(errorMessage(err)),
  })
  const removeConnection = useMutation({
    mutationFn: (id: string) => api.deleteConnection(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['connections', workspaceId] }),
  })
  const registerWebhook = useMutation({
    mutationFn: (connection: Connection) => api.registerWebhook(connection.id),
    onSuccess: (result, connection) =>
      setSyncState((prev) => ({ ...prev, [connection.id]: t('providers.webhooksRegistered', { count: result.webhookIds.length }) })),
    onError: (err, connection) => setSyncState((prev) => ({ ...prev, [connection.id]: errorMessage(err) })),
  })
  const registerBindingWebhook = useMutation({
    mutationFn: ({ connectionId, bindingId }: { connectionId: string; bindingId: string }) =>
      api.registerBindingWebhook(connectionId, bindingId),
    onSuccess: (result, vars) =>
      setSyncState((prev) => ({ ...prev, [vars.connectionId]: `binding webhook ${result.webhookId}` })),
    onError: (err, vars) => setSyncState((prev) => ({ ...prev, [vars.connectionId]: errorMessage(err) })),
  })
  const mergeConnection = useMutation({
    mutationFn: ({ targetId, sourceId }: { targetId: string; sourceId: string }) =>
      api.mergeConnection(targetId, sourceId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['connections', workspaceId] }),
  })
  const copyWebhook = useMutation({
    mutationFn: (connection: Connection) => api.connectionWebhook(connection.id),
    onSuccess: async (result, connection) => {
      try {
        await navigator.clipboard.writeText(result.url)
        setSyncState((prev) => ({ ...prev, [connection.id]: t('providers.webhookCopied') }))
      } catch {
        setSyncState((prev) => ({ ...prev, [connection.id]: result.url }))
      }
    },
    onError: (err, connection) => setSyncState((prev) => ({ ...prev, [connection.id]: errorMessage(err) })),
  })
  const { data: bindingData, isLoading: bindingsLoading } = useQuery({
    queryKey: ['bindings', bindingsFor?.id],
    queryFn: () => api.bindings(bindingsFor!.id),
    enabled: !!bindingsFor,
  })
  const { data: bindingAccountsData } = useQuery({
    queryKey: ['accounts', bindingsFor?.id],
    queryFn: () => api.accounts(bindingsFor!.id),
    enabled: !!bindingsFor,
  })
  const bindingTarget = bindingWorkspace || workspaceId
  const workspaceName = (id: string) => workspaces.find((w) => w.id === id)?.name ?? id
  const addBinding = useMutation({
    mutationFn: async () => {
      for (const externalId of bindingSelection.instances) {
        await api.createBinding(bindingsFor!.id, {
          workspaceId: bindingTarget,
          externalId,
          name: bindingSelection.names[externalId] || externalId,
          direction: bindingDirection,
          accountId: bindingAccountID || undefined,
          settings: {
            ...(bindingBacklink ? { backlink: 'true' } : {}),
            ...(bindingTrusted ? { trustedAuthorsOnly: 'true' } : {}),
          },
        })
      }
      // Sync now, as connecting used to, rather than at the next poll.
      let synced = 0
      for (const externalId of bindingSelection.instances) {
        synced += (await api.workSync(bindingsFor!.provider, externalId, bindingTarget)).synced
      }
      return { bound: bindingSelection.instances.length, synced }
    },
    onSuccess: (result) => {
      setBindingAccountID('')
      setBindingBacklink(false)
      setBindingTrusted(false)
      setConnectMsg(t('providers.boundSynced', { bound: result.bound, count: result.synced }))
      setBindingsFor(null)
      qc.invalidateQueries({ queryKey: ['bindings', bindingsFor?.id] })
      qc.invalidateQueries({ queryKey: ['connections'] })
    },
  })
  const toggleBacklink = useMutation({
    mutationFn: ({ binding, on }: { binding: ConnectionBinding; on: boolean }) => {
      const settings = { ...(binding.settings ?? {}) }
      if (on) settings.backlink = 'true'
      else delete settings.backlink
      return api.patchBinding(binding.id, { settings })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['connections'] }),
  })
  // Group results are commented by default; only the opt-out is stored.
  const toggleGroupComment = useMutation({
    mutationFn: ({ binding, on }: { binding: ConnectionBinding; on: boolean }) => {
      const settings = { ...(binding.settings ?? {}) }
      if (on) delete settings.groupComment
      else settings.groupComment = 'false'
      return api.patchBinding(binding.id, { settings })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['connections'] }),
  })
  const removeBinding = useMutation({
    mutationFn: (id: string) => api.deleteBinding(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['bindings', bindingsFor?.id] })
      qc.invalidateQueries({ queryKey: ['connections'] })
    },
  })
  const { data: accountsData } = useQuery({
    queryKey: ['accounts', accountsFor?.id],
    queryFn: () => api.accounts(accountsFor!.id),
    enabled: !!accountsFor,
  })
  const addAccount = useMutation({
    mutationFn: () =>
      api.createAccount(accountsFor!.id, {
        token: accountToken,
        kind: accountKind,
        login: accountLogin || accountEmail,
        email: accountEmail,
      }),
    onSuccess: () => {
      setAccountToken('')
      setAccountKind('user')
      setAccountLogin('')
      setAccountEmail('')
      qc.invalidateQueries({ queryKey: ['accounts', accountsFor?.id] })
    },
  })
  const makeDefaultAccount = useMutation({
    mutationFn: (id: string) => api.setDefaultAccount(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['accounts', accountsFor?.id] }),
  })
  const removeAccount = useMutation({
    mutationFn: (id: string) => api.deleteAccount(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['accounts', accountsFor?.id] }),
  })
  const syncConnection = useMutation({
    mutationFn: async (connection: Connection) => ({
      id: connection.id,
      result: await api.workSync(connection.provider, connection.instance, workspaceId, connection.id),
    }),
    onSuccess: ({ id, result }) =>
      setSyncState((prev) => ({ ...prev, [id]: t('providers.syncedCount', { count: result.synced }) })),
    onError: (err, connection) => setSyncState((prev) => ({ ...prev, [connection.id]: errorMessage(err) })),
  })
  const reconnect = useMutation({
    mutationFn: async () => {
      if (!reauthFor) throw new Error('no connection selected')
      return api.reconnectConnection(reauthFor.id, { token: reauthToken })
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['connections', workspaceId] })
      setReauthFor(null)
      setReauthToken('')
    },
  })
  const rollbackImport = useMutation({
    mutationFn: (id: string) => api.rollbackImport(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', workspaceId] }),
  })
  const cancelImport = useMutation({
    mutationFn: (id: string) => api.cancelImport(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', workspaceId] }),
  })
  const resumeImport = useMutation({
    mutationFn: (id: string) => api.resumeImport(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', workspaceId] }),
  })
  const createImport = useMutation({
    mutationFn: ({ jql, startAt }: { jql: string; startAt?: number }) =>
      api.createJiraImport(workspaceId, { connectionId: jiraConnection!.id, jql, limit: 100, startAt }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', workspaceId] }),
  })
  const createGitlabImport = useMutation({
    mutationFn: (query: string) =>
      api.createJiraImport(workspaceId, { connectionId: gitlabConnection!.id, jql: query, limit: 100 }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', workspaceId] }),
  })
  const saveEdit = useMutation({
    mutationFn: async () => {
      if (!editFor) throw new Error('no connection selected')
      return api.patchConnection(editFor.id, {
        name: editName,
        baseUrl: editBaseUrl,
        instance: editInstance,
        enabled: editEnabled,
        fields: Object.fromEntries(Object.entries(editFields).filter(([key, value]) => key !== WEBHOOK_SECRET && value.trim())),
        webhookSecret: editFields[WEBHOOK_SECRET]?.trim() || undefined,
        settings: editSettingFields.length > 0 ? editSettings : undefined,
      })
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['connections', workspaceId] })
      setEditFor(null)
    },
  })
  const editAuthFields = (items.find((p) => p.id === editFor?.provider)?.authOptions ?? []).flatMap((option) => option.fields ?? [])
  // The channel is the connection's instance; other editable fields are credentials.
  const editChannelField = editAuthFields.find((field) => field.key === 'channel')
  const editableFields = editAuthFields.filter(
    (field, i, all) => field.edit && field.key !== 'channel' && all.findIndex((other) => other.key === field.key) === i,
  )
  const editSettingFields = items.find((p) => p.id === editFor?.provider)?.settings ?? []
  const bindingOptions = items.find((p) => p.id === bindingsFor?.provider)?.bindingOptions ?? []
  const openEdit = (connection: Connection) => {
    setEditFor(connection)
    setEditName(connection.name)
    setEditBaseUrl(connection.baseUrl ?? '')
    setEditInstance(connection.instance)
    setEditEnabled(connection.enabled)
    setEditFields({})
    // Every declared setting is sent, so a cleared one is cleared.
    const declared = items.find((p) => p.id === connection.provider)?.settings ?? []
    setEditSettings(Object.fromEntries(declared.map((field) => [field.key, connection.settings?.[field.key] ?? ''])))
  }

  return (
    <div className="mx-auto max-w-[1180px] px-6 py-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.providers')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('providers.subtitle')}</p>
        </div>
      </div>

      {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-5 space-y-6">
        {GROUPS.map((group) => {
          const list = items.filter((p) => p.kind === group.kind)
          if (list.length === 0) return null
          return (
            <section key={group.kind}>
              <div className="mb-2 flex items-center gap-2 text-[11px] font-medium uppercase tracking-wider text-muted">
                <group.icon className="h-3.5 w-3.5" />
                {t(group.labelKey)}
                <span className="text-muted/60">({list.length})</span>
              </div>
              <div className="grid grid-cols-2 gap-3">
                {list.map((p) => (
                  <div key={p.id} className="rounded-lg border border-line bg-panel/40 p-3">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <ProviderIcon id={p.id} className="h-3.5 w-3.5 text-accent2" />
                        <span className="text-[13px] font-medium">{p.name}</span>
                      </div>
                      <div className="flex items-center gap-2">
                        <span
                          className={cn(
                            'rounded px-1.5 py-0.5 text-[10px]',
                            connections.some((c) => c.provider === p.id)
                              ? 'bg-ok/10 text-ok'
                              : 'bg-panel2 text-muted',
                          )}
                        >
                          {connections.some((c) => c.provider === p.id)
                            ? t('providers.connectedCount', {
                                count: connections.filter((c) => c.provider === p.id).length,
                              })
                            : t('providers.notConnected')}
                        </span>
                        <span className="font-mono text-[11px] text-muted">{p.id}</span>
                        <button
                          className="rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted hover:text-fg"
                          onClick={() => setDetailsFor(p.id)}
                        >
                          {t('providers.details')}
                        </button>
                      </div>
                    </div>
                    {connections.filter((c) => c.provider === p.id).map((c) => (
                      <div key={c.id} className="mt-1 font-mono text-[10px] text-muted">
                        {t('providers.projectCount', { count: c.allBindings?.length ?? 0 })} · {c.baseUrl || t('providers.defaultUrl')}
                      </div>
                    ))}
                    <div className="mt-2 flex flex-wrap items-center gap-1">
                      <span className="rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted">
                        {t('providers.auth', {
                          auth: (p.authOptions?.length ? p.authOptions : [{ kind: p.auth, labelKey: undefined }])
                            .map((option) => t(option.labelKey ?? `providers.auth.${option.kind}`))
                            .join(' / '),
                        })}
                      </span>
                      {p.capabilities.map((c) => (
                        <span
                          key={c}
                          className={cn(
                            'rounded px-1.5 py-0.5 text-[10px]',
                            'bg-accent/10 text-accent2',
                          )}
                        >
                          {t(`providers.capability.${c}`)}
                        </span>
                      ))}
                      <button
                        className="ml-auto rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted hover:text-fg"
                        onClick={() => openConnect(p)}
                      >
                        {connections.some((c) => c.provider === p.id) ? t('providers.addConnection') : t('providers.connect')}
                      </button>
                      {connections.some((c) => c.provider === p.id) && (
                        <button
                          className="rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted hover:text-fg"
                          onClick={() => probe.mutate(p.id)}
                          disabled={probe.isPending && probe.variables === p.id}
                        >
                          {probe.isPending && probe.variables === p.id
                            ? t('providers.testing')
                            : t('providers.test')}
                        </button>
                      )}
                    </div>
                    {results[p.id] && (
                      <p
                        className={cn(
                          'mt-1.5 truncate text-[10.5px]',
                          results[p.id] === 'ok' ? 'text-ok' : 'text-err',
                        )}
                        title={results[p.id]}
                      >
                        {results[p.id] === 'ok' ? t('providers.credentialWorks') : results[p.id]}
                      </p>
                    )}
                  </div>
                ))}
              </div>
            </section>
          )
        })}
      </div>

      {!isLoading && items.length === 0 && (
        <p className="mt-8 text-[12px] text-muted">{t('providers.empty')}</p>
      )}

      {connectMsg && <p className="mt-4 text-[12px] text-muted">{connectMsg}</p>}

      {detailsFor && (
        <Drawer
          open
          onOpenChange={(open) => !open && setDetailsFor('')}
          title={items.find((provider) => provider.id === detailsFor)?.name ?? detailsFor}
          description={t('providers.detailsDescription')}
        >
      {(() => {
        const provider = items.find((item) => item.id === detailsFor)!
        const own = connections.filter((connection) => connection.provider === detailsFor)
        const isTask = provider.kind === 'task'
        const backlinks = provider.features.includes('pullRequests')
        return (
          <div className="space-y-7">
            <DetailSection title={t('providers.d.connection')}>
              <DetailCard
                title={t('providers.d.teamTitle', { name: provider.name })}
                action={
                  <Button size="sm" variant={own.length ? 'ghost' : 'primary'} onClick={() => openConnect(provider)}>
                    {own.length ? t('providers.addConnection') : t('providers.connect')}
                  </Button>
                }
              >
                {own.length === 0 ? (
                  <p>{t(isTask ? 'providers.d.teamEmptyTask' : 'providers.d.teamEmpty', { name: provider.name })}</p>
                ) : (
                  <div className="space-y-2">
                    {own.map((connection) => (
                      <div key={connection.id} className="flex flex-wrap items-center gap-2 text-[12px]">
                        <span className="font-medium text-fg">{connection.name || provider.name}</span>
                        <span
                          className={cn(
                            'rounded px-1.5 py-0.5 text-[10px]',
                            connection.status === 'connected' ? 'bg-ok/10 text-ok' : connection.status === 'needs_reauth' ? 'bg-warn/10 text-warn' : 'bg-panel2 text-muted',
                          )}
                        >
                          {t(`providers.status.${connection.status}`)}
                        </span>
                        <span className="text-[10.5px] text-muted">
                          {connection.accountLogin ? `@${connection.accountLogin}` : connection.authMethod === 'oauth' || connection.authMethod === 'oauth2' ? t('providers.d.viaOAuth') : t('providers.d.viaToken')}
                        </span>
                        {connection.baseUrl && <span className="truncate font-mono text-[10.5px] text-muted">{connection.baseUrl}</span>}
                        {connection.listener && (
                          <span
                            className={cn('text-[10.5px]', connection.listener === 'connected' ? 'text-ok' : 'text-warn')}
                            title={connection.listener === 'connected' ? undefined : connection.listener}
                          >
                            {t(connection.listener === 'connected' ? 'providers.listenerOn' : 'providers.listenerDown')}
                          </span>
                        )}
                        <div className="ml-auto flex items-center gap-1">
                          {connection.status === 'needs_reauth' && (
                            <Button
                              size="sm"
                              variant="primary"
                              onClick={() => {
                                // Each connection signs in again the way it was made.
                                if (connection.authMethod === 'github_app') {
                                  void startFlow('github', `/api/v1/integrations/github/app/start?${new URLSearchParams({ workspace: workspaceId })}`)
                                } else if (connection.authMethod === 'oauth' || connection.authMethod === 'oauth2') {
                                  const params = new URLSearchParams({ workspace: workspaceId, instance: connection.instance, baseUrl: connection.baseUrl ?? '', name: connection.name, connectionId: connection.id })
                                  void startFlow(connection.provider, `/api/v1/integrations/${connection.provider}/oauth/start?${params}`)
                                } else {
                                  setReauthFor(connection)
                                }
                              }}
                            >
                              {t('providers.reconnect')}
                            </Button>
                          )}
                          {isTask && (
                            <Button size="sm" variant="ghost" disabled={syncConnection.isPending} onClick={() => syncConnection.mutate(connection)}>
                              <RefreshCw className="h-3 w-3" /> {t('providers.sync')}
                            </Button>
                          )}
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => {
                              setEditFor(connection)
                              setEditName(connection.name)
                              setEditBaseUrl(connection.baseUrl ?? '')
                              setEditInstance(connection.instance)
                              setEditEnabled(connection.enabled)
                            }}
                          >
                            {t('providers.edit')}
                          </Button>
                          <button title={t('providers.delete')} className="px-1 text-muted hover:text-err" onClick={() => removeConnection.mutate(connection.id)}>
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                        {syncState[connection.id] && <p className="w-full text-[10.5px] text-muted">{syncState[connection.id]}</p>}
                      </div>
                    ))}
                  </div>
                )}
              </DetailCard>
              {isTask && (
                <PersonalAccount
                  provider={provider}
                  workspaceId={workspaceId}
                  oauthReady={provider.id === 'github' ? Boolean(githubOAuth?.enabled) : oauthProviders.includes(provider.id)}
                  onConfigureOAuth={() => {
                    setConnectFor('')
                    setOauthProvider(provider.id)
                    setOauthOpen(true)
                  }}
                />
              )}
              {isTask && capabilities && capabilities.authMode !== 'none' && (me?.role === 'owner' || me?.role === 'admin') && (
                <MemberAccounts provider={provider} workspaceId={workspaceId} />
              )}
            </DetailSection>

            {isTask && own.length > 0 && (
              <DetailSection title={t('providers.d.sync')}>
                {own.map((connection) => (
                  <DetailCard
                    key={connection.id}
                    title={own.length > 1 ? `${t('providers.d.syncTitle')} · ${connection.name}` : t('providers.d.syncTitle')}
                    description={t('providers.d.syncHint', { name: provider.name })}
                    action={
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => openBindings(connection)}
                      >
                        <Plus className="h-3 w-3" /> {t('providers.d.newSync')}
                      </Button>
                    }
                  >
                    {(connection.allBindings ?? []).length === 0 ? (
                      <p className="text-muted/70">{t('providers.noBindings')}</p>
                    ) : (
                      <div className="divide-y divide-line">
                        {(connection.allBindings ?? []).map((binding) => (
                          <div key={binding.id} className="flex items-center gap-2 py-2 text-[12px]">
                            <span className="min-w-0 truncate text-fg">{binding.name || binding.externalId}</span>
                            <span className="rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted">{workspaceName(binding.workspaceId)}</span>
                            {isTask && binding.direction !== 'read' && (
                              <label className="ml-auto flex items-center gap-1.5 text-[11px] text-muted" title={t('providers.d.groupCommentHint')}>
                                <Switch
                                  checked={binding.settings?.groupComment !== 'false'}
                                  onChange={(on) => toggleGroupComment.mutate({ binding, on })}
                                />
                                {t('providers.d.groupComment')}
                              </label>
                            )}
                            {backlinks && (
                              <label className={cn('flex items-center gap-1.5 text-[11px] text-muted', !(isTask && binding.direction !== 'read') && 'ml-auto')} title={t('providers.d.backlinkHint')}>
                                <Switch
                                  checked={binding.settings?.backlink === 'true'}
                                  onChange={(on) => toggleBacklink.mutate({ binding, on })}
                                />
                                {t('providers.d.backlink')}
                              </label>
                            )}
                            <button
                              className={cn('text-muted hover:text-err', !backlinks && !(isTask && binding.direction !== 'read') && 'ml-auto')}
                              onClick={() => removeBinding.mutate(binding.id)}
                              aria-label={t('providers.delete')}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        ))}
                      </div>
                    )}
                  </DetailCard>
                ))}
              </DetailSection>
            )}

            {own.length > 0 && (
              <DetailSection title={t('providers.d.advanced')}>
                {own.map((connection) => (
                  <details key={connection.id} className="rounded-xl border border-line bg-panel/40 px-4 py-3 text-[12px] text-muted">
                    <summary className="cursor-pointer select-none text-fg">
                      {own.length > 1 ? connection.name : t('providers.d.advancedHint')}
                    </summary>
                    <div className="mt-3 space-y-3">
                      <div className="flex flex-wrap gap-1">
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setAccountsFor(connection)
                            setAccountToken('')
                            setAccountKind('user')
                            setAccountLogin('')
                            setAccountEmail('')
                          }}
                        >
                          <Plug className="h-3 w-3" /> {t('providers.accounts')}
                        </Button>
                        {showWebhook && (
                          <Button size="sm" variant="ghost" disabled={copyWebhook.isPending} onClick={() => copyWebhook.mutate(connection)}>
                            <Copy className="h-3 w-3" /> {t('providers.copyWebhook')}
                          </Button>
                        )}
                        {showWebhook && hasFeature(data?.items, connection.provider, 'webhook.register') && (
                          <Button size="sm" variant="ghost" disabled={registerWebhook.isPending} onClick={() => registerWebhook.mutate(connection)}>
                            {t('providers.registerWebhook')}
                          </Button>
                        )}
                      </div>
                      {connection.status === 'connected' && <ConnectionSyncStatus connectionId={connection.id} />}
                      {showWebhook && <ConnectionDeliveries automationId={connection.id} />}
                {connection.provider === 'jira' && (
                  <div className="mt-2 space-y-1">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={createImport.isPending}
                      onClick={async () => {
                        const jql = await askText({ action: t('providers.importJira'), message: t('providers.importJql'), initial: 'project = ENG ORDER BY updated DESC' })
                        if (jql?.trim()) createImport.mutate({ jql: jql.trim() })
                      }}
                    >
                      {t('providers.importJira')}
                    </Button>
                    {importRuntime && (
                      <span className="text-[10px] text-muted">
                        {t('providers.importRuntime', { active: importRuntime.active, concurrency: importRuntime.concurrency, queued: importRuntime.queued })}
                      </span>
                    )}
                    {imports.filter((batch) => batch.connectionId === connection.id).map((batch) => (
                      <div key={batch.id} className="flex items-center gap-2 text-[10.5px] text-muted">
                        <span>{batch.status}</span>
                        <span>{batch.imported} imported</span>
                        <span>{batch.failed} failed</span>
                        {(batch.status === 'queued' || batch.status === 'running') && (
                          <button className="hover:text-err" onClick={() => cancelImport.mutate(batch.id)}>
                            {t('providers.cancel')}
                          </button>
                        )}
                        {(batch.status === 'failed' || batch.status === 'partial') && batch.nextStartAt > 0 && (
                          <button
                            className="hover:text-fg"
                            onClick={() => resumeImport.mutate(batch.id)}
                          >
                            {t('providers.resume')}
                          </button>
                        )}
                        {batch.status !== 'rolled_back' && (
                          <button className="ml-auto hover:text-err" onClick={() => rollbackImport.mutate(batch.id)}>
                            {t('providers.rollback')}
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                )}
                {connection.provider === 'gitlab' && gitlabConnection && (
                  <div className="mt-2">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={createGitlabImport.isPending}
                      onClick={async () => {
                        const query = await askText({ action: t('providers.importGitlab'), message: t('providers.importGitlabQuery'), initial: 'bug' })
                        if (query?.trim()) createGitlabImport.mutate(query.trim())
                      }}
                    >
                      {t('providers.importGitlab')}
                    </Button>
                  </div>
                )}
                {syncState[connection.id] && (
                  <p className="mt-1 text-[10.5px] text-muted">{syncState[connection.id]}</p>
                )}
                    </div>
                  </details>
                ))}
              </DetailSection>
            )}
          </div>
        )
      })()}

        </Drawer>
      )}



      <Dialog open={!!connectFor} onOpenChange={(open) => !open && setConnectFor('')}>
        <DialogContent
          title={t('providers.connect') + (connectFor ? ` · ${activeProvider?.name ?? connectFor}` : '')}
          description={githubFlow ? undefined : activeProvider?.kind === 'task' ? t('providers.connectHint') : t('providers.connectHintChat')}
        >
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              connect.mutate()
            }}
          >
            {waiting?.provider === connectFor && (
              <p className="rounded-md border border-accent/40 bg-accent/5 px-3 py-2 text-[11.5px] leading-5 text-fg">
                {t('providers.waitingBrowser')}
              </p>
            )}
            {authOptions.length > 1 && (
              <div className="flex flex-wrap gap-1.5">
                {authOptions.map((option) => (
                  <button
                    key={option.kind}
                    type="button"
                    className={`rounded border px-2 py-1 text-[11px] ${authKind === option.kind ? 'border-accent2 text-fg' : 'border-line2 text-muted'}`}
                    onClick={() => setAuthKind(option.kind)}
                  >
                    {t(option.labelKey ?? `providers.auth.${option.kind}`)}
                  </button>
                ))}
              </div>
            )}
            {githubFlow ? (
              <GithubConnect
                onStart={(path) => void startFlow('github', path)}
                onLinking={() => {
                  setConnectFor('')
                  setDetailsFor('github')
                }}
                kind={authKind}
                workspaceId={workspaceId}
                connectionName={connectionName}
                onConnectionName={setConnectionName}
              />
            ) : (
            <>
            {connectFor === 'github' && (
              <p className="rounded-md border border-line2 bg-panel2/40 px-3 py-2.5 text-[11.5px] leading-5 text-muted">
                {t('providers.github.token')}{' '}
                <a className="text-accent2 hover:underline" href="https://github.com/settings/personal-access-tokens/new" target="_blank" rel="noreferrer">
                  {t('providers.github.createToken')}
                </a>
              </p>
            )}
            {oauthSetup && (
              <div className="rounded-md border border-line2 bg-panel2/40 px-3 py-2.5">
                <p className="mb-2 text-[12px] font-medium text-fg">{t('oauthApps.needed', { name: activeProvider?.name ?? connectFor })}</p>
                <OAuthAppForm provider={connectFor} />
              </div>
            )}
            {!oauthSetup && (
            <>
            {configFields.length > 0 ? [
              ...configFields.filter((field) => !field.advanced),
              ...(showAdvanced ? configFields.filter((field) => field.advanced) : []),
            ]
              .map((field, index) => {
              const label = field.labelKey ? t(field.labelKey) : field.label ?? field.key
              const value = fieldValue(field.key)
              return (
                <label key={field.key} className="text-[12px] text-muted">
                  {label}{field.required ? ' *' : ''}
                  {field.type === 'textarea' ? (
                    <Textarea
                      className="mt-1 min-h-20"
                      autoFocus={index === 0}
                      value={value}
                      placeholder={field.placeholder}
                      onChange={(e) => setFieldValue(field.key, e.target.value)}
                    />
                  ) : field.type === 'select' ? (
                    <Select
                      className="mt-1"
                      autoFocus={index === 0}
                      value={value}
                      onChange={(chosen) => setFieldValue(field.key, chosen)}
                    >
                      <option value="">{field.placeholder || '-'}</option>
                      {(field.options ?? []).map((option) => (
                        <option key={option} value={option}>{option}</option>
                      ))}
                    </Select>
                  ) : (
                    <Input
                      className="mt-1"
                      type={field.type === 'password' || field.secret ? 'password' : field.type === 'url' ? 'url' : 'text'}
                      autoFocus={index === 0}
                      value={value}
                      placeholder={field.placeholder}
                      onChange={(e) => setFieldValue(field.key, e.target.value)}
                    />
                  )}
                  {(field.helpKey ? t(field.helpKey) : field.help) && (
                    <span className="mt-1 block text-[10.5px] text-muted/70">
                      {field.helpKey ? t(field.helpKey) : field.help}
                    </span>
                  )}
                </label>
              )
            }) : !selectedAuth && !oauthFlow && (
              <>
                <label className="text-[12px] text-muted">
                  {t('providers.token')}
                  <Input className="mt-1" type="password" autoFocus value={token} onChange={(e) => setToken(e.target.value)} />
                </label>
                <label className="text-[12px] text-muted">
                  {t('providers.baseUrl')}
                  <Input className="mt-1" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.example.com" />
                </label>
              </>
            )}
            {configFields.some((field) => field.advanced) && !showAdvanced && (
              <button type="button" className="self-start text-[11px] text-muted hover:text-fg" onClick={() => setShowAdvanced(true)}>
                {t('providers.advanced')}
              </button>
            )}
            <label className="text-[12px] text-muted">
              {t('providers.connectionName')}
              <Input
                className="mt-1"
                value={connectionName}
                onChange={(e) => setConnectionName(e.target.value)}
                placeholder={activeProvider ? t('providers.connectionNameFor', { name: activeProvider.name }) : t('providers.connectionName')}
              />
            </label>
            {activeProvider?.kind === 'task' && (
              <>
                <label className="text-[12px] text-muted">
                  {t('providers.syncDirection')}
                  <Select
                    className="mt-1"
                    value={syncDirection}
                    onChange={setSyncDirection}
                  >
                    <option value="read_write">{t('providers.syncReadWrite')}</option>
                    <option value="read">{t('providers.syncRead')}</option>
                  </Select>
                </label>
                {!oauthFlow && !configFields.some((field) => field.key === 'webhookSecret') && (
                  <label className="text-[12px] text-muted">
                    {t('providers.webhookSecret')}
                    <Input
                      className="mt-1"
                      type="password"
                      value={webhookSecret}
                      onChange={(e) => setWebhookSecret(e.target.value)}
                      placeholder="optional"
                    />
                  </label>
                )}
              </>
            )}
            </>
            )}
            </>
            )}
            {connect.error && <p className="text-[12px] text-err">{String(connect.error.message)}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setConnectFor('')}>
                {t('common.cancel')}
              </Button>
              {oauthFlow && connectFor !== 'github' && (
                <Button
                  type="button"
                  variant="primary"
                  onClick={() => {
                    const params = new URLSearchParams({
                      workspace: workspaceId,
                      baseUrl: fieldValue('baseUrl'),
                      instance: instanceField?.type === 'url' ? fieldValue('instance') : '',
                      channel: fieldValue('channel'),
                      name: connectionName,
                      syncDirection,
                    })
                    void startFlow(connectFor, `/api/v1/integrations/${connectFor}/oauth/start?${params.toString()}`)
                  }}
                >
                  <Plug className="h-3.5 w-3.5" /> {t('providers.authorizeOAuth')}
                </Button>
              )}
              {(authKind === 'token' || authKind === 'bot') && (
                <Button type="submit" variant="primary" disabled={!configReady || connect.isPending}>
                  {connect.isPending ? t('providers.connecting') : t('providers.connect')}
                </Button>
              )}
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={!!accountsFor} onOpenChange={(open) => !open && setAccountsFor(null)}>
        <DialogContent
          title={`${t('providers.accounts')} · ${accountsFor?.name ?? ''}`}
          description={t('providers.accountsHint')}
        >
          <div className="flex flex-col gap-3">
            <div className="space-y-1">
              {(accountsData?.items ?? []).map((account) => (
                <div key={account.id} className="flex flex-wrap items-center gap-2 rounded border border-line px-2 py-1.5">
                  <span className="text-[12px]">{account.login || account.email || account.id}</span>
                  <span className="rounded bg-panel2 px-1.5 py-0.5 text-[10px]">{account.kind}</span>
                  {account.isDefault && (
                    <span className="rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2">{t('providers.defaultAccount')}</span>
                  )}
                  {!account.isDefault && (
                    <button className="text-[10.5px] text-muted hover:text-fg" onClick={() => makeDefaultAccount.mutate(account.id)}>
                      {t('providers.makeDefault')}
                    </button>
                  )}
                  {!account.isDefault && (
                    <button className="ml-auto text-muted hover:text-err" onClick={() => removeAccount.mutate(account.id)}>
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              ))}
              {(accountsData?.items ?? []).length === 0 && <p className="text-[11.5px] text-muted">{t('providers.noAccounts')}</p>}
            </div>
            {bindingsFor && (
              <div className="border-t border-line pt-3">
                <ResourcePicker
                  provider={bindingsFor.provider}
                  baseUrl={bindingsFor.baseUrl}
                  connectionId={bindingsFor.id}
                  initial={connectionScope(bindingsFor)}
                  workspaceId={bindingTarget}
                  onChange={setBindingSelection}
                />
              </div>
            )}
            <form
              className="flex flex-wrap items-end gap-2"
              onSubmit={(e) => {
                e.preventDefault()
                if (accountToken.trim()) addAccount.mutate()
              }}
            >
              <label className="text-[11px] text-muted">
                {t('providers.accountKind')}
                <Select
                  className="mt-1"
                  value={accountKind}
                  onChange={setAccountKind}
                >
                  <option value="user">{t('providers.accountUser')}</option>
                  <option value="org">{t('providers.accountOrg')}</option>
                  <option value="bot">{t('providers.accountBot')}</option>
                </Select>
              </label>
              <label className="text-[11px] text-muted">
                {t('providers.token')}
                <Input className="mt-1 h-8 w-56" type="password" value={accountToken} onChange={(e) => setAccountToken(e.target.value)} />
              </label>
              <label className="text-[11px] text-muted">
                {t('providers.identityLogin')}
                <Input className="mt-1 h-8 w-32" value={accountLogin} onChange={(e) => setAccountLogin(e.target.value)} />
              </label>
              <label className="text-[11px] text-muted">
                {t('providers.email')}
                <Input className="mt-1 h-8 w-40" value={accountEmail} onChange={(e) => setAccountEmail(e.target.value)} />
              </label>
              <Button type="submit" size="sm" variant="primary" disabled={!accountToken.trim() || addAccount.isPending}>
                {t('common.add')}
              </Button>
            </form>
            {addAccount.error && <p className="text-[11.5px] text-err">{String(addAccount.error.message)}</p>}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={!!bindingsFor} onOpenChange={(open) => !open && setBindingsFor(null)}>
        <DialogContent
          title={`${t('providers.bindings')} · ${bindingsFor?.name ?? ''}`}
          description={t('providers.bindingsHint')}
        >
          <div className="flex flex-col gap-3">
            <div className="space-y-1">
              {bindingsLoading && <p className="text-[11.5px] text-muted">{t('common.loading')}</p>}
              {!bindingsLoading && (bindingData?.items ?? []).length === 0 && (
                <p className="text-[11.5px] text-muted">{t('providers.noBindings')}</p>
              )}
              {(bindingData?.items ?? []).map((binding) => (
                <div key={binding.id} className="flex items-center gap-2 rounded border border-line px-2 py-1.5">
                  <span className="min-w-0 flex-1 truncate text-[12px]">{binding.name || binding.externalId}</span>
                  <span className="font-mono text-[10px] text-muted">{binding.externalId}</span>
                  <span className="rounded border border-line2 px-1.5 py-0.5 text-[10px] text-muted">
                    {workspaceName(binding.workspaceId)}
                  </span>
                  <span className="rounded bg-panel2 px-1.5 py-0.5 text-[10px]">
                    {binding.direction === 'read' ? t('providers.syncRead') : t('providers.syncReadWrite')}
                  </span>
                  {binding.lastError ? (
                    <span className="max-w-40 truncate text-[10px] text-err" title={binding.lastError}>{binding.lastError}</span>
                  ) : binding.lastSyncedAt ? (
                    <span className="text-[10px] text-muted">{formatDateTime(binding.lastSyncedAt)}</span>
                  ) : null}
                  <button
                    className="text-muted hover:text-err"
                    onClick={() => removeBinding.mutate(binding.id)}
                    aria-label="delete binding"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
            {bindingsFor && (
              <div className="border-t border-line pt-3">
                <ResourcePicker
                  provider={bindingsFor.provider}
                  baseUrl={bindingsFor.baseUrl}
                  connectionId={bindingsFor.id}
                  initial={connectionScope(bindingsFor)}
                  workspaceId={bindingTarget}
                  onChange={setBindingSelection}
                />
              </div>
            )}
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault()
                if (bindingSelection.instances.length > 0) addBinding.mutate()
              }}
            >
              <div className="flex flex-wrap items-end gap-2">
              <label className="flex flex-col text-[11px] text-muted">
                {t('providers.bindingWorkspace')}
                <Select
                  className="mt-1"
                  value={bindingTarget}
                  onChange={(chosen) => {
                    setBindingWorkspace(chosen)
                  }}
                >
                  {workspaces.map((w) => (
                    <option key={w.id} value={w.id}>{w.name}</option>
                  ))}
                </Select>
              </label>
              <label className="flex flex-col text-[11px] text-muted">
                {t('providers.syncDirection')}
                <Select
                  className="mt-1"
                  value={bindingDirection}
                  onChange={(chosen) => setBindingDirection(chosen as 'read' | 'read_write')}
                >
                  <option value="read_write">{t('providers.syncReadWrite')}</option>
                  <option value="read">{t('providers.syncRead')}</option>
                </Select>
              </label>
              {(bindingAccountsData?.items ?? []).length > 1 && (
              <label className="flex flex-col text-[11px] text-muted">
                {t('providers.account')}
                <Select
                  className="mt-1"
                  value={bindingAccountID}
                  onChange={setBindingAccountID}
                >
                  <option value="">{t('providers.defaultAccount')}</option>
                  {(bindingAccountsData?.items ?? []).map((account) => (
                    <option key={account.id} value={account.id}>
                      {account.login || account.email || account.id}
                    </option>
                  ))}
                </Select>
              </label>
              )}
              </div>
              {bindingOptions.length > 0 && (
              <div className="flex flex-wrap gap-3">
              {bindingOptions.includes('backlink') && (
              <label className="flex items-center gap-1.5 text-[11px] text-muted">
                <Switch checked={bindingBacklink} onChange={setBindingBacklink} />
                {t('providers.prBacklink')}
              </label>
              )}
              {bindingOptions.includes('trustedAuthorsOnly') && (
              <label className="flex items-center gap-1.5 text-[11px] text-muted">
                <Switch checked={bindingTrusted} onChange={setBindingTrusted} />
                {t('providers.trustedAuthorsOnly')}
              </label>
              )}
              </div>
              )}
              {addBinding.error && <p className="text-[11.5px] text-err">{addBinding.error.message}</p>}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" onClick={() => setBindingsFor(null)}>
                  {(bindingData?.items ?? []).length > 0 ? t('common.done') : t('providers.bindLater')}
                </Button>
                <Button type="submit" variant="primary" disabled={bindingSelection.instances.length === 0 || addBinding.isPending}>
                  {addBinding.isPending ? t('providers.syncing') : t('providers.bindAndSync')}
                </Button>
              </div>
            </form>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={!!reauthFor} onOpenChange={(open) => !open && setReauthFor(null)}>
        <DialogContent
          title={`${t('providers.reconnect')} · ${reauthFor?.name ?? ''}`}
          description={t('providers.reconnectHint')}
        >
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              reconnect.mutate()
            }}
          >
            <label className="text-[12px] text-muted">
              {t('providers.token')}
              <Input
                className="mt-1"
                type="password"
                autoFocus
                value={reauthToken}
                onChange={(e) => setReauthToken(e.target.value)}
              />
            </label>
            {reconnect.error && <p className="text-[12px] text-err">{String(reconnect.error.message)}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setReauthFor(null)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" disabled={!reauthToken || reconnect.isPending}>
                {t('providers.reconnect')}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={!!editFor} onOpenChange={(open) => !open && setEditFor(null)}>
        <DialogContent
          title={`${t('providers.edit')} · ${editFor?.name ?? editFor?.provider ?? ''}`}
          description={t('providers.config')}
        >
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              saveEdit.mutate()
            }}
          >
            <label className="text-[12px] text-muted">
              {t('providers.connectionName')}
              <Input className="mt-1" value={editName} onChange={(e) => setEditName(e.target.value)} />
            </label>
            {/* Chat platforms have no self-hosted API to point at. */}
            {items.find((p) => p.id === editFor?.provider)?.kind !== 'chat' && (
              <label className="text-[12px] text-muted">
                {t('providers.baseUrl')}
                <Input className="mt-1" value={editBaseUrl} onChange={(e) => setEditBaseUrl(e.target.value)} />
              </label>
            )}
            {/* A chat connection's instance is the channel it posts to. */}
            {items.find((p) => p.id === editFor?.provider)?.kind === 'chat' ? (
              <label className="text-[12px] text-muted">
                {t('providers.channel')}
                <Input className="mt-1" value={editInstance} placeholder="C01234567" onChange={(e) => setEditInstance(e.target.value)} />
                {(editChannelField?.helpKey || editChannelField?.help) && (
                  <span className="mt-1 block text-[10.5px] text-muted/70">{editChannelField.helpKey ? t(editChannelField.helpKey) : editChannelField.help}</span>
                )}
              </label>
            ) : (
              <label className="text-[12px] text-muted">
                {t('providers.instance')}
                <Input className="mt-1" value={editInstance} onChange={(e) => setEditInstance(e.target.value)} />
              </label>
            )}
            {/* Credential fields the platform lets change after connecting. */}
            {editableFields.map((field) => (
              <label key={field.key} className="text-[12px] text-muted">
                {field.labelKey ? t(field.labelKey) : field.label ?? field.key}
                <Input
                  className="mt-1"
                  type={field.secret ? 'password' : 'text'}
                  value={editFields[field.key] ?? ''}
                  placeholder={field.placeholder}
                  onChange={(e) => setEditFields((prev) => ({ ...prev, [field.key]: e.target.value }))}
                />
                {(field.helpKey || field.help) && <span className="mt-1 block text-[10.5px] text-muted/70">{field.helpKey ? t(field.helpKey) : field.help}</span>}
              </label>
            ))}
            {/* Connection settings, shown with their values: they are not secret. */}
            {editSettingFields.map((field) =>
              field.type === 'toggle' ? (
                <label key={field.key} className="flex items-start gap-2 text-[12px] text-muted">
                  <Switch
                    checked={editSettings[field.key] === 'true'}
                    onChange={(on) => setEditSettings((prev) => ({ ...prev, [field.key]: on ? 'true' : '' }))}
                  />
                  <span>
                    {field.labelKey ? t(field.labelKey) : field.label ?? field.key}
                    {(field.helpKey || field.help) && <span className="mt-0.5 block text-[10.5px] text-muted/70">{field.helpKey ? t(field.helpKey) : field.help}</span>}
                  </span>
                </label>
              ) : (
                <label key={field.key} className="text-[12px] text-muted">
                  {field.labelKey ? t(field.labelKey) : field.label ?? field.key}
                  <Input
                    className="mt-1"
                    type={field.type === 'url' ? 'url' : 'text'}
                    value={editSettings[field.key] ?? ''}
                    placeholder={field.placeholder}
                    onChange={(e) => setEditSettings((prev) => ({ ...prev, [field.key]: e.target.value }))}
                  />
                  {(field.helpKey || field.help) && <span className="mt-1 block text-[10.5px] text-muted/70">{field.helpKey ? t(field.helpKey) : field.help}</span>}
                </label>
              ),
            )}
            {showWebhook && !editableFields.some((field) => field.key === WEBHOOK_SECRET) && (
              <label className="text-[12px] text-muted">
                {t('providers.webhookSecret')}
                <Input
                  className="mt-1"
                  type="password"
                  autoComplete="off"
                  value={editFields[WEBHOOK_SECRET] ?? ''}
                  placeholder={t('providers.webhookSecretKeep')}
                  onChange={(e) => setEditFields((prev) => ({ ...prev, [WEBHOOK_SECRET]: e.target.value }))}
                />
                <span className="mt-1 block text-[10.5px] text-muted/70">{t('providers.webhookSecretEditHint')}</span>
              </label>
            )}
            <label className="flex items-center gap-2 text-[12px] text-muted">
              <Switch checked={editEnabled} onChange={setEditEnabled} />
              {t('providers.enabled')}
            </label>
            {saveEdit.error && <p className="text-[12px] text-err">{String(saveEdit.error.message)}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setEditFor(null)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" disabled={saveEdit.isPending}>
                {t('providers.save')}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
      <OAuthAppsDialog open={oauthOpen} onOpenChange={setOauthOpen} provider={oauthProvider} />
    </div>
  )
}

function ConnectionDeliveries({ automationId }: { automationId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: ['webhook-deliveries', automationId],
    queryFn: () => api.webhookDeliveries(automationId),
    refetchInterval: 15000,
  })
  const replay = useMutation({
    mutationFn: (id: string) => api.replayWebhookDelivery(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['webhook-deliveries', automationId] }),
  })
  const deliveries = data?.items ?? []
  if (!deliveries.length) return null
  return (
    <div className="mt-2 rounded border border-line bg-panel2/40 p-2">
      <p className="text-[10.5px] uppercase tracking-wider text-muted/70">{t('providers.webhookDeliveries')}</p>
      {deliveries.slice(0, 5).map((item) => (
        <div key={item.id} className="mt-1 flex items-center gap-2 text-[10.5px]">
          <span
            className={
              item.status === 'accepted'
                ? 'text-ok'
                : item.status === 'error'
                  ? 'text-err'
                  : 'text-muted'
            }
          >
            {item.status}
          </span>
          <span className="text-muted">{item.kind}</span>
          <span className="truncate text-muted/70">{item.reason}</span>
          <span className="ml-auto font-mono text-[10px] text-muted/60">
            {formatTime(item.createdAt)}
          </span>
          <button
            className="text-accent2 hover:underline"
            onClick={() => replay.mutate(item.id)}
          >
            replay
          </button>
        </div>
      ))}
    </div>
  )
}
function ConnectionSyncStatus({ connectionId }: { connectionId: string }) {
  const { t } = useI18n()
  const { data } = useQuery({
    queryKey: ['sync-status', connectionId],
    queryFn: () => api.connectionSyncStatus(connectionId),
    refetchInterval: 30000,
  })
  const cursor = data?.cursor
  if (!cursor) return null
  return (
    <div className="mt-1 flex flex-wrap items-center gap-1 text-[10.5px] text-muted">
      <span>{t('providers.sync')}</span>
      <span>{cursor.lastSyncedAt ? formatDateTime(cursor.lastSyncedAt) : t('providers.notSynced')}</span>
      {cursor.lastError ? (
        <span className="text-err">Error: {cursor.lastError}</span>
      ) : (
        <span className="text-ok">OK</span>
      )}
      {data?.intervalMinutes ? (
        <span title={data.webhookLive ? t('providers.syncLiveHint') : undefined}>
          ·{' '}
          {data.webhookLive
            ? t('providers.syncLive', { minutes: data.intervalMinutes })
            : t('providers.syncEvery', { minutes: data.intervalMinutes })}
        </span>
      ) : null}
    </div>
  )
}

/**
 * Connects GitHub through the App or OAuth. Both hand off to GitHub; when
 * the App or the OAuth app is missing, this sets it up first instead of
 * asking for environment variables.
 */
function GithubConnect({
  onStart,
  onLinking,
  kind,
  workspaceId,
  connectionName,
  onConnectionName,
}: {
  onStart: (path: string) => void
  /** Linking a personal account went to the browser; its card shows the result. */
  onLinking: () => void
  kind: string
  workspaceId: string
  connectionName: string
  onConnectionName: (name: string) => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data: app } = useQuery({ queryKey: ['github-app'], queryFn: api.githubAppStatus, retry: false })
  const { data: oauth } = useQuery({ queryKey: ['github-oauth'], queryFn: api.githubOAuthStatus, retry: false })
  const { data: caps } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities, retry: false })
  const forget = useMutation({
    mutationFn: api.deleteGithubApp,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['github-app'] })
      qc.invalidateQueries({ queryKey: ['github-oauth'] })
    },
  })
  const box = 'rounded-md border border-line2 bg-panel2/40 px-3 py-2.5 text-[11.5px] leading-5 text-muted'
  const link = 'text-accent2 underline-offset-2 hover:underline'
  const go = (path: string, params: Record<string, string>) => {
    onStart(`/api/v1/integrations/github/${path}?${new URLSearchParams({ workspace: workspaceId, ...params })}`)
  }
  const nameField = (
    <label className="text-[12px] text-muted">
      {t('providers.connectionName')}
      <Input
        className="mt-1"
        value={connectionName}
        onChange={(e) => onConnectionName(e.target.value)}
        placeholder={t('providers.connectionNameFor', { name: 'GitHub' })}
      />
    </label>
  )

  if (kind === 'oauth2') {
    if (!oauth?.enabled) {
      return (
        <div className={box}>
          <p className="font-medium text-fg">{t('providers.github.oauthMissingTitle')}</p>
          <p className="mb-2.5 mt-1">{t('providers.github.oauthMissing')}</p>
          <OAuthAppForm provider="github" />
        </div>
      )
    }
    return (
      <>
        <p className={box}>{t('providers.github.oauthPersonal')}</p>
        <Button
          type="button"
          variant="primary"
          onClick={() => void openFlow(`/api/v1/integrations/github/oauth/start?${new URLSearchParams({ workspace: workspaceId, memberId: 'me' })}`).then(onLinking)}
        >
          <Plug className="h-3.5 w-3.5" /> {t('providers.github.linkAccount')}
        </Button>
      </>
    )
  }

  if (!app?.enabled) {
    return (
      <>
        <div className={box}>
          <p className="font-medium text-fg">{t('providers.github.appSetupTitle')}</p>
          <p className="mt-1">{t('providers.github.appSetup')}</p>
          {!caps?.webhook && <p className="mt-2 text-[10.5px] text-muted/80">{t('providers.github.appPolling')}</p>}
          <p className="mt-1 text-[10.5px] text-muted/80">{t('providers.github.appEnv')}</p>
        </div>
        <Button type="button" variant="primary" onClick={() => go('app/manifest', {})}>
          <Plug className="h-3.5 w-3.5" /> {t('providers.github.createApp')}
        </Button>
      </>
    )
  }
  return (
    <>
      <div className={box}>
        <p>{t('providers.github.appReady')}</p>
        <p className="mt-1.5 flex flex-wrap items-center gap-x-3 text-[11px]">
          <a className={link} href={app.htmlUrl} target="_blank" rel="noreferrer">{app.slug} ↗</a>
          {app.source === 'console' && (
            <button
              type="button"
              className="text-muted hover:text-err"
              disabled={forget.isPending}
              onClick={async () => {
                if (await confirmAction({ action: t('providers.github.forgetApp'), message: t('providers.github.forgetConfirm'), danger: true })) forget.mutate()
              }}
            >
              {t('providers.github.forgetApp')}
            </button>
          )}
        </p>
      </div>
      {nameField}
      <Button type="button" variant="primary" onClick={() => go('app/start', { name: connectionName })}>
        <Plug className="h-3.5 w-3.5" /> {t('providers.installGithubApp')}
      </Button>
    </>
  )
}

/** Providers whose OAuth can link a member's own account (see completeMemberOAuth). */
const MEMBER_OAUTH = ['github', 'gitlab', 'jira', 'linear']

function DetailSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h3 className="mb-2.5 text-[12px] font-medium text-fg">{title}</h3>
      <div className="space-y-3">{children}</div>
    </section>
  )
}

function DetailCard({ title, description, action, children }: { title: string; description?: string; action?: ReactNode; children?: ReactNode }) {
  return (
    <div className="rounded-xl border border-line bg-panel/40 px-4 py-3.5">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <p className="text-[13px] font-medium text-fg">{title}</p>
          {description && <p className="mt-1 text-[11.5px] leading-5 text-muted">{description}</p>}
        </div>
        {action}
      </div>
      {children && <div className="mt-3 text-[11.5px] leading-5 text-muted">{children}</div>}
    </div>
  )
}

/**
 * The viewer's own account on a platform. Linked, what they create there
 * and what is assigned to them follows them, instead of the team bot.
 */
function PersonalAccount({
  provider,
  workspaceId,
  oauthReady,
  onConfigureOAuth,
}: {
  provider: Provider
  workspaceId: string
  oauthReady: boolean
  onConfigureOAuth: () => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data: me } = useQuery({ queryKey: ['me', workspaceId], queryFn: () => api.me(workspaceId) })
  const { data } = useQuery({ queryKey: ['member-identities', workspaceId], queryFn: () => api.memberIdentities(workspaceId) })
  const mine = (data?.items ?? []).filter((item) => item.provider === provider.id && item.memberId === me?.name)
  const [login, setLogin] = useState('')
  const [token, setToken] = useState('')
  const invalidate = () => qc.invalidateQueries({ queryKey: ['member-identities', workspaceId] })
  const unlink = useMutation({
    mutationFn: async () => {
      for (const item of mine) await api.deleteMemberIdentity(item.id)
    },
    onSuccess: invalidate,
  })
  // Platforms without OAuth link with a username and a personal token,
  // which the plane checks before saving.
  const linkWithToken = useMutation({
    mutationFn: () =>
      api.createMemberIdentity(workspaceId, {
        memberId: me?.name ?? 'me',
        provider: provider.id,
        externalId: login.trim(),
        login: login.trim(),
        token: token.trim(),
      }),
    onSuccess: () => {
      setLogin('')
      setToken('')
      void invalidate()
    },
  })
  const viaOAuth = MEMBER_OAUTH.includes(provider.id)
  const link = () => {
    const params = new URLSearchParams({ workspace: workspaceId, memberId: me?.name ?? 'me' })
    void openFlow(`/api/v1/integrations/${provider.id}/oauth/start?${params}`)
  }
  const linked = mine[0]?.login
  return (
    <DetailCard
      title={t('providers.d.personalTitle', { name: provider.name })}
      description={linked ? t('providers.d.personalLinked', { login: linked }) : t('providers.d.personalHint', { name: provider.name })}
      action={
        linked ? (
          <Button size="sm" variant="ghost" disabled={unlink.isPending} onClick={() => unlink.mutate()}>
            {t('providers.d.unlink')}
          </Button>
        ) : viaOAuth && oauthReady ? (
          <Button size="sm" variant="primary" onClick={link}>
            {t('providers.d.link', { name: provider.name })}
          </Button>
        ) : undefined
      }
    >
      {!linked && !viaOAuth && (
        <form
          className="flex flex-wrap items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (login.trim() && token.trim()) linkWithToken.mutate()
          }}
        >
          <Input className="h-7 w-40" placeholder={t('providers.d.username')} value={login} onChange={(e) => setLogin(e.target.value)} />
          <Input
            className="h-7 min-w-0 flex-1"
            type="password"
            placeholder={t('providers.d.personalToken', { name: provider.name })}
            value={token}
            onChange={(e) => setToken(e.target.value)}
          />
          <Button type="submit" size="sm" variant="primary" disabled={!login.trim() || !token.trim() || linkWithToken.isPending}>
            {t('providers.d.link', { name: provider.name })}
          </Button>
          {linkWithToken.error && <p className="w-full text-[11px] text-err">{errorMessage(linkWithToken.error)}</p>}
        </form>
      )}
      {!linked && viaOAuth && !oauthReady && (
        <p>
          {t('providers.d.personalNeedsOAuth', { name: provider.name })}{' '}
          <button type="button" className="text-accent2 underline-offset-2 hover:underline" onClick={onConfigureOAuth}>
            {t('providers.github.configureOAuth')}
          </button>
        </p>
      )}
    </DetailCard>
  )
}

/**
 * Everyone's accounts on a platform, for admins of a team plane: who work
 * can be assigned to. An admin may name a member's account here; a token is
 * only ever added by its owner, in their own card above.
 */
function MemberAccounts({ provider, workspaceId }: { provider: Provider; workspaceId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['member-identities', workspaceId], queryFn: () => api.memberIdentities(workspaceId) })
  const items = (data?.items ?? []).filter((item) => item.provider === provider.id)
  const [member, setMember] = useState('')
  const [login, setLogin] = useState('')
  const invalidate = () => qc.invalidateQueries({ queryKey: ['member-identities', workspaceId] })
  const add = useMutation({
    mutationFn: () =>
      api.createMemberIdentity(workspaceId, { memberId: member.trim(), provider: provider.id, externalId: login.trim(), login: login.trim() }),
    onSuccess: () => {
      setMember('')
      setLogin('')
      void invalidate()
    },
  })
  const remove = useMutation({ mutationFn: (id: string) => api.deleteMemberIdentity(id), onSuccess: invalidate })
  return (
    <DetailCard title={t('providers.d.membersTitle')} description={t('providers.d.membersHint', { name: provider.name })}>
      {items.length === 0 ? (
        <p>{t('providers.d.membersEmpty')}</p>
      ) : (
        <div className="divide-y divide-line border-t border-line">
          {items.map((item) => (
            <div key={item.id} className="flex items-center gap-3 py-1.5">
              <span className="w-32 truncate text-fg">{item.memberId}</span>
              <span className="min-w-0 flex-1 truncate font-mono">@{item.login || item.externalId}</span>
              <button className="text-muted hover:text-err" title={t('providers.d.unlink')} onClick={() => remove.mutate(item.id)}>
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
        </div>
      )}
      <form
        className="mt-2 flex flex-wrap items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (member.trim() && login.trim()) add.mutate()
        }}
      >
        <Input className="h-7 w-32" placeholder={t('providers.d.member')} value={member} onChange={(e) => setMember(e.target.value)} />
        <Input
          className="h-7 min-w-0 flex-1"
          placeholder={t('providers.d.memberLogin', { name: provider.name })}
          value={login}
          onChange={(e) => setLogin(e.target.value)}
        />
        <Button type="submit" size="sm" disabled={!member.trim() || !login.trim() || add.isPending}>
          {t('common.add')}
        </Button>
        {(add.error || remove.error) && <p className="w-full text-[11px] text-err">{errorMessage(add.error ?? remove.error)}</p>}
      </form>
    </DetailCard>
  )
}
