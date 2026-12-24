import { useCallback, useEffect, useMemo, useState } from 'react'
import { Linking, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native'
import { useI18n } from '../lib/i18n'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import {
  startTailnet,
  stopTailnet,
  tailnetAvailable,
  tailnetSettings,
  tailnetStatus,
  type TailnetStatus,
} from '../lib/tailnet'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { TextField } from './ui/text-field'

// Turns the built-in Tailscale node on and off and walks through its login, as plain
// content for a page of its own (settings, pairing) under that page's title.
// Renders nothing on builds without the node.
export function TailnetSetup({ style }: { style?: StyleProp<ViewStyle> }) {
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
    <View style={[styles.root, style]}>
      <Text style={styles.hint}>{t('tailnet.hint')}</Text>
      {status.state === 'starting' ? <Text style={styles.value}>{t('tailnet.starting')}</Text> : null}
      {status.state === 'needs_login' ? (
        <>
          <Text style={styles.value}>{t('tailnet.needsLogin')}</Text>
          {status.loginUrl ? (
            <Button
              variant="primary"
              onPress={() => void Linking.openURL(status.loginUrl ?? '')}
              style={styles.button}
            >
              <Text>{t('tailnet.signIn')}</Text>
            </Button>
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
        <TextField
          value={controlUrl}
          onChangeText={setControlUrl}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          placeholder={t('tailnet.controlPlaceholder')}
          style={styles.field}
        />
      ) : null}
      <Button
        variant={on ? 'secondary' : 'primary'}
        loading={busy}
        disabled={busy}
        onPress={() => void run(on ? stopTailnet : () => startTailnet(controlUrl))}
        style={styles.button}
      >
        <Text>{on ? t('tailnet.turnOff') : t('tailnet.turnOn')}</Text>
      </Button>
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    root: { gap: 4 },
    hint: { color: c.muted, fontSize: font.base, lineHeight: 20 },
    value: { color: c.fg, fontSize: font.base, marginTop: 10 },
    ok: { color: c.ok, fontSize: font.base, marginTop: 10 },
    error: { color: c.err, fontSize: font.sm, marginTop: 6 },
    field: { marginTop: 14 },
    button: { marginTop: 14 },
  })
