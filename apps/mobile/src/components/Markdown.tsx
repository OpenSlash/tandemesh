import { memo, useMemo, type ReactNode } from 'react'
import { Linking, ScrollView, Text, View } from 'react-native'
import { cn } from '../lib/utils'

type Block =
  | { kind: 'code'; text: string }
  | { kind: 'heading'; level: number; text: string }
  | { kind: 'quote'; text: string }
  | { kind: 'list'; ordered: boolean; items: string[] }
  | { kind: 'rule' }
  | { kind: 'table'; rows: string[][] }
  | { kind: 'paragraph'; text: string }

const LIST_ITEM = /^\s*(?:[-*+]|(\d+)[.)])\s+(.*)$/

/**
 * Splits agent replies into the blocks they use: fenced code, headings,
 * quotes, lists, rules, tables and paragraphs. It is deliberately small: the
 * replies are chat, not documents, and an unclosed fence (a reply still
 * streaming) renders as code up to the end.
 */
export function parseBlocks(source: string): Block[] {
  const lines = source.replace(/\r\n?/g, '\n').split('\n')
  const blocks: Block[] = []
  let paragraph: string[] = []
  const flush = () => {
    if (paragraph.length) blocks.push({ kind: 'paragraph', text: paragraph.join('\n') })
    paragraph = []
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const fence = line.match(/^\s*(```|~~~)/)
    if (fence) {
      flush()
      const body: string[] = []
      for (i++; i < lines.length && !lines[i].trim().startsWith(fence[1]); i++) body.push(lines[i])
      blocks.push({ kind: 'code', text: body.join('\n') })
      continue
    }
    if (!line.trim()) {
      flush()
      continue
    }
    const heading = line.match(/^(#{1,6})\s+(.*?)\s*#*\s*$/)
    if (heading) {
      flush()
      blocks.push({ kind: 'heading', level: heading[1].length, text: heading[2] })
      continue
    }
    if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) {
      flush()
      blocks.push({ kind: 'rule' })
      continue
    }
    if (/^\s*>/.test(line)) {
      flush()
      const body: string[] = []
      for (; i < lines.length && /^\s*>/.test(lines[i]); i++) body.push(lines[i].replace(/^\s*>\s?/, ''))
      i--
      blocks.push({ kind: 'quote', text: body.join('\n') })
      continue
    }
    if (/^\s*\|.*\|\s*$/.test(line) && /^\s*\|?\s*:?-{2,}/.test(lines[i + 1] ?? '')) {
      flush()
      const rows: string[][] = []
      for (; i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i]); i++) {
        if (/^\s*\|?[\s:|-]+\|?\s*$/.test(lines[i])) continue
        rows.push(lines[i].trim().replace(/^\||\|$/g, '').split('|').map((cell) => cell.trim()))
      }
      i--
      blocks.push({ kind: 'table', rows })
      continue
    }
    const item = line.match(LIST_ITEM)
    if (item) {
      flush()
      const ordered = Boolean(item[1])
      const items: string[] = []
      for (; i < lines.length; i++) {
        const next = lines[i].match(LIST_ITEM)
        if (next && Boolean(next[1]) === ordered) items.push(next[2])
        else if (lines[i].trim() && /^\s{2,}/.test(lines[i]) && items.length) items[items.length - 1] += `\n${lines[i].trim()}`
        else break
      }
      i--
      blocks.push({ kind: 'list', ordered, items })
      continue
    }
    paragraph.push(line)
  }
  flush()
  return blocks
}

const LINK = 'text-accent2 underline'
const INLINE = /(`[^`\n]+`)|(\*\*[^*\n]+\*\*|__[^_\n]+__)|(~~[^~\n]+~~)|(\[[^\]\n]+\]\([^)\s]+\))|(\*[^*\s][^*\n]*\*|_[^_\s][^_\n]*_)|(https?:\/\/[^\s)]+)/

function inline(text: string, key: string): ReactNode[] {
  const out: ReactNode[] = []
  let rest = text
  let n = 0
  while (rest) {
    const match = rest.match(INLINE)
    if (!match || match.index === undefined) {
      out.push(rest)
      break
    }
    if (match.index > 0) out.push(rest.slice(0, match.index))
    const token = match[0]
    const k = `${key}-${n++}`
    if (match[1]) {
      out.push(<Text key={k} className="bg-panel2 font-mono text-sm">{token.slice(1, -1)}</Text>)
    } else if (match[2]) {
      out.push(<Text key={k} className="font-semibold">{inline(token.slice(2, -2), k)}</Text>)
    } else if (match[3]) {
      out.push(<Text key={k} className="line-through">{inline(token.slice(2, -2), k)}</Text>)
    } else if (match[4]) {
      const [, label, url] = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/) ?? []
      out.push(<Text key={k} className={LINK} onPress={() => void Linking.openURL(url)}>{inline(label, k)}</Text>)
    } else if (match[5]) {
      out.push(<Text key={k} className="italic">{inline(token.slice(1, -1), k)}</Text>)
    } else {
      out.push(<Text key={k} className={LINK} onPress={() => void Linking.openURL(token)}>{token}</Text>)
    }
    rest = rest.slice(match.index + token.length)
  }
  return out
}

/** Renders an agent's Markdown reply with the app's theme. */
export const Markdown = memo(function MarkdownView({ text, muted = false }: { text: string; muted?: boolean }) {
  const color = muted ? 'text-muted' : 'text-fg'
  const body = cn('text-base leading-[21px]', color)
  const blocks = useMemo(() => parseBlocks(text), [text])
  return (
    <View className="gap-2">
      {blocks.map((block, index) => {
        const key = `b${index}`
        switch (block.kind) {
          case 'code':
            return (
              <ScrollView key={key} horizontal className="rounded-md border-hairline border-line bg-panel2" contentContainerClassName="p-2.5">
                <Text selectable className={cn('font-mono text-sm leading-[18px]', color)}>{block.text}</Text>
              </ScrollView>
            )
          case 'heading':
            return (
              <Text key={key} selectable className={cn(body, 'mt-0.5 font-semibold', block.level <= 2 && 'text-lg leading-[23px]')}>
                {inline(block.text, key)}
              </Text>
            )
          case 'quote':
            return (
              <View key={key} className="border-l-2 border-l-line2 pl-2.5">
                <Text selectable className={cn(body, 'text-muted')}>{inline(block.text, key)}</Text>
              </View>
            )
          case 'list':
            return (
              <View key={key} className="gap-1">
                {block.items.map((item, itemIndex) => (
                  <View key={`${key}-${itemIndex}`} className="flex-row gap-1.5">
                    <Text className={cn(body, 'min-w-3.5 text-muted')}>{block.ordered ? `${itemIndex + 1}.` : '•'}</Text>
                    <Text selectable className={cn(body, 'flex-1')}>{inline(item, `${key}-${itemIndex}`)}</Text>
                  </View>
                ))}
              </View>
            )
          case 'rule':
            return <View key={key} className="border-t-hairline border-t-line" />
          case 'table':
            return (
              <ScrollView key={key} horizontal contentContainerClassName="rounded-md border-hairline border-line">
                <View>
                  {block.rows.map((row, rowIndex) => (
                    <View key={`${key}-${rowIndex}`} className={cn('flex-row border-b-hairline border-b-line', rowIndex === 0 && 'bg-panel2')}>
                      {row.map((cell, cellIndex) => (
                        <Text key={cellIndex} selectable className={cn(body, 'min-w-20 max-w-[220px] px-2 py-[5px] leading-[19px]', rowIndex === 0 && 'font-semibold')}>
                          {inline(cell, `${key}-${rowIndex}-${cellIndex}`)}
                        </Text>
                      ))}
                    </View>
                  ))}
                </View>
              </ScrollView>
            )
          default:
            return (
              <Text key={key} selectable className={body}>
                {inline(block.text, key)}
              </Text>
            )
        }
      })}
    </View>
  )
})
