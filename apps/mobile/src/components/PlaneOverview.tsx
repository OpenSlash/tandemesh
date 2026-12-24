import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native'
import { TandemeshClient, type Machine, type UsageSummary } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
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
    load(new TandemeshClient(host, token))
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
  const styles = useMemo(() => makeStyles(colors), [colors])
  const statusLabel = useStatusLabel()
  const { value: machines, error } = useLoad<Machine[]>(loadMachines)

  if (error) return <Text style={styles.error}>{error}</Text>
  if (!machines) return <ActivityIndicator style={styles.spinner} color={colors.muted} />
  if (machines.length === 0) return <Text style={styles.empty}>{t('settings.noMachines')}</Text>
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
              <View style={styles.status}>
                <StatusDot tone={status === 'online' ? 'ok' : status === 'draining' ? 'warn' : 'off'} />
                <Text style={styles.statusText}>{statusLabel(status)}</Text>
              </View>
            }
            meta={
              ready.length ? (
                <View style={styles.runtimes}>
                  {ready.map((runtime) => (
                    <View key={runtime.id} style={styles.runtime}>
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
  const styles = useMemo(() => makeStyles(colors), [colors])
  const load = useMemo(() => (client: TandemeshClient) => client.usage(workspace.id), [workspace.id])
  const { value: usage, error } = useLoad<UsageSummary>(load)

  if (error) return <Text style={styles.error}>{error}</Text>
  if (!usage) return <ActivityIndicator style={styles.spinner} color={colors.muted} />
  return (
    <View>
      <Text style={styles.caption}>{t('settings.usage30d')} · {workspace.name}</Text>
      <View style={styles.stats}>
        {[
          [t('settings.usageRuns'), usage.runs],
          [t('settings.usageIn'), usage.inputTokens],
          [t('settings.usageOut'), usage.outputTokens],
        ].map(([label, value]) => (
          <View key={String(label)} style={styles.stat}>
            <Text style={styles.statValue}>{compact(Number(value))}</Text>
            <Text style={styles.statLabel}>{label}</Text>
          </View>
        ))}
      </View>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    spinner: { marginTop: 32 },
    error: { color: c.err, fontSize: font.sm, padding: 16 },
    empty: { color: c.muted, fontSize: font.base, padding: 16 },
    status: { flexDirection: 'row', alignItems: 'center', gap: 6 },
    statusText: { color: c.muted, fontSize: font.sm },
    runtimes: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
    runtime: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    caption: { color: c.muted, fontSize: font.sm, paddingHorizontal: 16, paddingTop: 16 },
    stats: {
      flexDirection: 'row',
      marginTop: 10,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderColor: c.line,
    },
    stat: { flex: 1, gap: 4, paddingHorizontal: 16, paddingVertical: 14 },
    statValue: { color: c.fg, fontSize: 22, fontWeight: '600' },
    statLabel: { color: c.muted, fontSize: font.xs },
  })
