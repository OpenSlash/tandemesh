import { useMemo, useRef, useState, type ReactNode } from 'react'
import { PanResponder, Pressable, Text, View } from 'react-native'
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, Move } from 'lucide-react-native'
import { useTheme } from '../lib/theme'
import { cn } from '../lib/utils'

/**
 * One control of the terminal's bars: an icon, or a short key name, in a
 * square the size of a fingertip. `label` names it for screen readers.
 */
export function ToolButton({ label, icon, text, onPress, onLongPress, active, danger, disabled }: {
  label: string
  icon?: ReactNode
  text?: string
  onPress: () => void
  onLongPress?: () => void
  active?: boolean
  danger?: boolean
  disabled?: boolean
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: Boolean(disabled), selected: active }}
      disabled={disabled}
      onPress={onPress}
      onLongPress={onLongPress}
      hitSlop={2}
      className={cn(
        'items-center justify-center rounded-full w-[38px] h-9 active:bg-line2',
        active && 'bg-fg',
        disabled && 'opacity-40',
      )}
    >
      {icon ?? <Text className={cn('text-fg-soft text-sm font-semibold', danger && 'text-err', active && 'text-bg')}>{text}</Text>}
    </Pressable>
  )
}

/** Buttons that belong together, in one rounded capsule as on a keyboard's accessory bar. */
export function KeyGroup({ children }: { children: ReactNode }) {
  return <View className="flex-row items-center p-[3px] rounded-full border-hairline border-line2 gap-0.5 bg-panel2">{children}</View>
}

export type Arrow = 'up' | 'down' | 'left' | 'right'
const STEP = 18

const ARROW_ICONS = { up: ArrowUp, down: ArrowDown, left: ArrowLeft, right: ArrowRight }

/**
 * Arrow keys as one pad: drag from it and each step in a direction sends that
 * arrow, so holding a drag moves through a list or a line. While dragging it
 * lights up and shows the arrow it last sent. Screen readers get the four
 * arrows as actions.
 */
export function ArrowPad({ label, onArrow, iconColor }: { label: string; onArrow: (arrow: Arrow) => void; iconColor: string }) {
  const { colors } = useTheme()
  const [dragging, setDragging] = useState(false)
  const [direction, setDirection] = useState<Arrow | null>(null)
  const origin = useRef({ x: 0, y: 0 })
  const send = useRef(onArrow)
  send.current = onArrow
  const responder = useMemo(() => PanResponder.create({
    onStartShouldSetPanResponder: () => true,
    onPanResponderGrant: () => {
      origin.current = { x: 0, y: 0 }
      setDragging(true)
      setDirection(null)
    },
    onPanResponderMove: (_event, { dx, dy }) => {
      const x = dx - origin.current.x
      const y = dy - origin.current.y
      if (Math.max(Math.abs(x), Math.abs(y)) < STEP) return
      const next: Arrow = Math.abs(x) > Math.abs(y) ? (x > 0 ? 'right' : 'left') : (y > 0 ? 'down' : 'up')
      send.current(next)
      setDirection(next)
      origin.current = { x: dx, y: dy }
    },
    onPanResponderRelease: () => { setDragging(false); setDirection(null) },
    onPanResponderTerminate: () => { setDragging(false); setDirection(null) },
  }), [])
  const Shown = direction ? ARROW_ICONS[direction] : Move
  return (
    <View
      accessible
      accessibilityRole="adjustable"
      accessibilityLabel={label}
      accessibilityActions={[{ name: 'up' }, { name: 'down' }, { name: 'left' }, { name: 'right' }]}
      onAccessibilityAction={({ nativeEvent }) => onArrow(nativeEvent.actionName as Arrow)}
      className={cn('items-center justify-center rounded-full w-[38px] h-9', dragging && 'bg-fg')}
      {...responder.panHandlers}
    >
      <Shown size={19} color={dragging ? colors.bg : iconColor} strokeWidth={direction ? 2.2 : 1.7} />
    </View>
  )
}
