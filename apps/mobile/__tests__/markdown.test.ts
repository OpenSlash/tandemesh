import { parseBlocks } from '../src/components/Markdown'

describe('parseBlocks', () => {
  it('splits a reply into the blocks agents use', () => {
    const blocks = parseBlocks(
      ['# Plan', '', 'Some **bold** text', 'on two lines', '', '- one', '- two', '', '1. first', '2. second', '', '> quoted', '', '---', '', '```ts', 'const a = 1', '```'].join('\n'),
    )
    expect(blocks.map((block) => block.kind)).toEqual(['heading', 'paragraph', 'list', 'list', 'quote', 'rule', 'code'])
    expect(blocks[1]).toEqual({ kind: 'paragraph', text: 'Some **bold** text\non two lines' })
    expect(blocks[2]).toEqual({ kind: 'list', ordered: false, items: ['one', 'two'] })
    expect(blocks[3]).toEqual({ kind: 'list', ordered: true, items: ['first', 'second'] })
    expect(blocks[6]).toEqual({ kind: 'code', text: 'const a = 1' })
  })

  it('renders an unclosed fence, as a streaming reply has, as code to the end', () => {
    expect(parseBlocks('Here:\n```\nline 1\nline 2')).toEqual([
      { kind: 'paragraph', text: 'Here:' },
      { kind: 'code', text: 'line 1\nline 2' },
    ])
  })

  it('reads a table without its separator row', () => {
    expect(parseBlocks('| a | b |\n|---|---|\n| 1 | 2 |')).toEqual([{ kind: 'table', rows: [['a', 'b'], ['1', '2']] }])
  })
})
