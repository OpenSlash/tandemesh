import { memo, useMemo, type ReactNode } from 'react'
import { Linking, Platform, ScrollView, StyleSheet, Text, View } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

export const MONO = Platform.select({ ios: 'Menlo', default: 'monospace' })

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

const INLINE = /(`[^`\n]+`)|(\*\*[^*\n]+\*\*|__[^_\n]+__)|(~~[^~\n]+~~)|(\[[^\]\n]+\]\([^)\s]+\))|(\*[^*\s][^*\n]*\*|_[^_\s][^_\n]*_)|(https?:\/\/[^\s)]+)/

function inline(text: string, styles: Styles, key = 'i'): ReactNode[] {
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
      out.push(<Text key={k} style={styles.inlineCode}>{token.slice(1, -1)}</Text>)
    } else if (match[2]) {
      out.push(<Text key={k} style={styles.bold}>{inline(token.slice(2, -2), styles, k)}</Text>)
    } else if (match[3]) {
      out.push(<Text key={k} style={styles.strike}>{inline(token.slice(2, -2), styles, k)}</Text>)
    } else if (match[4]) {
      const [, label, url] = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/) ?? []
      out.push(<Text key={k} style={styles.link} onPress={() => void Linking.openURL(url)}>{inline(label, styles, k)}</Text>)
    } else if (match[5]) {
      out.push(<Text key={k} style={styles.italic}>{inline(token.slice(1, -1), styles, k)}</Text>)
    } else {
      out.push(<Text key={k} style={styles.link} onPress={() => void Linking.openURL(token)}>{token}</Text>)
    }
    rest = rest.slice(match.index + token.length)
  }
  return out
}

/** Renders an agent's Markdown reply with the app's theme. */
export const Markdown = memo(function MarkdownView({ text, color }: { text: string; color?: string }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors, color ?? colors.fg), [colors, color])
  const blocks = useMemo(() => parseBlocks(text), [text])
  return (
    <View style={styles.root}>
      {blocks.map((block, index) => {
        const key = `b${index}`
        switch (block.kind) {
          case 'code':
            return (
              <ScrollView key={key} horizontal style={styles.code} contentContainerStyle={styles.codeInner}>
                <Text selectable style={styles.codeText}>{block.text}</Text>
              </ScrollView>
            )
          case 'heading':
            return (
              <Text key={key} selectable style={[styles.text, styles.heading, block.level <= 2 && styles.headingLarge]}>
                {inline(block.text, styles, key)}
              </Text>
            )
          case 'quote':
            return (
              <View key={key} style={styles.quote}>
                <Text selectable style={[styles.text, styles.quoteText]}>{inline(block.text, styles, key)}</Text>
              </View>
            )
          case 'list':
            return (
              <View key={key} style={styles.list}>
                {block.items.map((item, itemIndex) => (
                  <View key={`${key}-${itemIndex}`} style={styles.item}>
                    <Text style={[styles.text, styles.marker]}>{block.ordered ? `${itemIndex + 1}.` : '•'}</Text>
                    <Text selectable style={[styles.text, styles.itemText]}>{inline(item, styles, `${key}-${itemIndex}`)}</Text>
                  </View>
                ))}
              </View>
            )
          case 'rule':
            return <View key={key} style={styles.rule} />
          case 'table':
            return (
              <ScrollView key={key} horizontal contentContainerStyle={styles.table}>
                <View>
                  {block.rows.map((row, rowIndex) => (
                    <View key={`${key}-${rowIndex}`} style={[styles.tableRow, rowIndex === 0 && styles.tableHead]}>
                      {row.map((cell, cellIndex) => (
                        <Text key={cellIndex} selectable style={[styles.text, styles.cell, rowIndex === 0 && styles.bold]}>
                          {inline(cell, styles, `${key}-${rowIndex}-${cellIndex}`)}
                        </Text>
                      ))}
                    </View>
                  ))}
                </View>
              </ScrollView>
            )
          default:
            return (
              <Text key={key} selectable style={styles.text}>
                {inline(block.text, styles, key)}
              </Text>
            )
        }
      })}
    </View>
  )
})

type Styles = ReturnType<typeof makeStyles>

const makeStyles = (c: ThemeColors, fg: string) =>
  StyleSheet.create({
    root: { gap: 8 },
    text: { color: fg, fontSize: font.base, lineHeight: 21 },
    heading: { fontWeight: '600', marginTop: 2 },
    headingLarge: { fontSize: font.lg, lineHeight: 23 },
    bold: { fontWeight: '600' },
    italic: { fontStyle: 'italic' },
    strike: { textDecorationLine: 'line-through' },
    link: { color: c.accent2, textDecorationLine: 'underline' },
    inlineCode: { fontFamily: MONO, fontSize: font.sm, color: fg, backgroundColor: c.panel2 },
    code: { borderRadius: 6, borderWidth: StyleSheet.hairlineWidth, borderColor: c.line, backgroundColor: c.panel2 },
    codeInner: { padding: 10 },
    codeText: { fontFamily: MONO, fontSize: font.sm, lineHeight: 18, color: fg },
    quote: { borderLeftWidth: 2, borderLeftColor: c.line2, paddingLeft: 10 },
    quoteText: { color: c.muted },
    list: { gap: 4 },
    item: { flexDirection: 'row', gap: 6 },
    marker: { minWidth: 14, color: c.muted },
    itemText: { flex: 1 },
    rule: { height: StyleSheet.hairlineWidth, backgroundColor: c.line },
    table: { borderWidth: StyleSheet.hairlineWidth, borderColor: c.line, borderRadius: 6 },
    tableRow: { flexDirection: 'row', borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line },
    tableHead: { backgroundColor: c.panel2 },
    cell: { minWidth: 80, maxWidth: 220, paddingHorizontal: 8, paddingVertical: 5, fontSize: font.base, lineHeight: 19 },
  })
