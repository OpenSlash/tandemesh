import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Text, View } from 'react-native'
import { TandemeshClient, type Machine, type UsageSummary } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme } from '../lib/theme'
import { OsIcon, RuntimeIcon, StatusDot } from './HostIcons'
import { MetaText, Row } from './ui/row'
import { useStatusLabel } from './Status'

// The web counts a machine offline once its heartbeat is this old, whatever its status says.
const STALE_MS = 45000

function compact(value: number) {
  if (value >= 1e6) return `${(value / 1e6).toFixed(1)}M`
  if (value >= 1e3) return `${(value / 1e3).toFixed(1)}k`
  return String(value)
}

function useLoad<T>(load: (client: TandemeshClient) => Promise<T>) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const [value, setValue] = useState<T | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    let cancelled = false
    const client = new TandemeshClient(host, token)
    load(client.saved)
      .then((kept) => {
        if (!cancelled) setValue((current) => current ?? kept)
      })
      .catch(() => {
        // Nothing kept: the plane's answer comes first.
      })
    load(client)
      .then((next) => {
        if (!cancelled) setValue(next)
      })
      .catch((nextError) => {
        if (!cancelled) setError(userFacingError(nextError, t))
      })
    return () => {
      cancelled = true
    }
  }, [host, token, load, t])
  return { value, error }
}

const loadMachines = async (client: TandemeshClient) => (await client.machines()).items

/** Machines, read-only: online or not, and which agents are ready on each. */
export function MachineList() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const statusLabel = useStatusLabel()
  const { value: machines, error } = useLoad<Machine[]>(loadMachines)

  if (error && !machines) return <Text className="p-4 text-err text-sm">{error}</Text>
  if (!machines) return <ActivityIndicator className="mt-8" color={colors.muted} />
  if (machines.length === 0) return <Text className="p-4 text-muted text-base">{t('settings.noMachines')}</Text>
  const now = Date.now()
  return (
    <View>
      {machines.map((machine) => {
        const fresh = machine.lastSeen ? now - new Date(machine.lastSeen).getTime() < STALE_MS : true
        const status = machine.status === 'online' && !fresh ? 'offline' : machine.status
        const ready = (machine.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
        return (
          <Row
            key={machine.id}
            title={machine.name}
            leading={<OsIcon labels={machine.labels} size={15} color={colors.fgSoft} />}
            trailing={
              <View className="flex-row items-center gap-1.5">
                <StatusDot tone={status === 'online' ? 'ok' : status === 'draining' ? 'warn' : 'off'} />
                <Text className="text-muted text-sm">{statusLabel(status)}</Text>
              </View>
            }
            meta={
              ready.length ? (
                <View className="flex-row flex-wrap gap-2.5">
                  {ready.map((runtime) => (
                    <View key={runtime.id} className="flex-row items-center gap-1">
                      <RuntimeIcon registryId={runtime.registryId} name={runtime.name || runtime.id} size={12} color={colors.muted} />
                      <MetaText>{runtime.name || runtime.id}</MetaText>
                    </View>
                  ))}
                </View>
              ) : (
                <MetaText>{t('settings.noRuntimes')}</MetaText>
              )
            }
          />
        )
      })}
    </View>
  )
}

/** Runs and tokens of the current workspace over the last 30 days. */
export function UsageView() {
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const { colors } = useTheme()
  const load = useMemo(() => (client: TandemeshClient) => client.usage(workspace.id), [workspace.id])
  const { value: usage, error } = useLoad<UsageSummary>(load)

  if (error) return <Text className="p-4 text-err text-sm">{error}</Text>
  if (!usage) return <ActivityIndicator className="mt-8" color={colors.muted} />
  return (
    <View>
      <Text className="px-4 pt-4 text-muted text-sm">{t('settings.usage30d')} · {workspace.name}</Text>
      <View className="flex-row border-line mt-2.5 border-t-hairline border-b-hairline">
        {[
          [t('settings.usageRuns'), usage.runs],
          [t('settings.usageIn'), usage.inputTokens],
          [t('settings.usageOut'), usage.outputTokens],
        ].map(([label, value]) => (
          <View key={String(label)} className="flex-1 px-4 py-3.5 gap-1">
            <Text className="text-fg text-[22px] font-semibold">{compact(Number(value))}</Text>
            <Text className="text-muted text-xs">{label}</Text>
          </View>
        ))}
      </View>
    </View>
  )
}
