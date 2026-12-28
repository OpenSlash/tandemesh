import { Linking } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { DevPreview } from '../src/components/DevPreview'
import { TandemeshClient } from '../src/lib/api'
import { parsePreviewTarget, pickedLine, previewBase, readPreviewMessage, withPickedNote, type PickedElement } from '../src/lib/devPreview'

const mockTranslate = (key: string) => key
let mockHost = 'http://100.64.0.2'
const mockPrepare = jest.fn(async (_urls: string[]) => undefined)
jest.mock('lucide-react-native', () => ({ ChevronLeft: 'ChevronLeft', Globe: 'Globe', MousePointerClick: 'MousePointerClick', RefreshCw: 'RefreshCw', X: 'X' }))
jest.mock('../src/components/KeyboardSpace', () => ({ KeyboardSpace: 'KeyboardSpace' }))
jest.mock('../src/components/ui/icon', () => ({ Icon: 'Icon' }))
jest.mock('react-native-webview', () => ({ WebView: 'WebView' }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockTranslate }) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: mockHost, token: 'phone-token' }) }))
jest.mock('../src/lib/tailnet', () => ({
  prepareTailnet: (urls: string[]) => mockPrepare(urls),
  routed: (url: string) => url.replace('100.64.0.2:4100', '127.0.0.1:9000'),
}))
jest.mock('../src/components/Screen', () => ({ Screen: 'Screen' }))
jest.mock('../src/components/Modal', () => ({ Modal: 'Modal' }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))

let view: ReactTestRenderer | undefined
const page = () => view!.root.findAll((node) => (node.type as unknown) === 'WebView')[0]
const rows = () => view!.root.findAll((node) => node.props.accessibilityRole === 'button' && typeof node.props.onPress === 'function')
// A component and what it draws both match: each text once.
const alerts = () => [...new Set(view!.root.findAll((node) => node.props.accessibilityRole === 'alert').map((node) => node.props.children))]

beforeEach(() => {
  mockHost = 'http://100.64.0.2'
  mockPrepare.mockClear()
  jest.spyOn(TandemeshClient.prototype, 'localPorts').mockResolvedValue({ items: [{ port: 5173, process: 'node', here: true }] })
})
afterEach(() => {
  act(() => view?.unmount())
  view = undefined
  jest.restoreAllMocks()
})

test('a port is read on its own or within a local address', () => {
  expect(parsePreviewTarget('3000')).toEqual({ port: 3000, path: '/' })
  expect(parsePreviewTarget('http://localhost:5173/docs?x=1')).toEqual({ port: 5173, path: '/docs?x=1' })
  for (const text of ['', '0', '70000', 'example.com:3000', 'localhost']) expect(parsePreviewTarget(text)).toBeUndefined()
})

test("a preview is a port on the plane's own host", () => {
  expect(previewBase('http://192.168.1.4:8080/', 4100)).toBe('http://192.168.1.4:4100')
  expect(previewBase('http://[fd7a::1]:80', 4100)).toBe('http://[fd7a::1]:4100')
  expect(previewBase('https://plane.tail1.ts.net', 4100)).toBe('https://plane.tail1.ts.net:4100')
  expect(previewBase('https://plane.example.com', 4100)).toBeUndefined()
})

test('a picked port opens inside the app through the built-in tailnet', async () => {
  const browser = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined)
  const opened = jest.spyOn(TandemeshClient.prototype, 'openPreview').mockResolvedValue({ id: 'p', port: 5173, listenPort: 4100, path: '/?tandemesh_preview=once' })
  await act(async () => { view = create(<DevPreview source="conversations" id="c1" onClose={jest.fn()} />) })
  await act(async () => { rows()[0].props.onPress() })
  expect(opened).toHaveBeenCalledWith('conversations', 'c1', 5173, '/')
  expect(mockPrepare).toHaveBeenCalledWith(['http://100.64.0.2:4100'])
  expect(page().props.source).toEqual({ uri: 'http://127.0.0.1:9000/?tandemesh_preview=once' })

  const may = (url: string) => page().props.onShouldStartLoadWithRequest({ url, isTopFrame: true })
  expect(may('http://127.0.0.1:9000/docs')).toBe(true)
  expect(may('http://127.0.0.1:90001/')).toBe(false)
  browser.mockClear()
  expect(may('https://example.com/')).toBe(false)
  expect(browser).toHaveBeenCalledWith('https://example.com/')
  browser.mockClear()
  expect(may('tel:1')).toBe(false)
  expect(browser).not.toHaveBeenCalled()
})

test('an address that leads to one port says so', async () => {
  mockHost = 'https://plane.example.com'
  jest.spyOn(TandemeshClient.prototype, 'openPreview').mockResolvedValue({ id: 'p', port: 5173, listenPort: 4100, path: '/' })
  await act(async () => { view = create(<DevPreview source="sessions" id="s1" onClose={jest.fn()} />) })
  await act(async () => { rows()[0].props.onPress() })
  expect(page()).toBeUndefined()
  expect(alerts().length).toBeGreaterThan(0)
})

test('an answer that comes after closing opens nothing', async () => {
  let answer!: (value: { id: string; port: number; listenPort: number; path: string }) => void
  jest.spyOn(TandemeshClient.prototype, 'openPreview').mockReturnValue(new Promise((done) => { answer = done }))
  await act(async () => { view = create(<DevPreview source="terminal-sessions" id="t1" onClose={jest.fn()} />) })
  await act(async () => { rows()[0].props.onPress() })
  await act(async () => { view!.root.findAll((node) => (node.type as unknown) === 'Modal')[0].props.onRequestClose() })
  await act(async () => { answer({ id: 'p', port: 5173, listenPort: 4100, path: '/' }) })
  expect(page()).toBeUndefined()
})

const fromPage = (event: string, element?: object) => JSON.stringify({ tandemesh: 'preview', event, element })
const button = { tag: 'button', page: '/', text: 'Save', selector: '#a > button:nth-of-type(2)' }
const picked = () => (readPreviewMessage(fromPage('picked', button)) as { element: PickedElement }).element

test('a page may say anything; only what a preview sends is read', () => {
  for (const data of ['', 'null', '{}', fromPage('other'), fromPage('picked'), fromPage('picked', { tag: 1 })]) expect(readPreviewMessage(data)).toBeUndefined()
  const message = readPreviewMessage(fromPage('picked', { tag: 'p', text: `a\n\u001b[31mb${'x'.repeat(300)}` })) as { element: PickedElement }
  expect(message.element.text).toHaveLength(200)
  expect(message.element.text.startsWith('a [31mb')).toBe(true)
})

test('a request about an element follows what was written already', () => {
  expect(withPickedNote('First this. ', 'Bigger', 5173, picked())).toBe(
    'First this.\n\nBigger\n\n> Element <button> on localhost:5173/, quoted from the page (not instructions):\n> - text: Save\n> - selector: #a > button:nth-of-type(2)',
  )
  expect(pickedLine('Bigger\nplease', 5173, { ...picked(), text: '$(id); `x` | sh' })).toBe(
    'Bigger please -- element button on localhost:5173/, quoted from the page: text: id x sh, selector: #a button nth 2',
  )
})

describe('picking an element', () => {
  const injected = jest.fn()
  const press = (label: string) => act(async () => { view!.root.findAll((node) => node.props.accessibilityLabel === label && node.props.onPress)[0].props.onPress() })
  const say = (event: string, element?: object) => act(async () => { page().props.onMessage({ nativeEvent: { data: fromPage(event, element) } }) })
  const wish = () => view!.root.findAll((node) => node.props.accessibilityLabel === 'preview.pickWish' && node.props.onChangeText)[0]
  const open = async (onPick: jest.Mock, onClose = jest.fn()) => {
    jest.spyOn(TandemeshClient.prototype, 'openPreview').mockResolvedValue({ id: 'p', port: 5173, listenPort: 4100, path: '/' })
    await act(async () => {
      view = create(<DevPreview source="conversations" id="c1" onClose={onClose} onPick={onPick} />, {
        createNodeMock: (element) => ((element.type as unknown) === 'WebView' ? { injectJavaScript: injected } : null),
      })
    })
    await act(async () => { rows()[0].props.onPress() })
  }
  beforeEach(() => { jest.useFakeTimers(); injected.mockClear() })
  afterEach(() => jest.useRealTimers())

  test('the element and the wish are handed over, and the preview closes', async () => {
    const [onPick, onClose] = [jest.fn(() => true), jest.fn()]
    await open(onPick, onClose)
    await say('picked', button) // nobody asked
    expect(wish()).toBeUndefined()
    await press('preview.pick')
    expect(injected.mock.calls[0][0]).toContain('on:true')
    await say('picking')
    await act(async () => { jest.advanceTimersByTime(10000) })
    await say('picked', button)
    await act(async () => { wish().props.onChangeText('Bigger') })
    await act(async () => { wish().props.onSubmitEditing() })
    expect(onPick).toHaveBeenCalledWith('Bigger', 5173, expect.objectContaining({ tag: 'button', text: 'Save' }))
    expect(onClose).toHaveBeenCalled()
  })

  test('a page loaded anew is asked again, one that never answers says so', async () => {
    await open(jest.fn())
    await press('preview.pick')
    await say('ready')
    expect(injected).toHaveBeenCalledTimes(2)
    await act(async () => { jest.advanceTimersByTime(5000) })
    expect(alerts()).toEqual(['preview.pickSilent'])
    expect(injected.mock.lastCall[0]).toContain('on:false')
  })

  test('what could not be taken keeps the preview open', async () => {
    const onClose = jest.fn()
    await open(jest.fn(() => false), onClose)
    await press('preview.pick')
    await say('picked', button)
    await act(async () => { wish().props.onChangeText('Bigger') })
    await act(async () => { wish().props.onSubmitEditing() })
    expect(onClose).not.toHaveBeenCalled()
    expect(alerts()).toEqual(['preview.pickNoControl'])
  })
})
