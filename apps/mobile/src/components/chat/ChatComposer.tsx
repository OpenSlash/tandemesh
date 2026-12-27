import { type ReactNode } from 'react'
import { ActivityIndicator, Pressable, Text, TextInput, View, type TextInputProps } from 'react-native'
import { Send, Square, type LucideIcon } from 'lucide-react-native'
import { Icon } from '../ui/icon'
import { useI18n } from '../../lib/i18n'
import { useTheme } from '../../lib/theme'
import { useConnectivity } from '../../lib/SessionContext'
import { cn } from '../../lib/utils'

interface Props {
  value: string
  onChange: (text: string) => void
  onSend: () => void
  placeholder: string
  /** Sending is allowed even while the agent works when the chat queues messages. */
  canSend?: boolean
  sending?: boolean
  /** While set, a stop button takes the send button's place until there is text to send. */
  onStop?: () => void
  /** What this chat can change, such as the model, as chips under the text. */
  toolbar?: ReactNode
  /** A short note beside the buttons, such as the queued count. */
  note?: string
  /** Completions and the like, shown above the box. */
  above?: ReactNode
  onKeyPress?: TextInputProps['onKeyPress']
  /** Space to keep under the box, such as for a floating tab bar. */
  bottomGap?: number
}

/** The message box every chat uses: text, the chat's own chips, and one button to stop or send. */
export function ChatComposer({
  value,
  onChange,
  onSend,
  placeholder,
  canSend = true,
  sending = false,
  onStop,
  toolbar,
  note,
  above,
  onKeyPress,
  bottomGap = 0,
}: Props) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const { offline } = useConnectivity()
  const ready = !offline && canSend && !sending && Boolean(value.trim())
  // One button, as on the desktop: stop while the agent works, send once there is text to send.
  const stopping = Boolean(onStop) && !sending && !(canSend && value.trim())
  return (
    <>
      {above}
      <View className="rounded-2xl border border-line2 mx-3 px-3 mt-1.5 pt-2.5 pb-2 bg-panel" style={{ marginBottom: 12 + bottomGap }}>
        <TextInput
          className="p-0 min-h-[38px] max-h-[120px] text-fg text-base leading-[20px]"
          value={value}
          onChangeText={onChange}
          onKeyPress={onKeyPress}
          placeholder={placeholder}
          placeholderTextColor={colors.muted}
          multiline
        />
        <View className="flex-row items-center gap-1.5 mt-2">
          <View className="flex-1 flex-row items-center min-w-0">{toolbar}</View>
          {note ? <Text className="text-muted text-xs">{note}</Text> : null}
          {stopping ? (
            <Pressable onPress={onStop} disabled={offline} hitSlop={8} className={cn('items-center justify-center rounded-[18px] border border-line2 w-9 h-9 bg-fg/[0.06]', offline && 'opacity-40')} accessibilityLabel={t('chat.stop')}>
              <Square color={colors.fg} size={14} fill={colors.fg} />
            </Pressable>
          ) : (
            <Pressable
              onPress={onSend}
              disabled={!ready}
              className={cn(
                'items-center justify-center rounded-[18px] border border-action-border w-9 h-9 bg-action',
                !ready && 'opacity-40',
              )}
              accessibilityLabel={t('common.send')}
            >
              {sending ? <ActivityIndicator color={colors.actionFg} size="small" /> : <Icon as={Send} size={18} className="text-action-fg" />}
            </Pressable>
          )}
        </View>
      </View>
    </>
  )
}

/** A chip in the composer's toolbar, showing a setting in effect; tap to change it. */
export function ComposerChip({ label, onPress, accessibilityLabel, icon }: { label: string; onPress: () => void; accessibilityLabel: string; icon?: LucideIcon }) {
  return (
    <Pressable className="flex-row items-center rounded-md border border-line px-2 py-[5px] mr-1.5 max-w-40 gap-1 bg-panel2" hitSlop={4} onPress={onPress} accessibilityLabel={accessibilityLabel} accessibilityValue={icon ? { text: label } : undefined}>
      {icon ? <Icon as={icon} size={12} className="text-fg-soft" /> : null}
      <Text className="shrink text-fg-soft text-xs" numberOfLines={1}>{label}</Text>
    </Pressable>
  )
}
