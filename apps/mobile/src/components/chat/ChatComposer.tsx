import { useMemo, type ReactNode } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View, type TextInputProps } from 'react-native'
import { Send, Square, type LucideIcon } from 'lucide-react-native'
import { useI18n } from '../../lib/i18n'
import { font } from '../../lib/font'
import { tint, useTheme, type ThemeColors } from '../../lib/theme'

interface Props {
  value: string
  onChange: (text: string) => void
  onSend: () => void
  placeholder: string
  /** Sending is allowed even while the agent works when the chat queues messages. */
  canSend?: boolean
  sending?: boolean
  /** While set, a stop button ends the agent's turn. */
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

/** The message box every chat uses: text, the chat's own chips, stop and send. */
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
  const styles = useMemo(() => makeStyles(colors), [colors])
  const ready = canSend && !sending && Boolean(value.trim())
  return (
    <>
      {above}
      <View style={[styles.shell, { marginBottom: 12 + bottomGap }]}>
        <TextInput
          style={styles.input}
          value={value}
          onChangeText={onChange}
          onKeyPress={onKeyPress}
          placeholder={placeholder}
          placeholderTextColor={colors.muted}
          multiline
        />
        <View style={styles.toolbar}>
          <View style={styles.chips}>{toolbar}</View>
          {note ? <Text style={styles.note}>{note}</Text> : null}
          {onStop ? (
            <Pressable onPress={onStop} hitSlop={8} style={styles.stop} accessibilityLabel={t('chat.stop')}>
              <Square color={colors.fg} size={14} fill={colors.fg} />
            </Pressable>
          ) : null}
          <Pressable
            onPress={onSend}
            disabled={!ready}
            style={[styles.send, !ready && styles.sendDisabled]}
            accessibilityLabel={t('common.send')}
          >
            {sending ? <ActivityIndicator color={colors.actionFg} size="small" /> : <Send color={colors.actionFg} size={18} />}
          </Pressable>
        </View>
      </View>
    </>
  )
}

/** A chip in the composer's toolbar, showing a setting in effect; tap to change it. */
export function ComposerChip({ label, onPress, accessibilityLabel, icon: Icon }: { label: string; onPress: () => void; accessibilityLabel: string; icon?: LucideIcon }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Pressable style={styles.chip} hitSlop={4} onPress={onPress} accessibilityLabel={accessibilityLabel} accessibilityValue={Icon ? { text: label } : undefined}>
      {Icon ? <Icon color={colors.fgSoft} size={12} /> : null}
      <Text style={styles.chipText} numberOfLines={1}>{label}</Text>
    </Pressable>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    shell: {
      marginHorizontal: 12,
      marginTop: 6,
      borderRadius: 16,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      paddingHorizontal: 12,
      paddingTop: 10,
      paddingBottom: 8,
    },
    input: { color: c.fg, fontSize: font.base, lineHeight: 20, minHeight: 38, maxHeight: 120, padding: 0 },
    toolbar: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 8 },
    chips: { flex: 1, minWidth: 0, flexDirection: 'row', alignItems: 'center' },
    note: { color: c.muted, fontSize: font.xs },
    stop: {
      width: 36,
      height: 36,
      borderRadius: 18,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: tint(c.fg, 0.06),
      alignItems: 'center',
      justifyContent: 'center',
    },
    send: {
      width: 36,
      height: 36,
      borderRadius: 18,
      backgroundColor: c.action,
      borderWidth: 1,
      borderColor: c.actionBorder,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sendDisabled: { opacity: 0.4 },
    chip: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line,
      backgroundColor: c.panel2,
      paddingHorizontal: 8,
      paddingVertical: 5,
      marginRight: 6,
      maxWidth: 160,
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
    },
    chipText: { color: c.fgSoft, fontSize: font.xs, flexShrink: 1 },
  })
