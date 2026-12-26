import type { ReactNode } from 'react'
import { Pressable, View } from 'react-native'
import { cn } from '../../lib/utils'
import { Text } from './text'

interface Props {
  title: string
  // A line under the title: status, tags, who and when.
  meta?: ReactNode
  // An icon or dot before the title, in a fixed-width column so titles line up.
  leading?: ReactNode
  trailing?: ReactNode
  onPress?: () => void
  dim?: boolean
}

/**
 * One entry of a list, flat and divided by a hairline as on the web; lists do not use
 * cards. Lists pad nothing themselves: rows run edge to edge.
 */
export function Row({ title, meta, leading, trailing, onPress, dim }: Props) {
  return (
    <Pressable
      onPress={onPress}
      disabled={!onPress}
      className={cn('flex-row items-center gap-2.5 border-b-hairline border-line bg-bg px-4 py-[11px] active:bg-panel2', dim && 'opacity-55')}
    >
      {leading !== undefined ? <View className="w-[22px] items-center">{leading}</View> : null}
      <View className="min-w-0 flex-1">
        <Text numberOfLines={2} className="leading-5">{title}</Text>
        {meta ? <View className="mt-[3px] flex-row items-center gap-2">{meta}</View> : null}
      </View>
      {trailing}
    </Pressable>
  )
}

/** Muted text for a row's meta line. */
export function MetaText({ children }: { children: ReactNode }) {
  return <Text numberOfLines={1} className="shrink text-xs text-dim">{children}</Text>
}

/** The small grey label above a group of rows. */
export function SectionHeader({ children, trailing }: { children: ReactNode; trailing?: ReactNode }) {
  return (
    <View className="flex-row items-center gap-1.5 bg-bg px-4 pb-1.5 pt-4">
      {typeof children === 'string' ? (
        <Text numberOfLines={1} className="shrink text-xs font-semibold uppercase tracking-[0.6px] text-muted">{children}</Text>
      ) : children}
      {trailing}
    </View>
  )
}
