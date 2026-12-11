import { useMemo } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { ChevronLeft } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useTheme, type ThemeColors } from '../lib/theme'

/**
 * The top of a pushed page on HarmonyOS, which has no native stack: a back chevron and
 * a centred title, drawn to match the iOS and Android header (navigation/routes.ts).
 */
export function StackHeader({ title, onBack }: { title: string; onBack: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={styles.bar}>
      <Text style={styles.title} numberOfLines={1}>
        {title}
      </Text>
      <Pressable accessibilityRole="button" accessibilityLabel={t('common.back')} hitSlop={8} style={styles.back} onPress={onBack}>
        <ChevronLeft size={26} color={colors.fg} strokeWidth={2} />
      </Pressable>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: {
      height: 44,
      justifyContent: 'center',
      backgroundColor: c.panel,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    // Centred across the whole bar, as the native header does, whatever the back button's width.
    title: { color: c.fg, fontSize: 17, fontWeight: '600', textAlign: 'center', paddingHorizontal: 56 },
    back: { position: 'absolute', left: 6, top: 0, bottom: 0, width: 44, justifyContent: 'center', alignItems: 'center' },
  })
