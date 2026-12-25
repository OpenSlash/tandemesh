import { View } from 'react-native'
import { Dialog } from './dialog'
import { Option } from './option'
import { Text } from './text'

export type SheetOption = { key: string; label: string; disabled?: boolean; selected?: boolean }
export type SheetGroup = { label?: string; options: SheetOption[] }

/** A choice from a short list, for a place without a field to open a select from. */
export function OptionSheet({ title, groups, onPick, onClose }: {
  title: string
  groups: SheetGroup[]
  onPick: (key: string) => void
  onClose: () => void
}) {
  return (
    <Dialog title={title} onClose={onClose} flush>
      {groups.map((group, index) =>
        group.options.length === 0 ? null : (
          <View key={group.label ?? index}>
            {group.label ? (
              <Text className="px-4 pb-1 pt-3 text-xs font-semibold uppercase tracking-[0.6px] text-muted">{group.label}</Text>
            ) : null}
            {group.options.map(({ key, label, disabled, selected }) => (
              <Option key={key} label={label} disabled={disabled} selected={Boolean(selected)} onPress={() => onPick(key)} />
            ))}
          </View>
        ),
      )}
    </Dialog>
  )
}
