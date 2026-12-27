import { useState } from 'react'
import { Alert, KeyboardAvoidingView, Platform, ScrollView, TextInput, View } from 'react-native'
import { X } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { pasteIssue } from '../lib/terminal'
import { Button } from './ui/button'
import { Icon } from './ui/icon'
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
      <KeyboardAvoidingView behavior={Platform.OS === 'android' ? undefined : 'padding'}
        style={{ flex: 1, backgroundColor: '#0008', paddingLeft: sides.left, paddingRight: sides.right }}>
        <View className="flex-1 p-2.5 rounded-[10px] mx-2.5 gap-2 bg-panel" style={{ marginTop: top + 6, marginBottom: bottom + 6 }}>
          <View className="flex-row items-center justify-between">
            <Button variant="ghost" size="icon" accessibilityLabel={t('common.close')} onPress={onDismiss}>
              <Icon as={X} size={20} className="text-fg" />
            </Button>
            {onPaste && <Button size="sm" variant="primary" disabled={!text || !!issue} onPress={confirm}><Text>{t('terminal.paste')}</Text></Button>}
          </View>
          {onPaste ? <>
            <Text className={issue ? 'text-err' : 'text-muted'}>{t(issue || 'terminal.pasteHint')}</Text>
            <TextInput autoFocus multiline autoCapitalize="none" autoCorrect={false} spellCheck={false}
              accessibilityLabel={t('terminal.compose')} value={text} onChangeText={setText}
              className="flex-1 p-2 text-fg bg-bg" style={{ textAlignVertical: 'top' }} />
          </> : <>
            <Text className="text-muted">{t('terminal.copyHint')}</Text>
            <ScrollView><Text selectable className="font-mono text-fg">{text}</Text></ScrollView>
          </>}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  )
}
