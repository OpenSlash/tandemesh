import { useEffect, useMemo, useState } from 'react'
import { StyleSheet, Text, View } from 'react-native'
import { TandemeshClient, type Machine, type UsageSummary } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { StatusBadge } from './Status'

// The web counts a machine offline once its heartbeat is this old, whatever its status says.
const STALE_MS = 45000

function compact(value: number) {
  if (value >= 1e6) return `${(value / 1e6).toFixed(1)}M`
  if (value >= 1e3) return `${(value / 1e3).toFixed(1)}k`
  return String(value)
}

/** Read-only machines and usage, to tell why nothing picks up work and what it cost. */
export function PlaneOverview() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [machines, setMachines] = useState<Machine[] | null>(null)
  const [usage, setUsage] = useState<UsageSummary | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    const client = new TandemeshClient(host, token)
    let cancelled = false
    Promise.all([client.machines(), client.usage(workspace.id)])
      .then(([machineResult, usageResult]) => {
        if (cancelled) return
        setMachines(machineResult.items)
        setUsage(usageResult)
      })
      .catch((nextError) => {
        if (!cancelled) setError(userFacingError(nextError, t))
      })
    return () => {
      cancelled = true
    }
  }, [host, token, workspace.id, t])

  const now = Date.now()
  return (
    <>
      <View style={styles.card}>
        <Text style={styles.label}>{t('settings.machines')}</Text>
        {error ? <Text style={styles.error}>{error}</Text> : null}
        {machines?.length === 0 ? <Text style={styles.muted}>{t('settings.noMachines')}</Text> : null}
        {machines?.map((machine) => {
          const fresh = machine.lastSeen ? now - new Date(machine.lastSeen).getTime() < STALE_MS : true
          const status = machine.status === 'online' && !fresh ? 'offline' : machine.status
          const ready = (machine.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
          return (
            <View key={machine.id} style={styles.machine}>
              <View style={styles.machineHead}>
                <Text style={styles.value} numberOfLines={1}>{machine.name}</Text>
                <StatusBadge status={status} />
              </View>
              <Text style={styles.muted} numberOfLines={1}>
                {ready.length ? ready.map((runtime) => runtime.name || runtime.id).join(' · ') : t('settings.noRuntimes')}
              </Text>
            </View>
          )
        })}
      </View>

      {usage ? (
        <View style={styles.card}>
          <Text style={styles.label}>{t('settings.usage30d')}</Text>
          <View style={styles.stats}>
            <Stat label={t('settings.usageRuns')} value={compact(usage.runs)} styles={styles} />
            <Stat label={t('settings.usageIn')} value={compact(usage.inputTokens)} styles={styles} />
            <Stat label={t('settings.usageOut')} value={compact(usage.outputTokens)} styles={styles} />
          </View>
        </View>
      ) : null}
    </>
  )
}

function Stat({ label, value, styles }: { label: string; value: string; styles: ReturnType<typeof makeStyles> }) {
  return (
    <View style={styles.stat}>
      <Text style={styles.statValue}>{value}</Text>
      <Text style={styles.muted}>{label}</Text>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    card: { marginHorizontal: 16, marginTop: 16, borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14, gap: 4 },
    label: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 6 },
    value: { flexShrink: 1, color: c.fg, fontSize: 13 },
    muted: { color: c.muted, fontSize: 11 },
    error: { color: c.err, fontSize: 12 },
    machine: { gap: 3, paddingVertical: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: c.line },
    machineHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 10 },
    stats: { flexDirection: 'row', marginTop: 8 },
    stat: { flex: 1, gap: 2 },
    statValue: { color: c.fg, fontSize: 18, fontWeight: '600' },
  })
