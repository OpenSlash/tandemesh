import { useCallback, useEffect, useState } from 'react'
import { Linking, View } from 'react-native'
import { useI18n } from '../lib/i18n'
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
import { cn } from '../lib/utils'

// Turns the built-in Tailscale node on and off and walks through its login, as plain
// content for a page of its own (settings, pairing) under that page's title.
// Renders nothing on builds without the node.
export function TailnetSetup({ className, onRunning }: { className?: string; onRunning?: (running: boolean) => void }) {
  const { t } = useI18n()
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

  useEffect(() => onRunning?.(status.state === 'running'), [status.state, onRunning])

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
    <View className={cn('gap-1', className)}>
      <Text className="text-muted text-base leading-[20px]">{t('tailnet.hint')}</Text>
      {status.state === 'starting' ? <Text className="mt-2.5 text-fg text-base">{t('tailnet.starting')}</Text> : null}
      {status.state === 'needs_login' ? (
        <>
          <Text className="mt-2.5 text-fg text-base">{t('tailnet.needsLogin')}</Text>
          {status.loginUrl ? (
            <Button
              variant="primary"
              onPress={() => void Linking.openURL(status.loginUrl ?? '')}
              className="mt-3.5"
            >
              <Text>{t('tailnet.signIn')}</Text>
            </Button>
          ) : null}
        </>
      ) : null}
      {status.state === 'running' ? (
        <Text className="mt-2.5 text-ok text-base">
          {t('tailnet.running')}
          {status.dnsName ? ` · ${status.dnsName}` : ''}
        </Text>
      ) : null}
      {status.state === 'error' ? <Text className="mt-1.5 text-err text-sm">{status.error || t('tailnet.failed')}</Text> : null}
      {!on ? (
        <TextField
          value={controlUrl}
          onChangeText={setControlUrl}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          placeholder={t('tailnet.controlPlaceholder')}
          containerClassName="mt-3.5"
        />
      ) : null}
      <Button
        variant={on ? 'secondary' : 'primary'}
        loading={busy}
        disabled={busy}
        onPress={() => void run(on ? stopTailnet : () => startTailnet(controlUrl))}
        className="mt-3.5"
      >
        <Text>{on ? t('tailnet.turnOff') : t('tailnet.turnOn')}</Text>
      </Button>
      {error ? <Text className="mt-1.5 text-err text-sm">{error}</Text> : null}
    </View>
  )
}
