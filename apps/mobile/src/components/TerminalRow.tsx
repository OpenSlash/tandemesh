import { Pressable, Text, View } from 'react-native'
import { SquareTerminal } from 'lucide-react-native'
import type { TerminalSession } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { terminalSummary } from '../lib/terminalList'
import { useTheme } from '../lib/theme'
import { StatusDot, type DotTone } from './HostIcons'
import { cn } from '../lib/utils'

export const terminalStateLabels = {
  ended: 'terminal.ended', starting: 'terminal.starting', running: 'status.running',
  idle: 'live.activityIdle', working: 'live.activityWorking', blocked: 'terminal.blocked',
  done: 'status.done', error: 'status.failed',
} satisfies Record<ReturnType<typeof terminalSummary>['state'], TranslationKey>

/** A terminal's state as a dot, in the colours conversations use. */
export function terminalTone(state: ReturnType<typeof terminalSummary>['state']): DotTone {
  return state === 'blocked' || state === 'error' ? 'warn' : state === 'working' ? 'busy'
    : state === 'ended' || state === 'done' ? 'off' : 'ok'
}

/** A terminal in the list beside another, as in the desktop's conversation list. */
export function TerminalRow({ session, selected = false, onOpen }: { session: TerminalSession; selected?: boolean; onOpen: () => void }) {
  const { colors } = useTheme()
  const { t } = useI18n()
  const { title, state, ended } = terminalSummary(session)
  const folder = session.cwd?.split(/[\\/]/).filter(Boolean).pop()
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ selected }} onPress={onOpen}
      accessibilityLabel={`${title || t('terminal.shell')}, ${t(terminalStateLabels[state])}`}
      className={cn('flex-row rounded-md p-2 gap-2', selected && 'bg-panel2', 'active:bg-panel2')}>
      <SquareTerminal size={14} color={ended ? colors.faint : colors.fgSoft} style={{ marginTop: 1 }} />
      <View className="flex-1 min-w-0 gap-0.5">
        <View className="flex-row items-center gap-1.5">
          <Text numberOfLines={1} className={cn('shrink text-sm', selected ? 'text-fg' : ended ? 'text-muted' : 'text-fg-soft')}>
            {title || t('terminal.shell')}
          </Text>
          <StatusDot tone={terminalTone(state)} />
        </View>
        <Text numberOfLines={1} className="text-xs text-muted">
          {folder || t('live.defaultFolder')}
        </Text>
      </View>
    </Pressable>
  )
}
