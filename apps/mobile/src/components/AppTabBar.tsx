import { Pressable, StyleSheet, Text, View, useWindowDimensions } from 'react-native'
import type { BottomTabBarProps } from '@react-navigation/bottom-tabs'
import { TabIcon, type TabIconName } from './TabIcon'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { tint, useTheme } from '../lib/theme'

export interface AppTabItem {
  key: string
  label: string
  icon: TabIconName
  badge?: number
}

const TAB_META: Record<string, { icon: TabIconName; label: TranslationKey }> = {
  Tasks: { icon: 'tasks', label: 'tabs.tasks' },
  Sessions: { icon: 'sessions', label: 'tabs.sessions' },
  Settings: { icon: 'settings', label: 'tabs.settings' },
}

export function AppTabBarView({
  items,
  active,
  onChange,
  bottomInset = 0,
}: {
  items: AppTabItem[]
  active: string
  onChange: (key: string) => void
  bottomInset?: number
}) {
  const { width, height } = useWindowDimensions()
  const { colors } = useTheme()
  const vertical = width >= 720 && width > height

  return (
    <View
      style={[
        styles.wrap,
        vertical ? styles.railWrap : styles.bottomWrap,
        !vertical && { paddingBottom: Math.max(bottomInset, 12) },
      ]}
    >
      <View style={[styles.bar, vertical ? styles.rail : styles.pill, { backgroundColor: tint(colors.panel, 0.96), borderColor: colors.line }]}>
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
              style={[styles.item, vertical ? styles.itemVertical : styles.itemHorizontal, focused && { backgroundColor: colors.panel2 }]}
            >
              <TabIcon name={item.icon} color={iconColor} />
              {item.badge ? (
                // Monochrome like the web rail's count, not an alarm red.
                <View style={[styles.badge, { backgroundColor: colors.fg }]}>
                  <Text style={[styles.badgeText, { color: colors.bg }]}>{item.badge > 9 ? '9+' : item.badge}</Text>
                </View>
              ) : null}
              <Text style={[styles.label, focused && styles.labelActive, { color: iconColor }]} numberOfLines={1}>
                {item.label}
              </Text>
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
  railWrap: { paddingHorizontal: 14, paddingVertical: 16 },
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
    width: 84,
    borderRadius: 26,
    paddingVertical: 12,
    gap: 8,
  },
  item: { position: 'relative', alignItems: 'center', justifyContent: 'center', borderRadius: 22 },
  itemHorizontal: { flex: 1, height: 46, gap: 2 },
  itemVertical: { height: 62, gap: 4, marginHorizontal: 6 },
  label: { fontSize: 9.5, letterSpacing: 0.2 },
  labelActive: { fontWeight: '600' },
  badge: { position: 'absolute', top: 2, right: 8, minWidth: 15, height: 15, borderRadius: 8, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 3 },
  badgeText: { fontSize: 8.5, fontWeight: '700' },
})
