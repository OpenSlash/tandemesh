import type { ReactNode } from 'react'
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native'
import { closeUnlessTyping } from '../../lib/modalBack'
import { cn } from '../../lib/utils'
import { Modal } from '../Modal'
import { useBottomInset, useTopInset } from '../Screen'
import { Text } from './text'

interface Props {
  title: string
  onClose: () => void
  /** A form or a choice in the centre, a menu under the top bar, or a sheet from the bottom. */
  placement?: 'center' | 'top' | 'bottom'
  /** Rows bring their own side padding and run edge to edge. */
  flush?: boolean
  /** Between the title and the scrolling body, such as tabs. */
  header?: ReactNode
  /** Actions that stay in view while the body scrolls. */
  footer?: ReactNode
  /** Dialogs that open over this one: iOS presents one modal per screen, so they live inside it. */
  nested?: ReactNode
  children: ReactNode
}

const UNDER_TOP_BAR = 56
const place = {
  center: 'justify-center p-5',
  top: 'justify-start px-2.5 pb-5',
  bottom: 'justify-end pt-20',
}

/**
 * The one frame every layer over a page uses, as web/src/components/ui/dialog.tsx. Mount it to open it.
 * It is a native Modal, not a portal: that also covers a page that is itself a Modal.
 */
export function Dialog({ title, onClose, placement = 'center', flush, header, footer, nested, children }: Props) {
  const top = useTopInset()
  const bottom = useBottomInset()
  const sheet = placement === 'bottom'
  return (
    <Modal visible transparent animationType={sheet ? 'slide' : 'fade'} onRequestClose={closeUnlessTyping(onClose)}>
      <KeyboardAvoidingView style={styles.fill} behavior={Platform.OS === 'android' ? undefined : 'padding'}>
        <Pressable accessible={false} className="absolute inset-0 bg-black/55" onPress={onClose} />
        <View
          pointerEvents="box-none"
          className={cn('flex-1', place[placement])}
          style={placement === 'top' ? { paddingTop: top + UNDER_TOP_BAR } : undefined}
        >
          {/* Grouped, the whole dialog would be a single VoiceOver target. */}
          <View
            accessible={false}
            accessibilityViewIsModal
            onAccessibilityEscape={onClose}
            className={cn(
              'w-full max-w-[560px] shrink self-center overflow-hidden rounded-xl border border-line bg-panel',
              sheet && 'rounded-b-none border-b-0',
            )}
            style={sheet ? { paddingBottom: Math.max(bottom, 12) } : undefined}
          >
            <Text accessibilityRole="header" numberOfLines={2} className="px-4 pb-2 pt-4 text-lg font-semibold">{title}</Text>
            {header ? <View className="px-4">{header}</View> : null}
            <ScrollView className="shrink grow-0" keyboardShouldPersistTaps="handled">
              <View className={cn('pb-3', !flush && 'px-4')}>{children}</View>
            </ScrollView>
            {footer ? <View className="flex-row justify-end gap-2 px-4 pb-4 pt-1">{footer}</View> : null}
          </View>
        </View>
      </KeyboardAvoidingView>
      {nested}
    </Modal>
  )
}

const styles = StyleSheet.create({ fill: { flex: 1 } })
