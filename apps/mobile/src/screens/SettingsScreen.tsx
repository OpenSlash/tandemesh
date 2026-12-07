import { useMemo } from 'react'
import { Alert, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Screen } from '../components/Screen'
import { useTheme, type ThemeColors, type ThemeMode } from '../lib/theme'
import { useI18n, type Lang } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useConnection } from '../components/ConnectionGate'
import { HostList } from '../components/HostList'
import { Button } from '../components/Button'
import { NotificationBell } from '../components/NotificationBell'
import { PlaneOverview } from '../components/PlaneOverview'
import { TailnetCard } from '../components/TailnetCard'

const APP_VERSION = '0.1.0'

export function SettingsScreen() {
  const { onSignOut } = useSession()
  const { host, hosts, switchHost } = useConnection()
  const { workspace, workspaces } = useWorkspace()
  const { t, lang, setLang } = useI18n()
  const { colors, mode, setMode } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const confirmSignOut = () => {
    Alert.alert(t('settings.unpairTitle'), t('settings.unpairBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      { text: t('settings.unpairAction'), style: 'destructive', onPress: onSignOut },
    ])
  }

  return (
    <Screen>
      <ScrollView contentContainerStyle={styles.content}>
        <View style={styles.header}>
          <View style={styles.headerText}>
            <Text style={styles.brand}>Tandemesh</Text>
            <Text style={styles.title}>{t('settings.title')}</Text>
          </View>
          <NotificationBell />
        </View>

        <View style={styles.card}>
          <HostList hosts={hosts} current={host} onPick={switchHost} />
        </View>

        <TailnetCard />

        <View style={styles.card}>
          <Text style={styles.label}>{t('settings.workspace')}</Text>
          <Text style={styles.value}>{workspace.name}</Text>
          <Text style={styles.label}>{t('settings.workspaces')}</Text>
          <Text style={styles.value}>{workspaces.map((item) => item.name).join(', ')}</Text>
        </View>

        <PlaneOverview />

        <View style={styles.card}>
          <Text style={styles.label}>{t('settings.language')}</Text>
          <View style={styles.langRow}>
            {([
              ['en', 'English'],
              ['zh', '中文'],
            ] as [Lang, string][]).map(([value, label]) => (
              <Pressable
                key={value}
                style={[styles.langButton, lang === value && styles.langActive]}
                onPress={() => setLang(value)}
              >
                <Text style={[styles.langText, lang === value && styles.langTextActive]}>{label}</Text>
              </Pressable>
            ))}
          </View>
        </View>

        <View style={styles.card}>
          <Text style={styles.label}>{t('settings.theme')}</Text>
          <View style={styles.langRow}>
            {([
              ['system', t('settings.theme.system')],
              ['light', t('settings.theme.light')],
              ['dark', t('settings.theme.dark')],
            ] as [ThemeMode, string][]).map(([value, label]) => (
              <Pressable
                key={value}
                style={[styles.langButton, mode === value && styles.langActive]}
                onPress={() => setMode(value)}
              >
                <Text style={[styles.langText, mode === value && styles.langTextActive]}>{label}</Text>
              </Pressable>
            ))}
          </View>
        </View>

        <View style={styles.card}>
          <Text style={styles.label}>{t('settings.version')}</Text>
          <Text style={styles.value}>{APP_VERSION}</Text>
          <Text style={styles.label}>{t('settings.platform')}</Text>
          <Text style={styles.value}>{Platform.OS}</Text>
        </View>

        <Button label={t('settings.unpair')} variant="danger" onPress={confirmSignOut} style={styles.button} />
      </ScrollView>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  content: { paddingBottom: 130 },
  header: { flexDirection: 'row', alignItems: 'center', paddingHorizontal: 20, paddingVertical: 12, borderBottomWidth: 1, borderBottomColor: c.line },
  headerText: { flex: 1 },
  brand: { color: c.muted, fontSize: 10, letterSpacing: 2, textTransform: 'uppercase' },
  title: { color: c.fg, fontSize: 20, fontWeight: '600', marginTop: 2 },
  card: { marginHorizontal: 16, marginTop: 16, borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14, gap: 4 },
  label: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 6 },
  value: { color: c.fg, fontSize: 13 },
  langRow: { flexDirection: 'row', gap: 8, marginTop: 6 },
  langButton: { flex: 1, borderRadius: 6, borderWidth: 1, borderColor: c.line2, alignItems: 'center', paddingVertical: 9 },
  langActive: { borderColor: c.line2, backgroundColor: c.panel2 },
  langText: { color: c.muted, fontSize: 12 },
  langTextActive: { color: c.fg, fontWeight: '600' },
  button: { marginHorizontal: 16, marginTop: 20 },
})
