import { useMemo } from 'react'
import { StyleSheet, Text, View } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Dialog } from './Dialog'
import { Option } from './ui/option'

export type SheetOption = { key: string; label: string; disabled?: boolean; selected?: boolean }
export type SheetGroup = { label?: string; options: SheetOption[] }

/** A choice from a short list, the phone's stand-in for the web's select. */
export function OptionSheet({ title, groups, onPick, onClose }: {
  title: string
  groups: SheetGroup[]
  onPick: (key: string) => void
  onClose: () => void
}) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Dialog title={title} onClose={onClose} flush>
      {groups.map((group, index) =>
        group.options.length === 0 ? null : (
          <View key={group.label ?? index}>
            {group.label ? <Text style={styles.group}>{group.label}</Text> : null}
            {group.options.map(({ key, label, disabled, selected }) => (
              <Option key={key} label={label} disabled={disabled} selected={Boolean(selected)} onPress={() => onPick(key)} />
            ))}
          </View>
        ),
      )}
    </Dialog>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    group: { color: c.muted, fontSize: font.xs, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase', paddingHorizontal: 16, paddingTop: 12, paddingBottom: 4 },
  })
