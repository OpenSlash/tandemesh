import { useRef } from 'react'
import { Animated, PanResponder, Pressable, Text, View } from 'react-native'
import { useConnectivity } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'

export type SwipeAction = {
  label: string
  color: string
  onPress: () => void
}

const ACTION_WIDTH = 132

/** A row whose actions, all asking the plane for a change, show when it is swiped. */
export function SwipeRow({ children, actions }: { children: React.ReactNode; actions: SwipeAction[] }) {
  const { colors } = useTheme()
  const { offline } = useConnectivity()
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
    <View className="overflow-hidden bg-bg">
      <View className="absolute top-0 bottom-0 right-0 flex-row" style={{ width: ACTION_WIDTH }}>
        {actions.map((action) => (
          <Pressable
            key={action.label}
            disabled={offline}
            className="flex-1 items-center justify-center" style={{ backgroundColor: action.color, opacity: offline ? 0.4 : 1 }}
            onPress={() => {
              snap(false)
              action.onPress()
            }}
          >
            <Text className="text-[#fff] text-sm font-semibold">{action.label}</Text>
          </Pressable>
        ))}
      </View>
      <Animated.View style={{ backgroundColor: colors.bg, transform: [{ translateX }] }} {...pan.panHandlers}>
        {children}
      </Animated.View>
    </View>
  )
}
