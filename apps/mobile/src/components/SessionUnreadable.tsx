import { useMemo } from 'react'
import { StyleSheet, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { Screen } from './Screen'

/** Shown instead of the pairing pages when the saved pairing could not be read. */
export function SessionUnreadable({ onRetry, onSignOut }: { onRetry: () => void; onSignOut: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Screen>
      <View style={styles.content}>
        <Text style={styles.title}>{t('connect.unreadableTitle')}</Text>
        <Text style={styles.body}>{t('connect.unreadableBody')}</Text>
        <Button variant="primary" onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <Button onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </View>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    content: { flex: 1, justifyContent: 'center', padding: 24, gap: 14 },
    title: { color: c.fg, fontSize: 22, fontWeight: '600' },
    body: { color: c.muted, fontSize: font.base, lineHeight: 20 },
  })
