import { useEffect, useRef, useState, type RefObject } from 'react'
import { Linking, Pressable, ScrollView, View } from 'react-native'
import { ChevronLeft, Globe, MousePointerClick, RefreshCw, X } from 'lucide-react-native'
import { WebView } from 'react-native-webview'
import { TandemeshClient, type LocalPort, type PreviewSource } from '../lib/api'
import { parsePreviewTarget, previewBase, readPreviewMessage, type PickedElement } from '../lib/devPreview'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { prepareTailnet, routed } from '../lib/tailnet'
import { Button } from './ui/button'
import { Icon } from './ui/icon'
import { Input } from './ui/input'
import { Text } from './ui/text'
import { KeyboardSpace } from './KeyboardSpace'
import { Modal } from './Modal'
import { Screen } from './Screen'

type Target = { port: number; path: string }

/** Takes what should change about an element. False when it could not be taken. */
export type OnPick = (wish: string, port: number, element: PickedElement) => boolean

// How long a page has to answer that it can be picked from.
const PICK_ANSWER = 2500

/**
 * Shows a dev server that runs on the session's machine. It opens inside the
 * app: the built-in Tailscale node ends when the app goes to the background,
 * so a browser would lose the page.
 */
export function DevPreview({ source, id, onClose, onPick }: {
  source: PreviewSource
  id: string
  onClose: () => void
  /** Lets the person point at an element and say what to change; the preview closes once it is taken. */
  onPick?: OnPick
}) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const [ports, setPorts] = useState<LocalPort[]>()
  const [revision, refresh] = useState(0)
  const [address, setAddress] = useState('')
  const [shown, setShown] = useState<{ url: string; origin: string; port: number }>()
  const [opening, setOpening] = useState(false)
  const [error, setError] = useState('')
  const [others, setOthers] = useState(false)
  // A late answer must not open a page over the list, nor after closing.
  const request = useRef(0)
  useEffect(() => () => { request.current++ }, [])
  const page = useRef<WebView>(null)
  const pick = usePick(page)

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
      pick.reset()
      setShown({ url: origin + opened.path, origin, port: target.port })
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
      pick.reset()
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
          {shown && onPick ? (
            <Button variant="ghost" size="icon" className={pick.picking ? 'bg-panel2' : undefined} accessibilityLabel={t('preview.pick')} accessibilityState={{ selected: pick.picking }}
              onPress={() => (pick.picking ? pick.stop() : pick.start())}>
              <Icon as={MousePointerClick} size={18} className="text-fg" />
            </Button>
          ) : null}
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
          <KeyboardSpace className="flex-1">
            <WebView ref={page} key={shown.url} source={{ uri: shown.url }} style={{ flex: 1 }} originWhitelist={['*']} allowFileAccess={false}
              onMessage={onPick ? ({ nativeEvent }) => pick.heard(nativeEvent.data) : undefined}
              setSupportMultipleWindows={false} allowsBackForwardNavigationGestures
              onShouldStartLoadWithRequest={({ url, isTopFrame }) => {
                if (isTopFrame === false || url === 'about:blank' || url === shown.origin || url.startsWith(`${shown.origin}/`)) return true
                // Another site belongs in the browser, not under this address bar.
                if (/^https?:\/\//i.test(url)) void Linking.openURL(url).catch(() => undefined) // no browser to open it
                return false
              }} />
            {pick.element && onPick ? (
              <PickForm key={pick.count} element={pick.element} terminal={source === 'terminal-sessions'} onClear={pick.stop}
                onSend={(wish) => {
                  const taken = onPick(wish, shown.port, pick.element!)
                  if (taken) onClose()
                  return taken
                }} />
            ) : pick.picking || pick.silent ? (
              <Text accessibilityRole="alert" className="px-3.5 py-2.5 border-t border-line text-muted text-sm">{t(pick.picking ? 'preview.pickHint' : 'preview.pickSilent')}</Text>
            ) : null}
          </KeyboardSpace>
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

function usePick(page: RefObject<WebView | null>) {
  const [picking, setPicking] = useState(false)
  const [element, setElement] = useState<PickedElement>()
  const [silent, setSilent] = useState(false)
  const [count, setCount] = useState(0)
  const wanted = useRef(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current ?? 0), [])
  // The plane put a script into the page that listens for this.
  const tell = (on: boolean) => page.current?.injectJavaScript(`window.postMessage({tandemesh:'pick',on:${on}},'*');true;`)
  const want = (on: boolean) => {
    wanted.current = on
    setPicking(on)
    clearTimeout(timer.current ?? 0)
    if (on) timer.current = setTimeout(() => {
      tell(false) // it may still start late, and take the next tap
      want(false)
      setSilent(true)
    }, PICK_ANSWER)
  }
  const begin = (on: boolean) => {
    want(on)
    setElement(undefined)
    setSilent(false)
    setCount((n) => n + 1)
  }
  const heard = (data: string) => {
    const message = readPreviewMessage(data)
    // Only while asked for: a page may send this whenever it likes.
    if (!message || !wanted.current) return
    if (message.event === 'ready') tell(true) // the page was loaded anew
    else if (message.event === 'picking') clearTimeout(timer.current ?? 0)
    else {
      want(false)
      if (message.event === 'picked') setElement(message.element)
    }
  }
  return {
    picking, element, silent, count, heard,
    start: () => { begin(true); tell(true) },
    stop: () => { begin(false); tell(false) },
    /** For another page, which knows of nothing yet. */
    reset: () => begin(false),
  }
}

function PickForm({ element, terminal, onSend, onClear }: { element: PickedElement; terminal: boolean; onSend: (wish: string) => boolean; onClear: () => void }) {
  const { t } = useI18n()
  const [wish, setWish] = useState('')
  const [refused, setRefused] = useState(false)
  const send = () => { if (wish.trim()) setRefused(!onSend(wish)) }
  return (
    <View className="p-2.5 gap-2 border-t border-line">
      <View className="flex-row items-center gap-2 pl-1">
        <Text className="font-mono text-muted text-xs">{element.tag}</Text>
        <Text numberOfLines={1} className="flex-1 text-fg text-sm">{element.text || element.label}</Text>
        <Button variant="ghost" size="icon" accessibilityLabel={t('preview.pickClear')} onPress={onClear}><Icon as={X} size={18} className="text-fg" /></Button>
      </View>
      <View className="flex-row items-center gap-2">
        <Input className="flex-1" value={wish} onChangeText={setWish} placeholder={t('preview.pickWish')} accessibilityLabel={t('preview.pickWish')} returnKeyType="done" onSubmitEditing={send} />
        <Button variant="primary" size="sm" disabled={!wish.trim()} onPress={send}><Text>{t(terminal ? 'preview.pickToTerminal' : 'preview.pickToChat')}</Text></Button>
      </View>
      {refused ? <Text accessibilityRole="alert" className="px-1 text-err text-xs">{t('preview.pickNoControl')}</Text> : null}
    </View>
  )
}
