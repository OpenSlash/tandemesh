import { ScrollView } from 'react-native'
import * as TabsPrimitive from '@rn-primitives/tabs'
import type { LucideIcon } from 'lucide-react-native'
import { cn } from '../../lib/utils'
import type { Chip } from './filter-chips'
import { Icon } from './icon'
import { Text } from './text'

interface Tab<T extends string> extends Chip<T> {
  icon?: LucideIcon
}

/**
 * Switches between the views of one page, as the web's tab strip: text, with the current
 * one underlined. Fills the height of the top bar so the line sits on its bottom edge.
 */
export function NavTabs<T extends string>({ items, value, onChange, disabled }: { items: Tab<T>[]; value: T; onChange: (key: T) => void; disabled?: boolean }) {
  return (
    <TabsPrimitive.Root value={value} onValueChange={(next) => onChange(next as T)} className="flex-1">
      <TabsPrimitive.List asChild>
        {/* Scrolls sideways rather than truncating when the labels outgrow a narrow phone. */}
        <ScrollView horizontal showsHorizontalScrollIndicator={false} className="flex-1" contentContainerClassName="grow items-stretch gap-[18px]">
          {items.map((item) => {
            const active = value === item.key
            return (
              <TabsPrimitive.Trigger
                key={item.key}
                value={item.key}
                disabled={disabled}
                className={cn('shrink-0 flex-row items-center gap-1.5 border-b-2 border-transparent px-0.5', active && 'border-accent2')}
              >
                {item.icon ? <Icon as={item.icon} size={14} strokeWidth={1.8} className={cn(!active && 'text-muted')} /> : null}
                <Text numberOfLines={1} className={active ? 'font-semibold' : 'font-medium text-muted'}>{item.label}</Text>
                {item.count ? <Text className="text-xs font-semibold text-muted">{item.count}</Text> : null}
              </TabsPrimitive.Trigger>
            )
          })}
        </ScrollView>
      </TabsPrimitive.List>
    </TabsPrimitive.Root>
  )
}
