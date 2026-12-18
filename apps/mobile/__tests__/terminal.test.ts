import { canOpenTerminal, pageAction, terminalURL } from '../src/lib/terminal'
import { terminalPage } from '../src/lib/terminalDocument'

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
