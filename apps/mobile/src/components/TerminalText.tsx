import { useState } from 'react'
import { Alert, KeyboardAvoidingView, Platform, ScrollView, TextInput, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { pasteIssue } from '../lib/terminal'
import { useTheme } from '../lib/theme'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { Modal } from './Modal'
import { useSideInsets, useBottomInset, useTopInset } from './Screen'

interface Props {
  initial: string
  onPaste?: (text: string) => void
  onDismiss: () => void
}

// Keep editing and selection native: the IME can finish composing before any
// text reaches the PTY, and copying never needs app-wide clipboard access.
export function TerminalText({ initial, onPaste, onDismiss }: Props) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const [text, setText] = useState(initial)
  const issue = onPaste && pasteIssue(text)
  const sides = useSideInsets()
  const top = useTopInset()
  const bottom = useBottomInset()
  function confirm() {
    if (!onPaste || !text || issue) return
    if (!/[\r\n]/.test(text)) return onPaste(text)
    Alert.alert(t('terminal.multiline'), undefined, [
      { text: t('common.cancel'), style: 'cancel' },
      { text: t('terminal.paste'), onPress: () => onPaste(text) },
    ])
  }
  return (
    <Modal visible transparent onRequestClose={onDismiss}>
      <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={{ flex: 1, backgroundColor: '#0008', paddingLeft: sides.left, paddingRight: sides.right }}>
        <View style={{ flex: 1, marginHorizontal: 10, marginTop: top + 6, marginBottom: bottom + 6, padding: 10, gap: 8, backgroundColor: colors.panel, borderRadius: 10 }}>
          <View style={{ flexDirection: 'row', justifyContent: 'space-between' }}>
            <Button size="sm" onPress={onDismiss}><Text>{t(onPaste ? 'common.cancel' : 'common.back')}</Text></Button>
            {onPaste && <Button size="sm" variant="primary" disabled={!text || !!issue} onPress={confirm}><Text>{t('terminal.paste')}</Text></Button>}
          </View>
          {onPaste ? <>
            <Text style={{ color: issue ? colors.err : colors.muted }}>{t(issue || 'terminal.pasteHint')}</Text>
            <TextInput autoFocus multiline autoCapitalize="none" autoCorrect={false} spellCheck={false}
              accessibilityLabel={t('terminal.compose')} value={text} onChangeText={setText}
              style={{ flex: 1, textAlignVertical: 'top', color: colors.fg, backgroundColor: colors.bg, padding: 8 }} />
          </> : <>
            <Text style={{ color: colors.muted }}>{t('terminal.copyHint')}</Text>
            <ScrollView><Text selectable style={{ color: colors.fg, fontFamily: Platform.OS === 'ios' ? 'Menlo' : 'monospace' }}>{text}</Text></ScrollView>
          </>}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  )
}
