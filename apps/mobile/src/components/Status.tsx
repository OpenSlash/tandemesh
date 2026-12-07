import { StyleSheet, Text, View } from 'react-native'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { tint, useTheme, type ThemeColors } from '../lib/theme'

type Tone = 'muted' | 'warn' | 'running' | 'ok' | 'err' | 'info'

// Same mapping as web/src/components/status.tsx.
const RUN_TONE: Record<string, Tone> = {
  queued: 'muted',
  leased: 'warn',
  preparing: 'warn',
  running: 'running',
  waiting_approval: 'warn',
  finalizing: 'running',
  succeeded: 'ok',
  failed: 'err',
  cancelled: 'muted',
  pending: 'warn',
  approved: 'ok',
  denied: 'err',
  online: 'ok',
  offline: 'muted',
  draining: 'warn',
}

const TASK_TONE: Record<string, Tone> = {
  open: 'info',
  in_progress: 'warn',
  done: 'ok',
}

function toneColor(c: ThemeColors, tone: Tone): string {
  switch (tone) {
    case 'running':
      return c.accent2
    case 'muted':
      return c.muted
    default:
      return c[tone]
  }
}

/** A status value in the user's language, or the raw value for states we do not know. */
export function useStatusLabel(): (status: string) => string {
  const { t } = useI18n()
  return (status) => {
    const key = `status.${status}` as TranslationKey
    const label = t(key)
    return label === key ? status : label
  }
}

/** Run and approval status: a coloured dot and label, like the web's StatusBadge. */
export function StatusBadge({ status }: { status: string }) {
  const { colors } = useTheme()
  const label = useStatusLabel()
  const color = toneColor(colors, RUN_TONE[status] ?? 'muted')
  return (
    <View style={styles.row}>
      <View style={[styles.dot, { backgroundColor: color }]} />
      <Text style={[styles.label, { color }]}>{label(status)}</Text>
    </View>
  )
}

/** Task status as a tinted pill, like the web's TaskStatusBadge; platform states stay grey. */
export function TaskStatusBadge({ status }: { status: string }) {
  const { colors } = useTheme()
  const label = useStatusLabel()
  const tone = TASK_TONE[status]
  const color = tone ? toneColor(colors, tone) : colors.muted
  const cancelled = status === 'cancelled'
  return (
    <Text
      style={[
        styles.pill,
        tone
          ? { color, borderColor: tint(color, 0.3), backgroundColor: tint(color, 0.1) }
          : { color, borderColor: colors.line2 },
        cancelled && { backgroundColor: colors.panel2 },
        cancelled && styles.struck,
      ]}
    >
      {label(status)}
    </Text>
  )
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  dot: { width: 6, height: 6, borderRadius: 3 },
  label: { fontSize: 12, fontWeight: '500' },
  pill: {
    alignSelf: 'flex-start',
    overflow: 'hidden',
    borderWidth: 1,
    borderRadius: 4,
    paddingHorizontal: 6,
    paddingVertical: 2,
    fontSize: 10.5,
    fontWeight: '500',
  },
  struck: { textDecorationLine: 'line-through' },
})
