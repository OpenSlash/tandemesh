import { useMemo, type ReactNode } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { ChevronLeft } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useTheme, type ThemeColors } from '../lib/theme'

/**
 * The top of a pushed page on HarmonyOS, which has no native stack: a back chevron and
 * a centred title, drawn to match the iOS and Android header (navigation/routes.ts).
 */
/** topInset: the status bar above, which the bar's colour fills as the native header's does. */
export function StackHeader({ title, onBack, topInset = 0, right }: { title: string; onBack: () => void; topInset?: number; right?: ReactNode }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={[styles.bar, { height: BAR_HEIGHT + topInset, paddingTop: topInset }]}>
      <Text style={styles.title} numberOfLines={1}>
        {title}
      </Text>
      <Pressable accessibilityRole="button" accessibilityLabel={t('common.back')} hitSlop={8} style={[styles.back, { top: topInset }]} onPress={onBack}>
        <View style={styles.backCircle}>
          <ChevronLeft size={24} color={colors.fg} strokeWidth={2} />
        </View>
      </Pressable>
      {right ? <View style={[styles.right, { top: topInset }]}>{right}</View> : null}
    </View>
  )
}

// Room for the round back button with space above and below it, as the iOS 26 header leaves.
const BAR_HEIGHT = 56

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: {
      justifyContent: 'center',
      backgroundColor: c.panel,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    // Centred across the whole bar, as the native header does, whatever the back button's width.
    title: { color: c.fg, fontSize: 17, fontWeight: '600', textAlign: 'center', paddingHorizontal: 56 },
    back: { position: 'absolute', left: 8, top: 0, bottom: 0, justifyContent: 'center' },
    right: { position: 'absolute', right: 8, top: 0, bottom: 0, justifyContent: 'center' },
    // A round button with a soft shadow, like the back button of the iOS 26 header.
    backCircle: {
      width: 40,
      height: 40,
      borderRadius: 20,
      alignItems: 'center',
      justifyContent: 'center',
      backgroundColor: c.panel,
      shadowColor: '#000',
      shadowOpacity: 0.12,
      shadowRadius: 8,
      shadowOffset: { width: 0, height: 2 },
      elevation: 3,
    },
  })
