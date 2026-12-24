import type { ReactNode } from 'react'
import { Pressable, View } from 'react-native'
import { Check } from 'lucide-react-native'
import { cn } from '../../lib/utils'
import { Icon } from './icon'
import { Text } from './text'

interface Props {
  label: string
  detail?: string
  detailLines?: number
  leading?: ReactNode
  trailing?: ReactNode
  /** Leave out for a row that only acts; a row to choose from says whether it is chosen. */
  selected?: boolean
  disabled?: boolean
  onPress: () => void
}

/** One row of a dialog or menu, with a check on the current choice. */
export function Option({ label, detail, detailLines = 1, leading, trailing, selected, disabled, onPress }: Props) {
  return (
    <Pressable
      accessibilityRole={selected === undefined ? 'button' : 'radio'}
      accessibilityState={selected === undefined ? { disabled: Boolean(disabled) } : { checked: selected, disabled: Boolean(disabled) }}
      disabled={disabled}
      onPress={onPress}
      className={cn('min-h-11 flex-row items-center gap-2.5 px-4 py-2 active:bg-panel2', disabled && !selected && 'opacity-50')}
    >
      {leading}
      <View className="min-w-0 flex-1">
        <Text numberOfLines={1} className={cn(selected && 'font-semibold')}>{label}</Text>
        {detail ? <Text numberOfLines={detailLines} className="mt-0.5 text-xs text-muted">{detail}</Text> : null}
      </View>
      {trailing}
      {selected ? <Icon as={Check} /> : null}
    </Pressable>
  )
}
