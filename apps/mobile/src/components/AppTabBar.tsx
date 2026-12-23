import { Platform, Pressable, StyleSheet, Text, View } from 'react-native'
import type { BottomTabBarProps } from '@react-navigation/bottom-tabs'
import { TabIcon, type TabIconName } from './TabIcon'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { tint, useTheme } from '../lib/theme'
import { useBottomInset, useSideInsets } from './Screen'
import { useLayout } from '../lib/layout'

// The pill and the space above it; see styles.pill and styles.bottomWrap.
const PILL_HEIGHT = 60
const PILL_TOP = 8
// A Screen does not pad on HarmonyOS; the tab bar keeps this much off the bottom edge.
export const HARMONY_BOTTOM = 18
// The rail's width, labelled and compact, and the space on either side of it.
const RAIL_WIDTH = 84
const COMPACT_RAIL_WIDTH = 64
const RAIL_GAP = 14

/**
 * How far the floating rail reaches into a page from the left edge, so the page
 * can start beside it. The rail floats like the pill: docked in the layout, its
 * shadow was cut off in a straight line by the page next to it.
 */
export function useRailClearance() {
  const { rail, compactRail } = useLayout()
  const { left } = useSideInsets()
  if (!rail) return 0
  return Math.max(left, RAIL_GAP) + (compactRail ? COMPACT_RAIL_WIDTH : RAIL_WIDTH) + RAIL_GAP
}

/**
 * How far the floating tab bar reaches into a Screen from its bottom edge, so
 * content pinned there, such as a composer, can sit above it. Lists pad for it
 * on their own. A side rail covers nothing.
 */
export function useTabBarClearance() {
  const { rail } = useLayout()
  const inset = useBottomInset()
  if (rail) return 0
  if ((Platform.OS as string) === 'harmony') return PILL_TOP + PILL_HEIGHT + HARMONY_BOTTOM
  // A Screen already pads for the inset; the bar's own bottom padding is at least 12.
  return PILL_TOP + PILL_HEIGHT + Math.max(inset, 12) - inset
}

export interface AppTabItem {
  key: string
  label: string
  icon: TabIconName
  badge?: number
}

const TAB_META: Record<string, { icon: TabIconName; label: TranslationKey }> = {
  Mine: { icon: 'mine', label: 'tabs.mine' },
  Tasks: { icon: 'tasks', label: 'tabs.tasks' },
  Agents: { icon: 'agents', label: 'tabs.agents' },
  Direct: { icon: 'direct', label: 'tabs.direct' },
  Assistant: { icon: 'assistant', label: 'tabs.assistant' },
}

export function AppTabBarView({
  items,
  active,
  onChange,
  bottomInset = 0,
  leftInset = 0,
  topInset = 0,
}: {
  items: AppTabItem[]
  active: string
  onChange: (key: string) => void
  bottomInset?: number
  /** The notch's side when a phone lies on its side; the rail sits there. */
  leftInset?: number
  /** The status bar, which a rail would run under on a tablet. */
  topInset?: number
}) {
  const { colors } = useTheme()
  const { rail: vertical, compactRail } = useLayout()

  return (
    <View
      style={[
        styles.wrap,
        vertical ? styles.railWrap : styles.bottomWrap,
        !vertical && { paddingBottom: Math.max(bottomInset, 12) },
        compactRail && styles.railWrapCompact,
        vertical && { paddingLeft: Math.max(leftInset, RAIL_GAP), paddingTop: topInset + (compactRail ? 8 : 16) },
      ]}
    >
      <View style={[styles.bar, vertical ? styles.rail : styles.pill, compactRail && styles.railCompact, { backgroundColor: tint(colors.panel, 0.96), borderColor: colors.line }]}>
        {items.map((item) => {
          const focused = active === item.key
          const iconColor = focused ? colors.fg : colors.muted
          return (
            <Pressable
              key={item.key}
              accessibilityRole="button"
              accessibilityState={focused ? { selected: true } : {}}
              accessibilityLabel={item.label}
              android_ripple={{ color: colors.line, borderless: true }}
              onPress={() => onChange(item.key)}
              style={[styles.item, vertical ? styles.itemVertical : styles.itemHorizontal, compactRail && styles.itemCompact, focused && { backgroundColor: colors.panel2 }]}
            >
              <TabIcon name={item.icon} color={iconColor} />
              {item.badge ? (
                // Monochrome like the web rail's count, not an alarm red.
                <View style={[styles.badge, { backgroundColor: colors.fg }]}>
                  <Text style={[styles.badgeText, { color: colors.bg }]}>{item.badge > 9 ? '9+' : item.badge}</Text>
                </View>
              ) : null}
              {compactRail ? null : (
                <Text style={[styles.label, focused && styles.labelActive, { color: iconColor }]} numberOfLines={1}>
                  {item.label}
                </Text>
              )}
            </Pressable>
          )
        })}
      </View>
    </View>
  )
}

export function AppTabBar({
  state,
  navigation,
  insets,
  badges,
}: BottomTabBarProps & { badges?: Record<string, number> }) {
  const { t } = useI18n()
  const items = state.routes.map((route) => ({
    key: route.key,
    label: TAB_META[route.name] ? t(TAB_META[route.name].label) : route.name,
    icon: TAB_META[route.name]?.icon ?? 'tasks',
    badge: badges?.[route.name],
  }))
  return (
    <AppTabBarView
      items={items}
      active={state.routes[state.index]?.key ?? ''}
      bottomInset={insets.bottom}
      leftInset={insets.left}
      topInset={insets.top}
      onChange={(key) => {
        const route = state.routes.find((candidate) => candidate.key === key)
        if (!route) return
        const event = navigation.emit({ type: 'tabPress', target: route.key, canPreventDefault: true })
        if (state.routes[state.index]?.key !== route.key && !event.defaultPrevented) {
          navigation.navigate(route.name)
        }
      }}
    />
  )
}

const styles = StyleSheet.create({
  wrap: { backgroundColor: 'transparent' },
  bottomWrap: { position: 'absolute', left: 0, right: 0, bottom: 0, zIndex: 20, paddingHorizontal: 26, paddingTop: 8 },
  railWrap: { position: 'absolute', left: 0, top: 0, zIndex: 20, paddingRight: RAIL_GAP, paddingBottom: 16 },
  railWrapCompact: { paddingBottom: 8 },
  bar: {
    borderWidth: 1,
    shadowColor: '#000',
    shadowOpacity: 0.35,
    shadowRadius: 18,
    shadowOffset: { width: 0, height: 8 },
    elevation: 12,
  },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    height: 60,
    borderRadius: 30,
    paddingHorizontal: 8,
  },
  rail: {
    width: RAIL_WIDTH,
    borderRadius: 26,
    paddingVertical: 12,
    gap: 8,
  },
  railCompact: { width: COMPACT_RAIL_WIDTH, borderRadius: 22, paddingVertical: 8, gap: 4 },
  item: { position: 'relative', alignItems: 'center', justifyContent: 'center', borderRadius: 22 },
  itemHorizontal: { flex: 1, height: 46, gap: 2 },
  itemVertical: { height: 62, gap: 4, marginHorizontal: 6 },
  itemCompact: { height: 46 },
  label: { fontSize: 9.5, letterSpacing: 0.2 },
  labelActive: { fontWeight: '600' },
  badge: { position: 'absolute', top: 2, right: 8, minWidth: 15, height: 15, borderRadius: 8, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 3 },
  badgeText: { fontSize: 8.5, fontWeight: '700' },
})
