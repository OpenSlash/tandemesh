import { useEffect, useRef, useState, type ComponentRef, type ReactNode } from 'react'
import { Keyboard, ScrollView, View } from 'react-native'
import * as SelectPrimitive from '@rn-primitives/select'
import { Check, ChevronDown } from 'lucide-react-native'
import { useModalLayer } from '../../lib/modalLayer'
import { cn } from '../../lib/utils'
import { useBottomInset, useTopInset } from '../Screen'
import { Icon } from './icon'
import { field } from './input'
import { Text } from './text'

export interface PickerOption {
  value: string
  label: string
  icon?: ReactNode
  hint?: string
  trailing?: ReactNode
  disabled?: boolean
}

const EDGE = 8

/** The app's dropdown for options given as data, as web/src/components/ui/select.tsx. Use it inside a Dialog or Modal. */
export function Picker({ value, options, onChange, placeholder, label, disabled, empty }: {
  value: string
  options: PickerOption[]
  onChange: (value: string) => void
  placeholder?: string
  /** What is chosen here, for screen readers. */
  label?: string
  disabled?: boolean
  /** Shown in the open list when there is nothing to choose. */
  empty?: string
}) {
  const layer = useModalLayer()
  const top = useTopInset()
  const bottom = useBottomInset()
  const trigger = useRef<ComponentRef<typeof SelectPrimitive.Trigger>>(null)
  const [open, setOpen] = useState(false)
  const [width, setWidth] = useState(0)
  const selected = options.find((option) => option.value === value)

  useEffect(() => {
    if (!open || !layer) return
    const { closeMenu } = layer
    closeMenu.current = () => trigger.current?.close()
    return () => { closeMenu.current = null }
  }, [open, layer])

  // The keyboard stays up, so that the dialog does not move away from under the list.
  const keyboard = open && Keyboard.isVisible() ? Keyboard.metrics()?.height ?? 0 : 0
  const insets = { top: top + EDGE, bottom: Math.max(bottom, keyboard) + EDGE, left: EDGE, right: EDGE }

  return (
    <SelectPrimitive.Root
      value={selected && { value: selected.value, label: selected.label }}
      onValueChange={(next) => next && onChange(next.value)}
      onOpenChange={setOpen}
    >
      <SelectPrimitive.Trigger
        ref={trigger}
        disabled={Boolean(disabled)}
        accessibilityLabel={[label, selected?.label ?? placeholder].filter(Boolean).join(', ')}
        onLayout={(event) => setWidth(event.nativeEvent.layout.width)}
        className={cn(field, 'flex-row items-center gap-2 active:bg-panel2', disabled && 'opacity-50')}
      >
        {selected?.icon}
        <Text numberOfLines={1} className={cn('shrink', !selected && 'text-muted')}>{selected?.label ?? placeholder ?? ''}</Text>
        {selected?.hint ? <Text numberOfLines={1} className="shrink-[2] text-xs text-muted">{selected.hint}</Text> : null}
        {selected?.trailing}
        <View className="ml-auto"><Icon as={ChevronDown} size={15} className="text-muted" /></View>
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal hostName={layer?.hostName}>
        <SelectPrimitive.Overlay className="absolute inset-0">
          <SelectPrimitive.Content
            sideOffset={4}
            insets={insets}
            style={{ width }}
            className="max-h-72 overflow-hidden rounded-md border border-line2 bg-panel py-1 shadow-md"
          >
            <ScrollView className="grow-0" keyboardShouldPersistTaps="handled">
              {options.map((option) => (
                <SelectPrimitive.Item
                  key={option.value}
                  value={option.value}
                  label={option.label}
                  disabled={Boolean(option.disabled)}
                  className={cn('min-h-10 flex-row items-center gap-2 px-2.5 active:bg-panel2', option.value === value && 'bg-panel2', option.disabled && 'opacity-50')}
                >
                  {option.icon}
                  <Text numberOfLines={1} className="shrink">{option.label}</Text>
                  {option.hint ? <Text numberOfLines={1} className="shrink-[2] text-xs text-muted">{option.hint}</Text> : null}
                  {option.trailing}
                  <View className="ml-auto w-3.5">
                    <SelectPrimitive.ItemIndicator><Icon as={Check} size={14} className="text-accent2" /></SelectPrimitive.ItemIndicator>
                  </View>
                </SelectPrimitive.Item>
              ))}
              {options.length === 0 && empty ? <Text className="px-2.5 py-2 text-sm text-muted">{empty}</Text> : null}
            </ScrollView>
          </SelectPrimitive.Content>
        </SelectPrimitive.Overlay>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}
