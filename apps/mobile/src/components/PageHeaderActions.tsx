import { useEffect, useRef } from 'react'
import { ActivityIndicator, BackHandler, Pressable, StyleSheet, Text, View } from 'react-native'
import {
  AArrowDown, AArrowUp, Check, Coffee, Copy, Ellipsis, GitCompare, Globe, Hand, Info, List, PanelLeft, Power, RefreshCw, RotateCcw, Search,
} from 'lucide-react-native'
import { Icon } from './ui/icon'
import type { PageHeaderState, PageHeaderView, PageMenuItem, PagePrimary } from '../lib/PageHeader'
import { useI18n } from '../lib/i18n'
import { useTheme } from '../lib/theme'
import { cn } from '../lib/utils'
import { StatusDot } from './HostIcons'
import { ToolButton } from './TerminalKeys'

const MENU_ICONS: Record<PageMenuItem['icon'], typeof Search> = {
  search: Search, copy: Copy, changes: GitCompare, preview: Globe, zoomIn: AArrowUp, zoomOut: AArrowDown, awake: Coffee, sidebar: PanelLeft, close: Power,
  switch: List, details: Info,
}
const PRIMARY_ICONS: Record<PagePrimary['kind'], typeof Search> = { take: Hand, release: Hand, reopen: RotateCcw, reconnect: RefreshCw }

/** The session's name over its state, in the middle of the header. */
export function PageTitle({ title, status, maxWidth, centered = true }: Pick<PageHeaderView, 'title' | 'status'> & { maxWidth?: number; centered?: boolean }) {
  return (
    <View className={centered ? 'items-center' : 'items-start'} style={{ maxWidth }}>
      <Text className="text-fg text-base font-semibold" numberOfLines={1}>{title}</Text>
      {status ? (
        <View className="flex-row items-center gap-1.5">
          <StatusDot tone={status.tone} />
          <Text className="shrink text-muted text-xs" numberOfLines={1}>{status.text}</Text>
        </View>
      ) : null}
    </View>
  )
}

/**
 * The header controls where the header holds plain views (Android,
 * HarmonyOS): separate round buttons, as iOS draws them natively.
 */
export function PageHeaderActions({ header }: { header: PageHeaderState }) {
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
      {header.menu.length > 0 ? (
        <View className="rounded-full overflow-hidden">
          <ToolButton label={header.menuLabel} onPress={header.onMenu} icon={<Icon as={Ellipsis} size={18} strokeWidth={1.8} className="text-fg-soft" />} />
        </View>
      ) : null}
    </View>
  )
}

/** The page's menu where the header cannot hold one, opened under the menu button. Last in the page, over the rest. */
export function PageMenu({ header, onClose }: { header: PageHeaderState; onClose: () => void }) {
  const { t } = useI18n()
  // The system back button or gesture closes the menu, not the page under it.
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => {
      close.current()
      return true
    })
    return () => subscription.remove()
  }, [])
  return (
    <>
      <Pressable accessibilityLabel={t('common.cancel')} style={StyleSheet.absoluteFill} onPress={onClose} />
      <View className="absolute top-1.5 right-2 rounded-xl border-hairline border-line2 py-1 min-w-[210px] bg-panel" style={MENU_SHADOW}>
        {header.menu.map(({ key, label, icon, disabled, destructive, checked }) => (
          <Pressable key={key} accessibilityRole="button" accessibilityLabel={label} accessibilityState={{ disabled, checked }}
            disabled={disabled} onPress={() => header.onPick(key)}
            className={cn('flex-row items-center px-3.5 gap-2.5 min-h-[42px] active:bg-panel2', disabled && 'opacity-40')}>
            <Icon as={MENU_ICONS[icon]} size={16} strokeWidth={1.8} className={destructive ? 'text-err' : 'text-fg-soft'} />
            <Text className={cn('shrink text-fg text-base', destructive && 'text-err')} numberOfLines={1}>{label}</Text>
            {checked ? <View className="ml-auto"><Icon as={Check} size={15} className="text-accent" /></View> : null}
          </Pressable>
        ))}
      </View>
    </>
  )
}

const MENU_SHADOW = { shadowColor: '#000', shadowOpacity: 0.25, shadowRadius: 12, shadowOffset: { width: 0, height: 4 }, elevation: 8 }
