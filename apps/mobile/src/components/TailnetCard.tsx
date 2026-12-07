import { useCallback, useEffect, useMemo, useState } from 'react'
import { Linking, StyleSheet, Text, TextInput, View, type StyleProp, type ViewStyle } from 'react-native'
import { useI18n } from '../lib/i18n'
import { useTheme, type ThemeColors } from '../lib/theme'
import {
  startTailnet,
  stopTailnet,
  tailnetAvailable,
  tailnetSettings,
  tailnetStatus,
  type TailnetStatus,
} from '../lib/tailnet'
import { Button } from './Button'

// Turns the built-in Tailscale node on and off and walks through its login.
// Renders nothing on builds without the node.
export function TailnetCard({ style }: { style?: StyleProp<ViewStyle> }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [status, setStatus] = useState<TailnetStatus>({ state: 'off' })
  const [controlUrl, setControlUrl] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => setStatus(await tailnetStatus()), [])

  useEffect(() => {
    if (!tailnetAvailable()) return
    void tailnetSettings().then((saved) => setControlUrl(saved.controlUrl))
    void refresh()
  }, [refresh])

  // Poll while the node starts or waits for the login in the browser.
  useEffect(() => {
    if (status.state !== 'starting' && status.state !== 'needs_login') return
    const timer = setInterval(() => void refresh(), 2000)
    return () => clearInterval(timer)
  }, [status.state, refresh])

  if (!tailnetAvailable()) return null

  const run = async (action: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause))
    } finally {
      setBusy(false)
      void refresh()
    }
  }

  const on = status.state !== 'off'
  return (
    <View style={[styles.card, style]}>
      <Text style={styles.label}>{t('tailnet.title')}</Text>
      <Text style={styles.hint}>{t('tailnet.hint')}</Text>
      {status.state === 'starting' ? <Text style={styles.value}>{t('tailnet.starting')}</Text> : null}
      {status.state === 'needs_login' ? (
        <>
          <Text style={styles.value}>{t('tailnet.needsLogin')}</Text>
          {status.loginUrl ? (
            <Button
              label={t('tailnet.signIn')}
              variant="primary"
              size="sm"
              onPress={() => void Linking.openURL(status.loginUrl ?? '')}
              style={styles.button}
            />
          ) : null}
        </>
      ) : null}
      {status.state === 'running' ? (
        <Text style={styles.ok}>
          {t('tailnet.running')}
          {status.dnsName ? ` · ${status.dnsName}` : ''}
        </Text>
      ) : null}
      {status.state === 'error' ? <Text style={styles.error}>{status.error || t('tailnet.failed')}</Text> : null}
      {!on ? (
        <TextInput
          value={controlUrl}
          onChangeText={setControlUrl}
          autoCapitalize="none"
          autoCorrect={false}
          placeholder={t('tailnet.controlPlaceholder')}
          placeholderTextColor={colors.faint}
          style={styles.input}
        />
      ) : null}
      <Button
        label={on ? t('tailnet.turnOff') : t('tailnet.turnOn')}
        variant={on ? 'secondary' : 'primary'}
        size="sm"
        loading={busy}
        disabled={busy}
        onPress={() => void run(on ? stopTailnet : () => startTailnet(controlUrl))}
        style={styles.button}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    card: { marginHorizontal: 16, marginTop: 16, borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14, gap: 4 },
    label: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 6 },
    hint: { color: c.muted, fontSize: 12 },
    value: { color: c.fg, fontSize: 13, marginTop: 6 },
    ok: { color: c.ok, fontSize: 13, marginTop: 6 },
    error: { color: c.err, fontSize: 12, marginTop: 6 },
    input: {
      marginTop: 8,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      paddingHorizontal: 12,
      paddingVertical: 9,
      fontSize: 13,
    },
    button: { marginTop: 10, alignSelf: 'flex-start' },
  })
