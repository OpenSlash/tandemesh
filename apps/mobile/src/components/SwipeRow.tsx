import { useRef } from 'react'
import { Animated, PanResponder, Pressable, StyleSheet, Text, View } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

export type SwipeAction = {
  label: string
  color: string
  onPress: () => void
}

const ACTION_WIDTH = 132

export function SwipeRow({ children, actions }: { children: React.ReactNode; actions: SwipeAction[] }) {
  const { colors } = useTheme()
  const styles = makeStyles(colors)
  const translateX = useRef(new Animated.Value(0)).current
  const opened = useRef(false)

  const snap = (open: boolean) => {
    opened.current = open
    Animated.timing(translateX, {
      toValue: open ? -ACTION_WIDTH : 0,
      useNativeDriver: true,
      duration: 180,
    }).start()
  }

  const pan = useRef(
    PanResponder.create({
      onMoveShouldSetPanResponder: (_, gesture) =>
        Math.abs(gesture.dx) > 12 && Math.abs(gesture.dx) > Math.abs(gesture.dy) * 1.4,
      onPanResponderMove: (_, gesture) => {
        const base = opened.current ? -ACTION_WIDTH : 0
        const next = Math.max(-ACTION_WIDTH, Math.min(0, base + gesture.dx))
        translateX.setValue(next)
      },
      onPanResponderRelease: (_, gesture) => {
        const base = opened.current ? -ACTION_WIDTH : 0
        snap(base + gesture.dx < -ACTION_WIDTH / 2)
      },
      onPanResponderTerminate: () => snap(opened.current),
    }),
  ).current

  return (
    <View style={styles.wrap}>
      <View style={styles.actions}>
        {actions.map((action) => (
          <Pressable
            key={action.label}
            style={[styles.action, { backgroundColor: action.color }]}
            onPress={() => {
              snap(false)
              action.onPress()
            }}
          >
            <Text style={styles.actionText}>{action.label}</Text>
          </Pressable>
        ))}
      </View>
      <Animated.View style={[styles.front, { transform: [{ translateX }] }]} {...pan.panHandlers}>
        {children}
      </Animated.View>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    wrap: { overflow: 'hidden', backgroundColor: c.bg },
    actions: {
      position: 'absolute',
      top: 0,
      bottom: 0,
      right: 0,
      width: ACTION_WIDTH,
      flexDirection: 'row',
    },
    action: { flex: 1, alignItems: 'center', justifyContent: 'center' },
    actionText: { color: '#fff', fontSize: font.sm, fontWeight: '600' },
    front: { backgroundColor: c.bg },
  })
