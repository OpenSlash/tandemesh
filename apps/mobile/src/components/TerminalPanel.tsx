import { useEffect, useRef, useState } from 'react'
import { Alert, AppState, Keyboard, KeyboardAvoidingView, Platform, ScrollView, Text, TextInput, View } from 'react-native'
import { WebView } from 'react-native-webview'
import type { TerminalSession } from '../lib/api'
import { useTerminalAwake } from '../lib/KeepAwake'
import { showTerminalKeyboard } from '../lib/device'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { routed } from '../lib/tailnet'
import { keys, pageAction, terminalEnded, terminalPaste, terminalURL } from '../lib/terminal'
import { terminalPage } from '../lib/terminalDocument'
import { useTheme } from '../lib/theme'
import { TerminalText } from './TerminalText'
import { DirectChanges } from './DirectChanges'
import { Button } from './Button'

interface Props {
  initial: TerminalSession
  focused: boolean
  created: boolean
  sidebar?: { open: boolean; toggle: () => void }
  keyInset?: number
  onList?: () => void
  onClose: () => void
  onReopen: () => void
}

export function TerminalPanel({ initial, focused, created, sidebar, keyInset = 0, onList, onClose, onReopen }: Props) {
  const { host, token, routePending } = useSession()
  const { t } = useI18n()
  const [gap, setGap] = useState(false)
  const [needle, setNeedle] = useState<string | null>(null)
  const [matches, setMatches] = useState('')
  const [exact, setExact] = useState(false)
  const [changesOpen, setChangesOpen] = useState(false)
  const { colors } = useTheme()
  const harmony = (Platform.OS as string) === 'harmony'
  const avoidKeyboard = Platform.OS === 'ios' || harmony
  const [shortPanel, setShortPanel] = useState(false)
  const [headerOffset, setHeaderOffset] = useState(0)
  const page = useRef<WebView>(null)
  const socket = useRef<WebSocket | null>(null)
  const after = useRef(0)
  const auto = useRef(created)
  const [renderer, setRenderer] = useState<'loading' | 'ready' | 'failed'>('loading')
  const ready = renderer === 'ready'
  const [active, setActive] = useState(() => AppState.currentState === 'active')
  const [attempt, setAttempt] = useState(0)
  const [session, setSession] = useState(initial)
  const [lease, setLease] = useState<number | null>(null)
  const [failed, setFailed] = useState(false)
  const ended = useRef(terminalEnded(initial))
  const grant = useRef(0)
  const [editor, setEditor] = useState<{ text: string; lease?: number }>()

  const deliver = (frame: object) => page.current?.injectJavaScript(`window.receive(${JSON.stringify(frame)});true;`)
  const send = (frame: object) => {
    if (socket.current?.readyState === WebSocket.OPEN) socket.current.send(JSON.stringify(frame))
  }

  useEffect(() => {
    const listener = AppState.addEventListener('change', (state) => setActive(state === 'active'))
    return () => listener.remove()
  }, [])

  // A script parse error can finish loading the HTML without ever posting ready.
  // The WebSocket timeout cannot cover this phase: it starts only after ready.
  useEffect(() => {
    if (!active || !focused || renderer !== 'loading') return
    const timer = setTimeout(() => setRenderer('failed'), 10000)
    return () => clearTimeout(timer)
  }, [active, focused, renderer])

  useEffect(() => {
    // Creation can finish in the background, before the page or its socket exists.
    if (!active || !focused || routePending) {
      auto.current = false
      return
    }
    if (!ready) return
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    let delay = 750
    const control = (value: number | null) => {
      if (grant.current !== value) setEditor((old) => old?.lease ? undefined : old)
      grant.current = value ?? 0
      setLease(value)
      deliver({ type: 'control', lease: grant.current })
    }
    const connect = () => {
      setFailed(false)
      const url = routed(terminalURL(host, initial.id, after.current, auto.current))
      const ws = new WebSocket(url, undefined, { headers: { Authorization: `Bearer ${token}` } })
      socket.current = ws
      // Never silently re-acquire ownership after switching away from the app.
      auto.current = false
      const disconnected = () => {
        if (stopped || socket.current !== ws) return
        clearTimeout(timer)
        socket.current = null
        control(null)
        if (ended.current) return
        setFailed(true)
        timer = setTimeout(connect, delay)
        delay = Math.min(delay * 2, 12000)
      }
      ws.onclose = disconnected
      timer = setTimeout(() => {
        // Closing a stalled native handshake may not produce a close event.
        disconnected()
        ws.close()
      }, 10000)
      ws.onmessage = ({ data }) => {
        if (stopped || socket.current !== ws || typeof data !== 'string') return
        let frame: { type: string; lease?: number; terminal?: TerminalSession; seq?: number; data?: string }
        try { frame = JSON.parse(data) } catch { return }
        if (frame.type === 'control') {
          clearTimeout(timer)
          delay = 750
          control(frame.lease ?? 0)
        } else if (frame.type === 'terminal' && frame.terminal) {
          ended.current = terminalEnded(frame.terminal)
          setSession(frame.terminal)
          if (ended.current) control(0)
        } else if (frame.type === 'output' && frame.seq && frame.seq > after.current) {
          if (frame.seq !== after.current + 1) setGap(true)
          after.current = frame.seq
          deliver({ type: 'output', data: frame.data ?? '' })
        }
      }
    }
    connect()
    return () => {
      stopped = true
      clearTimeout(timer)
      socket.current?.close()
      socket.current = null
      control(null)
    }
  }, [active, focused, ready, routePending, host, token, initial.id, attempt])

  const owns = Boolean(lease && !terminalEnded(session))
  const compact = owns && shortPanel
  useEffect(() => {
    if (Platform.OS === 'android' && ready) deliver({ type: 'compact', enabled: compact })
  }, [compact, ready])

  const awake = useTerminalAwake(Boolean(active && focused && ready && !routePending && lease && !terminalEnded(session)))

  if (renderer === 'failed') {
    return (
      <View style={{ flex: 1, padding: 14, gap: 10 }}>
        {onList && <Button label={t('terminal.list')} onPress={onList} />}
        <Text style={{ color: colors.err }}>{t('terminal.rendererFailed')}</Text>
        <Button label={t('common.retry')} onPress={() => {
          auto.current = false
          after.current = 0
          setRenderer('loading')
        }} />
      </View>
    )
  }

  const pressKey = (data: string) => {
    if (lease && lease === grant.current) send({ type: 'input', lease, data })
  }
  const controls = (
    <>
      {sidebar && <Button size="sm" label={t(sidebar.open ? 'terminal.hideSidebar' : 'terminal.showSidebar')} onPress={sidebar.toggle} />}
      {onList && <Button size="sm" label={t('terminal.list')} onPress={onList} />}
      {terminalEnded(session) ? <Button size="sm" label={t('flow.new')} onPress={onReopen} />
      : failed ? <Button size="sm" label={t('terminal.reconnect')} onPress={() => setAttempt((v) => v + 1)} />
      : lease === null ? <Text style={{ color: colors.muted }}>{t('terminal.connecting')}</Text>
      : <>
        {!owns && <Text style={{ color: colors.muted }}>{t('terminal.watch')}</Text>}
        <Button size="sm" label={t(owns ? 'terminal.release' : 'terminal.take')}
          onPress={() => send(owns ? { type: 'release', lease } : { type: 'takeover' })} />
      </>}
      <Button size="sm" label={t('flow.search')} disabled={!ready} onPress={() => {
        deliver({ type: 'blur' })
        deliver({ type: 'search' })
        setMatches('')
        setNeedle(needle === null ? '' : null)
      }} />
      <Button size="sm" label={t('terminal.copy')} disabled={!ready} onPress={() => deliver({ type: 'copy' })} />
      <Button size="sm" label={t('directGit.title')} onPress={() => {
        deliver({ type: 'blur' })
        setChangesOpen(true)
      }} />
      {owns && awake.toggle && <Button size="sm" label={t(awake.enabled ? 'terminal.awakeOff' : 'terminal.awakeOn')} onPress={awake.toggle} />}
      {[-1, 1].map((delta) => <Button size="sm" key={delta} label={delta < 0 ? 'A−' : 'A+'} onPress={() => deliver({ type: 'zoom', delta })} />)}
      {owns && <Button size="sm" variant="danger" label={t('terminal.close')} onPress={() => Alert.alert(t('terminal.confirmClose'), undefined, [
        { text: t('common.cancel'), style: 'cancel' },
        { text: t('terminal.close'), style: 'destructive', onPress: () => { if (grant.current === lease) onClose() } },
      ])} />}
    </>
  )
  return (
    <KeyboardAvoidingView style={{ flex: 1 }} keyboardVerticalOffset={headerOffset} behavior={avoidKeyboard ? 'padding' : undefined}
      onLayout={Platform.OS === 'android' ? ({ nativeEvent }) => {
        // Android resizes the whole panel for the IME. Two bars cost 86 dp;
        // keep room for at least six default-size rows before splitting them.
        const { height } = nativeEvent.layout
        setShortPanel(height > 0 && height < 180)
      } : undefined}>
      {/* The screen header sits outside the keyboard view's coordinate system. */}
      {avoidKeyboard && <View collapsable={false} onLayout={({ currentTarget }) => {
        currentTarget.measureInWindow((_x, y) => setHeaderOffset(y))
      }} />}
      {!compact && <ScrollView horizontal style={{ flexGrow: 0 }} keyboardShouldPersistTaps="always" contentContainerStyle={{ gap: 6, padding: 6, alignItems: 'center' }}>
        {controls}
      </ScrollView>}
      {failed && <Text style={{ color: colors.muted }}>{t('terminal.unavailable')}</Text>}
      {gap && <Text style={{ color: colors.muted }}>{t('flow.gap')}</Text>}
      {needle !== null && <View style={{ flexDirection: 'row', alignItems: 'center', gap: 3 }}>
        <TextInput autoFocus autoCorrect={false} autoCapitalize="none" style={{ flex: 1, color: colors.fg, padding: 5 }}
          placeholder={t('flow.search')} value={needle} maxLength={256} onChangeText={text => { setNeedle(text); setMatches(''); deliver({ type: 'search' }) }}
          onSubmitEditing={() => deliver({ type: 'search', text: needle, exact })} />
        <Text style={{ color: colors.fg }}>{matches}</Text>
        <Button size="sm" label="Aa" variant={exact ? 'primary' : undefined} onPress={() => { setExact(!exact); setMatches(''); deliver({ type: 'search' }) }} />
        {[true, false].map(previous => <Button key={String(previous)} size="sm" label={previous ? '↑' : '↓'} onPress={() => deliver({ type: 'search', text: needle, exact, previous })} />)}
        <Button size="sm" label={t('flow.latest')} onPress={() => { deliver({ type: 'search', latest: true }); setNeedle(null) }} />
      </View>}
      <WebView ref={page} source={terminalPage} originWhitelist={['*']} scrollEnabled={false}
        allowFileAccess={false} keyboardDisplayRequiresUserAction={false}
        onShouldStartLoadWithRequest={({ url }) => url === 'about:blank' || url.startsWith('data:text/html')}
        onContentProcessDidTerminate={() => page.current?.reload()}
        onError={() => setRenderer('failed')}
        onRenderProcessGone={() => setRenderer('failed')}
        onLoadStart={() => { setRenderer('loading'); after.current = 0 }}
        onMessage={({ nativeEvent }) => {
          let msg: Record<string, unknown>
          try { msg = JSON.parse(nativeEvent.data) } catch { return }
          if (msg.type === 'matches' && typeof msg.data === 'string') { setMatches(msg.data); return }
          if (msg.type === 'ready') { setRenderer('ready'); return }
          if (msg.type === 'focused') {
            if (active && focused && !editor && grant.current && msg.lease === grant.current) showTerminalKeyboard()
            return
          }
          if (msg.type === 'copy' && typeof msg.data === 'string') {
            setEditor({ text: msg.data })
            return
          }
          if (msg.type === 'compose' && grant.current && msg.lease === grant.current && typeof msg.data === 'string') {
            deliver({ type: 'blur' })
            setEditor({ text: msg.data, lease: grant.current })
            return
          }
          const action = pageAction(msg, grant.current)
          if (action) send(action)
        }} />
      {owns && <View style={{ flexDirection: 'row', alignItems: 'center', paddingRight: 5 + keyInset, gap: 4 }}>
        <ScrollView horizontal style={{ flex: 1 }} keyboardShouldPersistTaps="always" contentContainerStyle={{ gap: 4, paddingHorizontal: 5, paddingVertical: compact ? 1 : 5 }}>
          <Button size="sm" label={t('terminal.keyboard')} onPress={() => {
            if (!lease || lease !== grant.current) return
            // HarmonyOS can dismiss the IME without clearing the focused textarea.
            if (harmony && !Keyboard.isVisible()) deliver({ type: 'blur' })
            page.current?.requestFocus()
            deliver({ type: 'focus', lease, notify: harmony || Platform.OS === 'android' })
          }} />
          <Button size="sm" label={t('terminal.compose')} onPress={() => {
            if (!lease || lease !== grant.current) return
            deliver({ type: 'blur' })
            setEditor({ text: '', lease })
          }} />
          {keys.map(([label, data]) => <Button size="sm" key={label} label={label} onPress={() => pressKey(data)} />)}
          {compact && controls}
        </ScrollView>
        <Button size="sm" label="Enter" style={{ minWidth: 56, flexShrink: 0 }} onPress={() => pressKey('\r')} />
      </View>}
      {changesOpen && <DirectChanges key={session.id} source="terminal-sessions" id={session.id} onClose={() => setChangesOpen(false)} />}
      {editor && <TerminalText initial={editor.text} onDismiss={() => setEditor(undefined)}
        onPaste={editor.lease ? (text) => {
          const frame = terminalPaste(text, editor.lease ?? 0, grant.current)
          if (frame) deliver(frame)
          setEditor(undefined)
        } : undefined} />}
    </KeyboardAvoidingView>
  )
}
