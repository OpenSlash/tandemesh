import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { api, hasFeature, type Connection } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Input } from './ui/input'
import { ApiError } from '../lib/errors'

function useDebounced<T>(value: T, ms = 400) {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), ms)
    return () => clearTimeout(timer)
  }, [value, ms])
  return debounced
}

/** Accepts a group slug or any platform URL inside it (its first path segment). */
export function groupSlug(input: string) {
  const value = input.trim()
  if (!value.includes('://')) return value.replace(/^\/+|\/+$/g, '')
  try {
    return new URL(value).pathname.split('/').filter(Boolean)[0] ?? ''
  } catch {
    return value
  }
}

/** True when one scope contains the other ("acme" covers "acme/p1"). */
function overlaps(a: string, b: string) {
  return a === b || a.startsWith(b + '/') || b.startsWith(a + '/')
}

/** The scope a connection was set up with, from its instance or a binding. */
export function connectionScope(conn?: Connection) {
  return conn?.instance || conn?.allBindings?.[0]?.externalId || conn?.bindings?.[0]?.externalId || ''
}

export interface ResourceSelection {
  /** Binding external IDs, as the platform's catalog names them. */
  instances: string[]
  names: Record<string, string>
}

/**
 * Picks the platform resources to bind to a Tandemesh workspace. Platforms
 * with a catalog list groups (Plane workspace, GitHub owner, GitLab
 * namespace, Linear organization, Jira site) and their resources; others,
 * or a connection whose credentials are not filled in yet, take a typed ID.
 * A resource bound to another Tandemesh workspace cannot be picked: one
 * resource belongs to one workspace.
 */
export function ResourcePicker({
  provider,
  token = '',
  baseUrl = '',
  connectionId,
  initial = '',
  placeholder,
  label,
  workspaceId,
  onChange,
}: {
  provider: string
  token?: string
  baseUrl?: string
  connectionId?: string
  /** A scope already known for this connection; preselects its group. */
  initial?: string
  placeholder?: string
  /** What the resource is, such as Repository; defaults to a generic name. */
  label?: string
  /** The Tandemesh workspace the resources will be bound to. */
  workspaceId: string
  onChange: (selection: ResourceSelection) => void
}) {
  const { t } = useI18n()
  const { workspaces: tandemeshWorkspaces } = useWorkspace()
  const { data: providerList } = useQuery({ queryKey: ['providers'], queryFn: api.providers })
  const creds = { token: useDebounced(token), baseUrl: useDebounced(baseUrl), connectionId }
  const canQuery = Boolean(creds.token || connectionId)
  const catalog = hasFeature(providerList?.items, provider, 'catalog') && canQuery

  const [manual, setManual] = useState(initial)
  const [groupInput, setGroupInput] = useState(groupSlug(initial))
  const [selected, setSelected] = useState<string[]>([])
  // Wait for a pause in typing: a half-typed slug is a group the platform denies.
  const debouncedGroup = useDebounced(groupInput, 800)
  const typing = debouncedGroup !== groupInput
  const group = groupSlug(debouncedGroup)

  useEffect(() => {
    setManual(initial)
    setGroupInput(groupSlug(initial))
  }, [initial, provider])

  const groups = useQuery({
    queryKey: ['catalog', provider, creds.baseUrl, connectionId, creds.token ? 'token' : '', 'groups'],
    queryFn: () => api.catalog(provider, creds),
    enabled: catalog,
    retry: false,
    staleTime: 5 * 60 * 1000,
  })
  const groupList = groups.data?.workspaces ?? []
  // A single group (a Jira site, a Linear organization) needs no choosing.
  useEffect(() => {
    const only = groupList.length === 1 ? groupList[0].slug ?? groupList[0].id : ''
    if (only && groupSlug(groupInput) !== only) setGroupInput(only)
  }, [groupList, groupInput])

  const items = useQuery({
    queryKey: ['catalog', provider, creds.baseUrl, connectionId, creds.token ? 'token' : '', group],
    queryFn: () => api.catalog(provider, { ...creds, workspace: group }),
    enabled: catalog && Boolean(group),
    retry: false,
    staleTime: 60 * 1000,
  })
  const itemList = (items.data?.projects ?? []).filter((item) => item.instance)
  const listedGroup = groupList.find((item) => (item.slug ?? item.id) === group)
  // When the platform cannot list groups (Plane often), a typed group binds
  // as itself; a listed one binds only if the catalog says it can.
  const groupInstance = listedGroup ? listedGroup.instance ?? '' : groupList.length === 0 ? group : ''
  const showGroupRow = Boolean(groupInstance) && (Boolean(listedGroup) || itemList.length > 0)

  const { data: allConnections } = useQuery({ queryKey: ['connections', 'all'], queryFn: () => api.connections('all') })
  const bound = useMemo(
    () =>
      (allConnections?.items ?? [])
        .filter((c) => c.provider === provider)
        .flatMap((c) => c.allBindings ?? [])
        .filter((b) => b.enabled),
    [allConnections, provider],
  )
  const workspaceName = (id: string) => tandemeshWorkspaces.find((w) => w.id === id)?.name ?? id

  /** Where an instance is already bound, if anywhere. */
  const boundTo = (instance: string) => {
    const here = bound.find((b) => b.workspaceId === workspaceId && b.externalId === instance)
    if (here) return { here: true, name: workspaceName(workspaceId) }
    const elsewhere = bound.find((b) => b.workspaceId !== workspaceId && overlaps(b.externalId, instance))
    return elsewhere ? { here: false, name: workspaceName(elsewhere.workspaceId) } : null
  }

  useEffect(() => {
    setSelected([])
  }, [group, provider])
  useEffect(() => {
    if (!catalog) {
      const value = manual.trim()
      onChange({ instances: value ? [value] : [], names: {} })
      return
    }
    const names: Record<string, string> = {}
    for (const item of itemList) names[item.instance!] = item.name
    if (groupInstance) names[groupInstance] = listedGroup?.name ?? group
    // A resource bound since it was ticked (just added) is no longer a pick.
    onChange({ instances: selected.filter((instance) => !boundTo(instance)), names })
    // onChange is a fresh closure on every parent render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [catalog, manual, selected, items.data, bound, workspaceId])

  if (!catalog) {
    return (
      <label className="text-[12px] text-muted">
        {label ?? t('resource.manual')}
        <Input className="mt-1" value={manual} placeholder={placeholder ?? 'owner/repo'} onChange={(e) => setManual(e.target.value)} />
        {hasFeature(providerList?.items, provider, 'catalog') && (
          <span className="mt-1 block text-[10.5px] text-muted/70">{t('resource.needCredentials')}</span>
        )}
      </label>
    )
  }

  const toggle = (instance: string) =>
    setSelected((prev) => (prev.includes(instance) ? prev.filter((x) => x !== instance) : [...prev, instance]))
  const wholeGroup = Boolean(groupInstance) && selected.includes(groupInstance)

  const row = (instance: string, label: string, hint?: string, forceDisabled = false) => {
    const status = boundTo(instance)
    const disabled = forceDisabled || Boolean(status)
    return (
      <label key={instance} className={`flex items-start gap-2 rounded px-1.5 py-1 text-[12px] ${disabled ? 'opacity-50' : 'hover:bg-panel2/60'}`}>
        <input
          type="checkbox"
          className="mt-0.5"
          checked={status?.here || selected.includes(instance) || (forceDisabled && wholeGroup)}
          disabled={disabled}
          onChange={() => toggle(instance)}
        />
        <span className="min-w-0 flex-1">
          <span className="text-fg">{label}</span>
          {hint && <span className="block text-[10.5px] text-muted/70">{hint}</span>}
        </span>
        {status && (
          <span className="shrink-0 text-[10.5px] text-muted">
            {status.here ? t('resource.boundHere') : t('resource.boundTo', { workspace: status.name })}
          </span>
        )}
      </label>
    )
  }

  return (
    <div className="flex flex-col gap-3">
      {groupList.length !== 1 && (
        <label className="text-[12px] text-muted">
          {t('resource.group')} *
          {groupList.length > 0 ? (
            <select
              className="mt-1 h-8 w-full rounded-md border border-line2 bg-panel px-2 text-[12px]"
              value={group}
              onChange={(e) => setGroupInput(e.target.value)}
            >
              <option value="">{t('resource.selectGroup')}</option>
              {groupList.map((item) => (
                <option key={item.id} value={item.slug ?? item.id}>{item.name}</option>
              ))}
            </select>
          ) : (
            <Input className="mt-1" value={groupInput} onChange={(e) => setGroupInput(e.target.value)} placeholder="my-workspace" />
          )}
          {groupList.length === 0 && <span className="mt-1 block text-[10.5px] text-muted/70">{t('resource.groupHint')}</span>}
        </label>
      )}
      {groups.isFetching && groupList.length === 0 && <Loader2 className="h-3 w-3 animate-spin text-muted" />}
      {group && (
        <div className="text-[12px] text-muted">
          <span className="flex items-center gap-1.5">
            {t('resource.items')} *
            {items.isFetching && <Loader2 className="h-3 w-3 animate-spin" />}
          </span>
          {items.error && !typing && (
            <span className="mt-1 block text-[10.5px] text-err">
              {items.error instanceof ApiError && [403, 404].includes(items.error.upstreamStatus)
                ? t('resource.groupDenied', { group })
                : t('resource.itemsFailed', { error: items.error.message })}
            </span>
          )}
          {(showGroupRow || itemList.length > 0) && !items.isFetching && (
            <div className="mt-1 max-h-56 overflow-y-auto rounded-md border border-line2 p-1">
              {showGroupRow && row(groupInstance, listedGroup && itemList.length === 0 ? listedGroup.name : t('resource.wholeGroup'), t('resource.wholeGroupHint'))}
              {showGroupRow && itemList.length > 0 && <div className="my-1 border-t border-line2" />}
              {itemList.map((item) => row(item.instance!, item.name, undefined, wholeGroup))}
            </div>
          )}
          {!showGroupRow && itemList.length === 0 && items.isSuccess && (
            <span className="mt-1 block text-[10.5px] text-muted/70">{t('resource.empty')}</span>
          )}
        </div>
      )}
    </div>
  )
}
