import { ActivityIndicator, StyleSheet, View } from 'react-native'
import {
  AArrowDown, AArrowUp, Coffee, Command, Copy, GitCompare, Hand, PanelLeft, Power, RefreshCw, RotateCcw, Search,
} from 'lucide-react-native'
import type { TerminalHeaderState, TerminalMenuItem, TerminalPrimary } from '../lib/TerminalHeader'
import { useTheme } from '../lib/theme'
import { ToolButton } from './TerminalKeys'

export const MENU_ICONS: Record<TerminalMenuItem['icon'], typeof Search> = {
  search: Search, copy: Copy, changes: GitCompare, zoomIn: AArrowUp, zoomOut: AArrowDown, awake: Coffee, sidebar: PanelLeft, close: Power,
}
const PRIMARY_ICONS: Record<TerminalPrimary['kind'], typeof Search> = { take: Hand, release: Hand, reopen: RotateCcw, reconnect: RefreshCw }

/**
 * The terminal's header controls where the header holds plain views (Android,
 * HarmonyOS): two separate round buttons, as iOS draws them natively.
 */
export function TerminalHeaderActions({ header }: { header: TerminalHeaderState }) {
  const { colors } = useTheme()
  const { primary } = header
  const Primary = primary && PRIMARY_ICONS[primary.kind]
  // Holding the keyboard shows as a filled button, as a toggle that is on.
  const on = primary?.kind === 'release'
  return (
    <View style={styles.row}>
      {header.connecting ? <ActivityIndicator size="small" color={colors.muted} /> : null}
      {primary && Primary ? (
        <View style={styles.circle}>
          <ToolButton label={primary.label} active={on} onPress={header.onPrimary}
            icon={<Primary size={18} color={on ? colors.bg : colors.fgSoft} strokeWidth={1.8} />} />
        </View>
      ) : null}
      <View style={styles.circle}>
        <ToolButton label={header.menuLabel} onPress={header.onMenu} icon={<Command size={18} color={colors.fgSoft} strokeWidth={1.8} />} />
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  circle: { borderRadius: 999, overflow: 'hidden' },
})
