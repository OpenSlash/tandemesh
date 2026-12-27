import { createContext, useContext, useEffect, useRef, useState } from 'react'
import { Animated, FlatList, PanResponder, Pressable, Text, View, type FlatListProps } from 'react-native'
import { useConnectivity } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'

export type SwipeAction = {
  label: string
  color: string
  onPress: () => void
}

const ACTION_WIDTH = 132
// iOS starts scrolling the list after about 10 points, so a swipe has to be known before that.
const SWIPE_START = 6
// Points per millisecond from which a flick opens or closes a row, however short it was.
const FLICK = 0.3

const HoldList = createContext<(held: boolean) => void>(() => {})

/**
 * A list of swipe rows. It stands still while a row is swiped: on iOS a row that owns the
 * touch does not stop the list around it from scrolling too.
 */
export function SwipeList<T>(props: FlatListProps<T>) {
  const [held, setHeld] = useState(false)
  return (
    <HoldList.Provider value={setHeld}>
      <FlatList {...props} scrollEnabled={!held} />
    </HoldList.Provider>
  )
}

/** A row whose actions, all asking the plane for a change, show when it is swiped. */
export function SwipeRow({ children, actions }: { children: React.ReactNode; actions: SwipeAction[] }) {
  const { colors } = useTheme()
  const { offline } = useConnectivity()
  const holdList = useContext(HoldList)
  const translateX = useRef(new Animated.Value(0)).current
  const opened = useRef(false)
  const swiping = useRef(false)

  const hold = (held: boolean) => {
    swiping.current = held
    holdList(held)
  }

  // A row can leave the list in the middle of a swipe; the list must scroll again.
  useEffect(() => () => {
    if (swiping.current) holdList(false)
  }, [holdList])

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
      onMoveShouldSetPanResponder: (_, { dx, dy }) =>
        Math.abs(dx) > SWIPE_START && Math.abs(dx) > Math.abs(dy) && (opened.current || dx < 0),
      onPanResponderGrant: () => hold(true),
      // Once a swipe, always a swipe: drifting up or down must not hand it to the list.
      onPanResponderTerminationRequest: () => false,
      onPanResponderMove: (_, gesture) => {
        const base = opened.current ? -ACTION_WIDTH : 0
        const next = Math.max(-ACTION_WIDTH, Math.min(0, base + gesture.dx))
        translateX.setValue(next)
      },
      onPanResponderRelease: (_, { dx, vx }) => {
        hold(false)
        const base = opened.current ? -ACTION_WIDTH : 0
        snap(Math.abs(vx) > FLICK ? vx < 0 : base + dx < -ACTION_WIDTH / 2)
      },
      onPanResponderTerminate: () => {
        hold(false)
        snap(opened.current)
      },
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
