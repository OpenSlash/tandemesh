import type { ReactNode } from 'react'
import { ScrollView } from 'react-native'
import * as ToggleGroup from '@rn-primitives/toggle-group'
import { cn } from '../../lib/utils'
import { Text } from './text'

export interface Chip<T extends string> {
  key: T
  label: string
  count?: number
}

/** A row of filter chips, scrolling sideways when it does not fit. */
export function FilterChips<T extends string>({ items, value, onChange, leading }: {
  items: Chip<T>[]
  value: T
  onChange: (key: T) => void
  // Something to put before the chips, such as a workspace picker.
  leading?: ReactNode
}) {
  return (
    <ToggleGroup.Root asChild type="single" value={value} onValueChange={(next) => next !== undefined && onChange(next as T)}>
      {/* A horizontal ScrollView may shrink by default; above a flex: 1 list that squeezes the chips. */}
      <ScrollView horizontal showsHorizontalScrollIndicator={false} className="shrink-0 grow-0" contentContainerClassName="items-center gap-1.5 px-4 py-2.5">
        {leading}
        {items.map((item) => (
          <ToggleGroup.Item key={item.key} value={item.key} className={cn('rounded-md border border-line2 px-2.5 py-1.5', item.key === value && 'bg-panel2')}>
            <Text className={cn('text-sm', item.key !== value && 'text-muted')}>{item.count ? `${item.label} · ${item.count}` : item.label}</Text>
          </ToggleGroup.Item>
        ))}
      </ScrollView>
    </ToggleGroup.Root>
  )
}
