import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { Text } from 'react-native'
import { RunTimeline } from '../src/components/RunTimeline'
import type { TimelineRow } from '../src/lib/api'

const say = (key: string, params?: Record<string, string | number>) => (params ? `${key} ${JSON.stringify(params)}` : key)
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: say }), formatTime: () => '10:00' }))
jest.mock('../src/lib/theme', () => ({ tint: jest.fn(), useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Markdown', () => ({ Markdown: 'Markdown' }))
jest.mock('../src/components/TaskSource', () => ({ useSourceName: () => (id?: string) => (id === 'github' ? 'GitHub' : id ?? '') }))
jest.mock('../src/components/Status', () => ({ useStatusLabel: () => (status: string) => `status:${status}` }))
jest.mock('lucide-react-native', () => ({ ChevronDown: 'ChevronDown', ChevronRight: 'ChevronRight', Check: 'Check', ShieldQuestion: 'ShieldQuestion', SquareTerminal: 'SquareTerminal', X: 'X' }))

const ts = '2026-12-29T10:00:00Z'

function render(rows: TimelineRow[]) {
  let tree!: ReactTestRenderer
  act(() => {
    tree = create(<RunTimeline rows={rows} machineName={(id) => (id === 'mach_1' ? 'mac-mini' : id)} />)
  })
  return tree
}

const text = (tree: ReactTestRenderer) =>
  tree.root.findAllByType(Text).map((node) => [node.props.children].flat(3).filter((c) => typeof c === 'string').join('')).join('\n')

test('a run with no rows says it waits', () => {
  expect(text(render([]))).toContain('run.waitingEvents')
})

test('steps fold into one line and open on a tap', () => {
  const tree = render([
    { kind: 'steps', seq: 1, ts, steps: [
      { seq: 1, kind: 'tool', text: 'bash go test', status: 'failed', output: 'FAIL a' },
      { seq: 2, kind: 'thought', text: 'look again' },
    ] },
  ])
  expect(text(tree)).toContain('run.steps {"count":1} · run.stepsFailed {"count":1}')
  expect(text(tree)).not.toContain('look again')
  act(() => tree.root.findAll((node) => node.props.accessibilityRole === 'button' && typeof node.props.onPress === 'function')[0].props.onPress())
  expect(text(tree)).toContain('look again')
})

test('events are worded, with names and failures', () => {
  const tree = render([
    { kind: 'event', seq: 1, ts, event: { type: 'run.leased', payload: { machine: 'mach_1' } } },
    { kind: 'event', seq: 2, ts, event: { type: 'writeback.failed', bad: true, payload: { provider: 'github', error: 'forbidden' } } },
    { kind: 'event', seq: 3, ts, event: { type: 'run.finished', payload: { status: 'succeeded' } } },
  ])
  const all = text(tree)
  expect(all).toContain('run.evLeased {"machine":"mac-mini"}')
  expect(all).toContain('run.ev.writeback.failed {"provider":"GitHub"} (forbidden)')
  expect(all).toContain('run.evFinished {"status":"status:succeeded"}')
  const failed = tree.root.findAllByType(Text).find((node) => String(node.props.children).includes('writeback.failed'))
  expect(failed?.props.className).toContain('text-err')
})

test('a told message says whether the agent has it', () => {
  const all = text(render([{ kind: 'told', seq: 1, ts, text: 'use main', state: 'missed.late' }]))
  expect(all).toContain('use main')
  expect(all).toContain('run.told.missed.late')
})
