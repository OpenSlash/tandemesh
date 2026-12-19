import { Pressable, Text, View } from 'react-native'
import type { TerminalSession } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { terminalSummary } from '../lib/terminalList'
import { useTheme } from '../lib/theme'

const labels = {
  ended: 'terminal.ended', starting: 'terminal.starting', running: 'status.running',
  idle: 'live.activityIdle', working: 'live.activityWorking', blocked: 'terminal.blocked',
  done: 'status.done', error: 'status.failed',
} satisfies Record<ReturnType<typeof terminalSummary>['state'], TranslationKey>

export function TerminalRow({ session, selected = false, onOpen }: { session: TerminalSession; selected?: boolean; onOpen: () => void }) {
  const { colors } = useTheme()
  const { t } = useI18n()
  const { title, state, ended } = terminalSummary(session)
  const color = state === 'error' ? colors.err : state === 'blocked' ? colors.warn
    : state === 'working' || state === 'running' ? colors.ok : colors.muted
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ selected }} onPress={onOpen}
      style={({ pressed }) => ({ borderRadius: 10, backgroundColor: selected ? colors.action : pressed ? colors.panel2 : colors.panel, gap: 4, padding: 12 })}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
        <Text numberOfLines={1} style={{ flex: 1, color: ended ? colors.muted : colors.fg, fontWeight: '600' }}>
          {title || t('terminal.shell')}
        </Text>
        <Text style={{ color, fontSize: 12 }}>{t(labels[state])}{ended && session.exitCode != null ? ` · ${session.exitCode}` : ''}</Text>
      </View>
      <Text numberOfLines={1} ellipsizeMode="middle" style={{ fontSize: 12, color: colors.muted }}>
        {session.cwd ? `${session.cwd} · ` : ''}{session.id.slice(-6)}
      </Text>
    </Pressable>
  )
}
