import { parse } from 'acorn'
import { canOpenTerminal, pageAction, pasteIssue, supportsTerminalView, terminalPaste, terminalURL, withModifier } from '../src/lib/terminal'
import { terminalPage } from '../src/lib/terminalDocument'

test('only show Harmony terminals with a compatible native host', () => {
  expect(supportsTerminalView('harmony')).toBe(false)
  expect(supportsTerminalView('harmony', '19')).toBe(false)
  expect(supportsTerminalView('harmony', '20')).toBe(true)
  expect(supportsTerminalView('harmony', '24')).toBe(true)
  expect(supportsTerminalView('android')).toBe(true)
  expect(supportsTerminalView('ios')).toBe(true)
})

test('terminal hosts are independent of chat runtime readiness', () => {
  const host = { id: 'one', name: 'dev', status: 'online' }
  expect(canOpenTerminal(host)).toBe(true)
  expect(canOpenTerminal({ ...host, labels: ['terminal=off'] })).toBe(false)
  expect(canOpenTerminal({ ...host, status: 'offline' })).toBe(false)
})

test('watch a PTY without stealing control and resume after last output', () => {
  expect(terminalURL('https://plane/', 'a/b', 77, false)).toBe('wss://plane/api/v1/terminal-sessions/a%2Fb/ws?mode=watch&after=77')
  expect(terminalURL('http://dev', 'a', 0, true)).toContain('ws://dev/api/v1/terminal-sessions/a/ws?mode=auto')
})

test('drop stale keyboard and geometry updates, never forward a page takeover', () => {
  for (const action of [{ type: 'input', data: 'a', lease: 1 }, { type: 'resize', cols: 50, rows: 22, lease: 1 }]) {
    expect(pageAction(action, 0)).toBeNull()
    expect(pageAction(action, 2)).toBeNull()
    expect(pageAction(action, 1)).toEqual(action)
  }
  expect(pageAction({ type: 'takeover', lease: 1 }, 1)).toBeNull()
})

test('terminal rendering assets ship inside the app', () => {
  expect(terminalPage.html.length).toBeGreaterThan(150000)
  expect(terminalPage.html).not.toContain('__XTERM_JS__')
  expect(terminalPage.html).not.toContain('<script src=')
})

test('paste preserves composed text without adding Enter, only under the same grant', () => {
  const text = '中文🦀\r\n\tsecond line'
  expect(terminalPaste(text, 5, 5)).toEqual({ type: 'paste', data: '中文🦀\n\tsecond line', lease: 5 })
  expect(terminalPaste(text, 5, 6)).toBeNull()
  expect(terminalPaste(text, 0, 0)).toBeNull()
})

test('reject control sequences and overlong pastes rather than sending partial commands', () => {
  expect(pasteIssue('a'.repeat(32769))).toBe('terminal.tooLong')
  for (const text of ['a\x1b[201~', '\x03', '\x00', '\u009b']) {
    expect(pasteIssue(text)).toBe('terminal.controlChars')
    expect(terminalPaste(text, 5, 5)).toBeNull()
  }
})

test('all offline scripts parse in an ES2019 WebView, including the browser bundles', () => {
  const scripts = Array.from(terminalPage.html.matchAll(/<script>([\s\S]*?)<\/script>/g), (match) => match[1])
  expect(scripts.length).toBeGreaterThanOrEqual(3)
  for (const script of scripts) parse(script, { ecmaVersion: 2019 })
})

test('a change of control drops the focus a viewer left on the read-only input', () => {
  const script = Array.from(terminalPage.html.matchAll(/<script>([\s\S]*?)<\/script>/g), (match) => match[1]).pop()!
  const calls: string[] = []
  const term = {
    options: { disableStdin: true }, loadAddon() {}, onResize() {}, onData() {}, open() {},
    focus: () => calls.push('focus'),
    blur: () => calls.push(`blur, read-only: ${term.options.disableStdin}`),
  }
  const page: { ReactNativeWebView: object; receive?: (frame: object) => void } = { ReactNativeWebView: { postMessage() {} } }
  // eslint-disable-next-line no-new-func
  new Function('window', 'document', 'Terminal', 'FitAddon', 'SearchAddon', 'ResizeObserver', script)(
    page, { getElementById() {}, addEventListener() {} }, function Terminal() { return term },
    { FitAddon: class { fit() {} } }, { SearchAddon: class { onDidChangeResults() {} } }, class { observe() {} },
  )
  page.receive!({ type: 'control', lease: 3 })
  page.receive!({ type: 'focus', lease: 3 })
  expect(calls).toEqual(['blur, read-only: false', 'focus'])
})

test('a latched modifier changes only the next typed character', () => {
  expect(withModifier('c', 'ctrl')).toBe('\x03')
  expect(withModifier('C', 'ctrl')).toBe('\x03')
  expect(withModifier('[', 'ctrl')).toBe('\x1b')
  expect(withModifier(' ', 'ctrl')).toBe('\x00')
  expect(withModifier('1', 'ctrl')).toBe('1')
  expect(withModifier('ab', 'ctrl')).toBe('ab')
  expect(withModifier('b', 'alt')).toBe('\x1bb')
  expect(withModifier('x', null)).toBe('x')
})
