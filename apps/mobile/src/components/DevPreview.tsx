import { useEffect, useRef, useState } from 'react'
import { Linking, Pressable, ScrollView, View } from 'react-native'
import { ChevronLeft, Globe, RefreshCw } from 'lucide-react-native'
import { WebView } from 'react-native-webview'
import { TandemeshClient, type LocalPort, type PreviewSource } from '../lib/api'
import { parsePreviewTarget, previewBase } from '../lib/devPreview'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { prepareTailnet, routed } from '../lib/tailnet'
import { Button } from './ui/button'
import { Icon } from './ui/icon'
import { Input } from './ui/input'
import { Text } from './ui/text'
import { Modal } from './Modal'
import { Screen } from './Screen'

type Target = { port: number; path: string }

/**
 * Shows a dev server that runs on the session's machine. It opens inside the
 * app: the built-in Tailscale node ends when the app goes to the background,
 * so a browser would lose the page.
 */
export function DevPreview({ source, id, onClose }: { source: PreviewSource; id: string; onClose: () => void }) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const [ports, setPorts] = useState<LocalPort[]>()
  const [revision, refresh] = useState(0)
  const [address, setAddress] = useState('')
  const [shown, setShown] = useState<{ url: string; origin: string }>()
  const [opening, setOpening] = useState(false)
  const [error, setError] = useState('')
  const [others, setOthers] = useState(false)
  // A late answer must not open a page over the list, nor after closing.
  const request = useRef(0)
  useEffect(() => () => { request.current++ }, [])

  useEffect(() => {
    let active = true
    setPorts(undefined)
    setError('')
    new TandemeshClient(host, token).localPorts(source, id).then(
      ({ items }) => { if (active) setPorts(items) },
      (reason) => { if (active) { setPorts([]); setError(userFacingError(reason, t)) } },
    )
    return () => { active = false }
  }, [host, token, source, id, revision, t])

  const open = async (target: Target) => {
    const asked = ++request.current
    setOpening(true)
    setError('')
    try {
      const opened = await new TandemeshClient(host, token).openPreview(source, id, target.port, target.path)
      const base = previewBase(host, opened.listenPort)
      if (!base) throw new Error(t('preview.unreachable'))
      await prepareTailnet([base])
      if (asked !== request.current) return
      const origin = routed(base)
      setShown({ url: origin + opened.path, origin })
      setAddress(`localhost:${target.port}${target.path}`)
    } catch (reason) {
      if (asked === request.current) setError(userFacingError(reason, t))
    } finally {
      if (asked === request.current) setOpening(false)
    }
  }
  const back = () => {
    request.current++
    setOpening(false)
    setError('')
    if (shown) {
      setShown(undefined)
      setAddress('')
    } else onClose()
  }
  const target = parsePreviewTarget(address)
  const here = ports?.filter((item) => item.here) ?? []
  const elsewhere = ports?.filter((item) => !item.here) ?? []
  const row = (item: LocalPort) => (
    <Pressable key={item.port} accessibilityRole="button" disabled={opening} onPress={() => void open({ port: item.port, path: '/' })}
      className="flex-row items-center gap-2.5 p-3.5 border-t border-line active:bg-panel2">
      <Icon as={Globe} size={16} className="text-muted" />
      <Text className="font-mono text-fg">localhost:{item.port}</Text>
      <Text numberOfLines={1} className="flex-1 text-right text-muted text-xs">{item.process}</Text>
    </Pressable>
  )
  return (
    <Modal visible animationType="slide" onRequestClose={back}>
      <Screen>
        <View className="flex-row items-center p-2.5 gap-2">
          <Button variant="ghost" size="icon" accessibilityLabel={t('common.back')} onPress={back}><Icon as={ChevronLeft} size={24} className="text-fg" /></Button>
          <Input className="flex-1 font-mono text-sm" value={address} onChangeText={setAddress} placeholder="localhost:3000"
            accessibilityLabel={t('preview.address')} autoCapitalize="none" autoCorrect={false} keyboardType="url" returnKeyType="go"
            onSubmitEditing={() => { if (target) void open(target) }} />
          {shown ? (
            <Button variant="ghost" size="icon" accessibilityLabel={t('directGit.refresh')} disabled={!target || opening} onPress={() => target && void open(target)}>
              <Icon as={RefreshCw} size={18} className="text-fg" />
            </Button>
          ) : (
            <Button variant="primary" size="sm" disabled={!target} loading={opening} onPress={() => target && void open(target)}><Text>{t('preview.open')}</Text></Button>
          )}
        </View>
        {error ? <Text accessibilityRole="alert" className="px-3.5 pb-2.5 text-err text-sm">{error}</Text> : null}
        {shown ? (
          <WebView key={shown.url} source={{ uri: shown.url }} style={{ flex: 1 }} originWhitelist={['*']} allowFileAccess={false}
            setSupportMultipleWindows={false} allowsBackForwardNavigationGestures
            onShouldStartLoadWithRequest={({ url, isTopFrame }) => {
              if (isTopFrame === false || url === 'about:blank' || url === shown.origin || url.startsWith(`${shown.origin}/`)) return true
              // Another site belongs in the browser, not under this address bar.
              if (/^https?:\/\//i.test(url)) void Linking.openURL(url).catch(() => undefined) // no browser to open it
              return false
            }} />
        ) : (
          <ScrollView keyboardShouldPersistTaps="handled">
            <View className="flex-row items-start pl-3.5 pr-2.5 pb-3 gap-2">
              <Text className="flex-1 text-muted text-sm">{t('preview.intro')}</Text>
              <Button variant="ghost" size="icon" accessibilityLabel={t('directGit.refresh')} disabled={!ports} onPress={() => refresh((n) => n + 1)}>
                <Icon as={RefreshCw} size={18} className="text-fg" />
              </Button>
            </View>
            {!ports ? <Text className="p-3.5 text-muted">{t('common.loading')}</Text> : (
              <>
                {here.map(row)}
                {here.length === 0 && !error ? <Text className="p-3.5 text-muted text-sm">{t('preview.none')}</Text> : null}
                {elsewhere.length > 0 ? (
                  <Pressable accessibilityRole="button" accessibilityState={{ expanded: others }} onPress={() => setOthers(!others)} className="p-3.5 border-t border-line">
                    <Text className="text-muted text-sm">{t('preview.others', { count: elsewhere.length })}</Text>
                  </Pressable>
                ) : null}
                {others ? elsewhere.map(row) : null}
              </>
            )}
          </ScrollView>
        )}
      </Screen>
    </Modal>
  )
}
