import { useEffect, useRef, useState } from 'react'
import { Alert, AppState, Keyboard, Platform, ScrollView, TextInput, View } from 'react-native'
import {
  ArrowDownToLine, ArrowRightToLine, ChevronDown, ChevronUp, CornerDownLeft, Keyboard as KeyboardIcon, KeyboardOff, Option, SquarePen, X,
  type LucideIcon,
} from 'lucide-react-native'
import { WebView } from 'react-native-webview'
import { Icon } from './ui/icon'
import type { TerminalSession } from '../lib/api'
import { useTerminalAwake } from '../lib/KeepAwake'
import { showTerminalKeyboard } from '../lib/device'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { routed } from '../lib/tailnet'
import { keys, pageAction, terminalEnded, terminalPaste, terminalURL, withModifier, type Modifier } from '../lib/terminal'
import { terminalPage } from '../lib/terminalDocument'
import { MIN_CONTRAST, TERMINAL_THEMES } from '../lib/terminalTheme'
import { useTheme } from '../lib/theme'
import { KeyboardSpace } from './KeyboardSpace'
import { field } from './ui/input'
import { TerminalText } from './TerminalText'
import { DevPreview } from './DevPreview'
import { pickedLine } from '../lib/devPreview'
import { DirectChanges } from './DirectChanges'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { usePageHeader, type PageMenuItem, type PagePrimary } from '../lib/PageHeader'
import { terminalSummary } from '../lib/terminalList'
import { PageHeaderActions, PageMenu } from './PageHeaderActions'
import { terminalStateLabels, terminalTone } from './TerminalRow'
import { ArrowPad, KeyGroup, ToolButton, type Arrow } from './TerminalKeys'
import { cn } from '../lib/utils'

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
  const [previewOpen, setPreviewOpen] = useState(false)
  const { colors, isDark } = useTheme()
  // Whether the system keyboard is up, so its button can bring it up or put it away.
  const [keyboardShown, setKeyboardShown] = useState(() => Keyboard.isVisible())
  useEffect(() => {
    const show = Keyboard.addListener('keyboardDidShow', () => setKeyboardShown(true))
    const hide = Keyboard.addListener('keyboardDidHide', () => setKeyboardShown(false))
    return () => {
      show.remove()
      hide.remove()
    }
  }, [])
  const harmony = (Platform.OS as string) === 'harmony'
  const [shortPanel, setShortPanel] = useState(false)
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
  // Ctrl or Alt waiting for the next typed character, as on a hardware keyboard.
  const [modifier, setModifier] = useState<Modifier | null>(null)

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

  // The page follows the app's light or dark palette, as the desktop terminal does.
  useEffect(() => {
    if (!ready) return
    const scheme = isDark ? 'dark' : 'light'
    deliver({ type: 'theme', theme: TERMINAL_THEMES[scheme], contrast: MIN_CONTRAST[scheme] })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, isDark])

  const awake = useTerminalAwake(Boolean(active && focused && ready && !routePending && lease && !terminalEnded(session)))

  const isEnded = terminalEnded(session)
  const toggleControl = () => send(owns ? { type: 'release', lease } : { type: 'takeover' })
  const primary: PagePrimary | undefined = isEnded ? { kind: 'reopen', label: t('flow.new') }
    : failed ? { kind: 'reconnect', label: t('terminal.reconnect') }
    : lease === null ? undefined
    : owns ? { kind: 'release', label: t('terminal.release') } : { kind: 'take', label: t('terminal.take') }
  // What the terminal does less often than typing. Preview and changes lead, as in every session's menu.
  const menu: PageMenuItem[] = [
    { key: 'preview', label: t('preview.title'), symbol: 'globe', icon: 'preview' },
    { key: 'changes', label: t('directGit.title'), symbol: 'arrow.triangle.branch', icon: 'changes' },
    { key: 'search', label: t('flow.search'), symbol: 'magnifyingglass', icon: 'search', disabled: !ready },
    { key: 'copy', label: t('terminal.copy'), symbol: 'doc.on.doc', icon: 'copy', disabled: !ready },
    { key: 'zoomIn', label: t('terminal.zoomIn'), symbol: 'textformat.size.larger', icon: 'zoomIn', keepOpen: true },
    { key: 'zoomOut', label: t('terminal.zoomOut'), symbol: 'textformat.size.smaller', icon: 'zoomOut', keepOpen: true },
    ...(owns && awake.toggle ? [{ key: 'awake', label: t('terminal.awakeOn'), symbol: 'cup.and.saucer', icon: 'awake' as const, checked: awake.enabled }] : []),
    ...(sidebar ? [{ key: 'sidebar', label: t(sidebar.open ? 'terminal.hideSidebar' : 'terminal.showSidebar'), symbol: 'sidebar.left', icon: 'sidebar' as const }] : []),
    ...(owns ? [{ key: 'close', label: t('terminal.close'), symbol: 'power', icon: 'close' as const, destructive: true }] : []),
  ]
  const pick = (key: string) => {
    if (key === 'zoomIn' || key === 'zoomOut') {
      deliver({ type: 'zoom', delta: key === 'zoomIn' ? 1 : -1 })
      return
    }
    if (key === 'search') {
      deliver({ type: 'blur' })
      deliver({ type: 'search' })
      setMatches('')
      setNeedle(needle === null ? '' : null)
    } else if (key === 'copy') deliver({ type: 'copy' })
    else if (key === 'changes') {
      deliver({ type: 'blur' })
      setChangesOpen(true)
    } else if (key === 'preview') {
      deliver({ type: 'blur' })
      setPreviewOpen(true)
    } else if (key === 'awake') awake.toggle?.()
    else if (key === 'sidebar') sidebar?.toggle()
    else if (key === 'close') {
      Alert.alert(t('terminal.confirmClose'), undefined, [
        { text: t('common.cancel'), style: 'cancel' },
        { text: t('terminal.close'), style: 'destructive', onPress: () => { if (grant.current === lease) onClose() } },
      ])
    }
  }
  const { title, state } = terminalSummary(session)
  const folder = session.cwd?.split(/[\\/]/).filter(Boolean).pop()
  const { header, inHeader, menuOpen, closeMenu } = usePageHeader({
    title: title || t('terminal.shell'),
    status: { tone: terminalTone(state), text: [t(terminalStateLabels[state]), folder || t('live.defaultFolder')].join(' · ') },
    primary,
    connecting: !isEnded && !failed && lease === null,
    menuLabel: t('terminal.more'),
    menu,
  }, {
    pick,
    primary: () => {
      if (primary?.kind === 'reopen') onReopen()
      else if (primary?.kind === 'reconnect') setAttempt((v) => v + 1)
      else toggleControl()
    },
    menu: () => deliver({ type: 'blur' }),
  })

  if (renderer === 'failed') {
    return (
      <View className="flex-1 p-3.5 gap-2.5">
        {onList && <Button onPress={onList}><Text>{t('terminal.list')}</Text></Button>}
        <Text className="text-err">{t('terminal.rendererFailed')}</Text>
        <Button
          variant="primary"
          onPress={() => {
          auto.current = false
          after.current = 0
          setRenderer('loading')
        }}
        >
          <Text>{t('common.retry')}</Text>
        </Button>
      </View>
    )
  }

  const pressKey = (data: string) => {
    if (lease && lease === grant.current) send({ type: 'input', lease, data })
  }
  const icon = (as: LucideIcon, active = false) => <Icon as={as} size={18} strokeWidth={1.8} className={active ? 'text-bg' : 'text-fg-soft'} />
  const arrow = (direction: Arrow) => pressKey({ up: '\x1b[A', down: '\x1b[B', right: '\x1b[C', left: '\x1b[D' }[direction])
  const latch = (next: Modifier) => setModifier((current) => current === next ? null : next)
  return (
    <KeyboardSpace className="flex-1"
      onLayout={Platform.OS === 'android' ? ({ nativeEvent }) => {
        // Android resizes the whole panel for the IME. Two bars cost 86 dp;
        // keep room for at least six default-size rows before splitting them.
        const { height } = nativeEvent.layout
        setShortPanel(height > 0 && height < 180)
      } : undefined}>
      {!inHeader && <View className="flex-row justify-end px-2 py-1"><PageHeaderActions header={header} /></View>}
      {gap && <Text className="px-3 py-1 text-muted text-sm">{t('flow.gap')}</Text>}
      {needle !== null && <View className="flex-row items-center px-1.5 py-1 gap-0.5 border-b-hairline border-b-line">
        <TextInput autoFocus autoCorrect={false} autoCapitalize="none" className={cn(field, 'min-h-9 flex-1 py-1.5 text-base text-fg')} placeholderTextColor={colors.muted}
          placeholder={t('flow.search')} value={needle} maxLength={256} onChangeText={text => { setNeedle(text); setMatches(''); deliver({ type: 'search' }) }}
          onSubmitEditing={() => deliver({ type: 'search', text: needle, exact })} />
        {matches ? <Text className="shrink text-muted text-sm">{matches}</Text> : null}
        <ToolButton label="Aa" text="Aa" active={exact} onPress={() => { setExact(!exact); setMatches(''); deliver({ type: 'search' }) }} />
        {[true, false].map(previous => <ToolButton key={String(previous)} label={previous ? '↑' : '↓'} icon={icon(previous ? ChevronUp : ChevronDown)}
          onPress={() => deliver({ type: 'search', text: needle, exact, previous })} />)}
        <ToolButton label={t('flow.latest')} icon={icon(ArrowDownToLine)} onPress={() => { deliver({ type: 'search', latest: true }); setNeedle(null) }} />
        <ToolButton label={t('common.cancel')} icon={icon(X)} onPress={() => { deliver({ type: 'search' }); setNeedle(null) }} />
      </View>}
      <WebView ref={page} source={terminalPage} originWhitelist={['*']} scrollEnabled={false} style={{ backgroundColor: colors.panel }}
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
          if (action?.type === 'input' && modifier) {
            send({ ...action, data: withModifier(action.data as string, modifier) })
            setModifier(null)
          } else if (action) send(action)
        }} />
      {menuOpen && <PageMenu header={header} onClose={closeMenu} />}
      {owns && <View className={cn(
        'flex-row items-center gap-1.5 pl-1.5 border-t-hairline border-t-line',
        compact ? 'py-0.5' : 'py-1.5',
      )} style={{ paddingRight: 6 + keyInset }}>
          {/* The keys used most, scrolled sideways; the arrows and Enter stay put on the right. */}
          <ScrollView horizontal showsHorizontalScrollIndicator={false} keyboardShouldPersistTaps="always" className="flex-1"
            contentContainerClassName="items-center gap-1.5">
            <KeyGroup>
              <ToolButton label="Esc" text="esc" onPress={() => pressKey('\x1b')} />
              <ToolButton label="Tab" icon={icon(ArrowRightToLine)} onPress={() => pressKey('\t')} />
              {/* Latched for the next typed character, as on a hardware keyboard. */}
              <ToolButton label="Ctrl" icon={icon(ChevronUp, modifier === 'ctrl')} active={modifier === 'ctrl'}
                onPress={() => latch('ctrl')} />
              <ToolButton label="Alt" icon={icon(Option, modifier === 'alt')} active={modifier === 'alt'}
                onPress={() => latch('alt')} />
              <ToolButton label={t('terminal.compose')} icon={icon(SquarePen)} onPress={() => {
                if (!lease || lease !== grant.current) return
                deliver({ type: 'blur' })
                setEditor({ text: '', lease })
              }} />
            </KeyGroup>
            <KeyGroup>
              {keys.filter(([label]) => label.startsWith('^')).map(([label, data]) => (
                <ToolButton key={label} label={label} text={label} onPress={() => pressKey(data)} />
              ))}
            </KeyGroup>
          </ScrollView>
          <KeyGroup>
            <ArrowPad label={t('terminal.arrows')} onArrow={arrow} />
            <ToolButton label="Enter" icon={icon(CornerDownLeft)} onPress={() => pressKey('\r')} />
            <ToolButton label={t(keyboardShown ? 'terminal.hideKeyboard' : 'terminal.keyboard')}
              icon={icon(keyboardShown ? KeyboardOff : KeyboardIcon)} onPress={() => {
              if (keyboardShown) {
                deliver({ type: 'blur' })
                Keyboard.dismiss()
                return
              }
              if (!lease || lease !== grant.current) return
              // HarmonyOS can dismiss the IME without clearing the focused textarea.
              if (harmony && !Keyboard.isVisible()) deliver({ type: 'blur' })
              page.current?.requestFocus()
              deliver({ type: 'focus', lease, notify: harmony || Platform.OS === 'android' })
            }} />
          </KeyGroup>
      </View>}
      {previewOpen && <DevPreview key={`preview-${session.id}`} source="terminal-sessions" id={session.id} onClose={() => setPreviewOpen(false)}
        onPick={(wish, port, element) => {
          const frame = owns ? terminalPaste(pickedLine(wish, port, element), lease ?? 0, grant.current) : null
          if (frame) deliver(frame)
          return !!frame
        }} />}
      {changesOpen && <DirectChanges key={session.id} source="terminal-sessions" id={session.id} onClose={() => setChangesOpen(false)} />}
      {editor && <TerminalText initial={editor.text} onDismiss={() => setEditor(undefined)}
        onPaste={editor.lease ? (text) => {
          const frame = terminalPaste(text, editor.lease ?? 0, grant.current)
          if (frame) deliver(frame)
          setEditor(undefined)
        } : undefined} />}
    </KeyboardSpace>
  )
}
