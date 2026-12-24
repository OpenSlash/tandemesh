import { useState } from 'react'
import { Pressable, Text, View } from 'react-native'
import { ChevronDown } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme } from '../lib/theme'
import { Dialog } from './ui/dialog'
import { Option } from './ui/option'

/**
 * The current workspace, and the way to switch it, in the top bar of the tabs that follow
 * it (Tasks and Agents); Direct and the assistant span every workspace and do not show it.
 */
export function WorkspacePicker() {
  const { workspace, workspaces, selectWorkspace } = useWorkspace()
  const { t } = useI18n()
  const { colors } = useTheme()
  const [open, setOpen] = useState(false)

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${t('settings.workspace')}: ${workspace.name}`}
        hitSlop={6}
        className="flex-row items-center shrink self-start rounded-xl py-1 gap-2.5 -ml-1.5 pl-1.5 pr-2.5 active:opacity-70"
        onPress={() => setOpen(true)}
      >
        <View className="items-center justify-center rounded-[10px] border border-line2 w-[34px] h-[34px] bg-panel2">
          <Text className="text-fg text-base font-bold">{initial(workspace.name)}</Text>
        </View>
        <View className="shrink min-w-0">
          <Text className="text-muted text-xs leading-[14px]" numberOfLines={1}>{t('settings.workspace')}</Text>
          <Text className="text-fg text-lg leading-[20px] font-bold" numberOfLines={1}>{workspace.name}</Text>
        </View>
        <ChevronDown size={15} color={colors.muted} strokeWidth={2} />
      </Pressable>
      {open ? (
        <Dialog title={t('settings.workspace')} placement="top" flush onClose={() => setOpen(false)}>
          {workspaces.map((item) => (
            <Option
              key={item.id}
              label={item.name}
              selected={item.id === workspace.id}
              leading={
                <View className="items-center justify-center border border-line2 bg-panel2 rounded-lg w-7 h-7">
                  <Text className="text-fg font-bold text-sm">{initial(item.name)}</Text>
                </View>
              }
              onPress={() => {
                selectWorkspace(item.id)
                setOpen(false)
              }}
            />
          ))}
        </Dialog>
      ) : null}
    </>
  )
}

function initial(name: string) {
  return (name.trim()[0] ?? '?').toUpperCase()
}
