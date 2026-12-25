import { ActivityIndicator, View } from 'react-native'
import {
  AArrowDown, AArrowUp, Coffee, Command, Copy, GitCompare, Globe, Hand, PanelLeft, Power, RefreshCw, RotateCcw, Search,
} from 'lucide-react-native'
import { Icon } from './ui/icon'
import type { TerminalHeaderState, TerminalMenuItem, TerminalPrimary } from '../lib/TerminalHeader'
import { useTheme } from '../lib/theme'
import { ToolButton } from './TerminalKeys'

export const MENU_ICONS: Record<TerminalMenuItem['icon'], typeof Search> = {
  search: Search, copy: Copy, changes: GitCompare, preview: Globe, zoomIn: AArrowUp, zoomOut: AArrowDown, awake: Coffee, sidebar: PanelLeft, close: Power,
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
    <View className="flex-row items-center gap-2">
      {header.connecting ? <ActivityIndicator size="small" color={colors.muted} /> : null}
      {primary && Primary ? (
        <View className="rounded-full overflow-hidden">
          <ToolButton label={primary.label} active={on} onPress={header.onPrimary}
            icon={<Icon as={Primary} size={18} strokeWidth={1.8} className={on ? 'text-bg' : 'text-fg-soft'} />} />
        </View>
      ) : null}
      <View className="rounded-full overflow-hidden">
        <ToolButton label={header.menuLabel} onPress={header.onMenu} icon={<Icon as={Command} size={18} strokeWidth={1.8} className="text-fg-soft" />} />
      </View>
    </View>
  )
}
