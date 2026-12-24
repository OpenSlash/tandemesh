import { useMemo, type ReactNode } from 'react'
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { DIALOG_WIDTH } from '../lib/layout'
import { closeUnlessTyping } from '../lib/modalBack'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Modal } from './Modal'
import { useBottomInset, useTopInset } from './Screen'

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

/** The one frame every layer over a page uses, as web/src/components/ui/dialog.tsx. Mount it to open it. */
export function Dialog({ title, onClose, placement = 'center', flush, header, footer, nested, children }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const top = useTopInset()
  const bottom = useBottomInset()
  return (
    <Modal visible transparent animationType={placement === 'bottom' ? 'slide' : 'fade'} onRequestClose={closeUnlessTyping(onClose)}>
      <KeyboardAvoidingView
        style={[styles.backdrop, styles[placement], placement === 'top' && { paddingTop: top + UNDER_TOP_BAR }]}
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      >
        <Pressable accessible={false} style={StyleSheet.absoluteFill} onPress={onClose} />
        {/* Grouped, the whole dialog would be a single VoiceOver target. */}
        <View
          accessible={false}
          accessibilityViewIsModal
          onAccessibilityEscape={onClose}
          style={[styles.panel, placement === 'bottom' && [styles.sheet, { paddingBottom: Math.max(bottom, 12) }]]}
        >
          <Text accessibilityRole="header" style={styles.title} numberOfLines={2}>{title}</Text>
          {header ? <View style={styles.padded}>{header}</View> : null}
          <ScrollView
            style={styles.body}
            contentContainerStyle={[styles.bodyContent, !flush && styles.padded]}
            keyboardShouldPersistTaps="handled"
          >
            {children}
          </ScrollView>
          {footer ? <View style={styles.footer}>{footer}</View> : null}
        </View>
      </KeyboardAvoidingView>
      {nested}
    </Modal>
  )
}

const UNDER_TOP_BAR = 56

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)' },
    center: { justifyContent: 'center', padding: 20 },
    top: { justifyContent: 'flex-start', paddingHorizontal: 10, paddingBottom: 20 },
    bottom: { justifyContent: 'flex-end', paddingTop: 80 },
    panel: { ...DIALOG_WIDTH, flexShrink: 1, borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, overflow: 'hidden' },
    sheet: { borderBottomLeftRadius: 0, borderBottomRightRadius: 0, borderBottomWidth: 0 },
    title: { color: c.fg, fontSize: font.lg, fontWeight: '600', paddingHorizontal: 16, paddingTop: 16, paddingBottom: 8 },
    padded: { paddingHorizontal: 16 },
    body: { flexGrow: 0, flexShrink: 1 },
    bodyContent: { paddingBottom: 12 },
    footer: { flexDirection: 'row', justifyContent: 'flex-end', gap: 8, paddingHorizontal: 16, paddingTop: 4, paddingBottom: 16 },
  })
