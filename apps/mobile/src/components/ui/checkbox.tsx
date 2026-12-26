import { View } from 'react-native'
import * as CheckboxPrimitive from '@rn-primitives/checkbox'
import { Check } from 'lucide-react-native'
import { cn } from '../../lib/utils'
import { Icon } from './icon'
import { Text } from './text'

interface Props {
  checked: boolean
  onChange: (checked: boolean) => void
  label: string
  detail?: string
  /** A quiet one-line choice inside a toolbar. */
  small?: boolean
  disabled?: boolean
  className?: string
}

/** A labelled check box; the whole row can be tapped. */
export function Checkbox({ checked, onChange, label, detail, small, disabled, className }: Props) {
  return (
    <CheckboxPrimitive.Root
      checked={checked}
      onCheckedChange={onChange}
      disabled={Boolean(disabled)}
      accessibilityLabel={[label, detail].filter(Boolean).join(', ')}
      hitSlop={small ? 8 : undefined}
      className={cn('flex-row', small ? 'items-center gap-1.5 py-1' : 'items-start gap-2.5 py-1.5', disabled && 'opacity-50', className)}
    >
      <View className={cn('h-4 w-4 items-center justify-center rounded border border-dim', !small && 'mt-px', checked && 'border-accent bg-accent')}>
        <CheckboxPrimitive.Indicator>
          <Icon as={Check} size={11} strokeWidth={3} className="text-bg" />
        </CheckboxPrimitive.Indicator>
      </View>
      <View className="min-w-0 shrink">
        <Text className={cn(small && 'text-xs text-muted')} numberOfLines={small ? 1 : undefined}>{label}</Text>
        {detail ? <Text className="mt-0.5 text-xs leading-4 text-muted">{detail}</Text> : null}
      </View>
    </CheckboxPrimitive.Root>
  )
}
