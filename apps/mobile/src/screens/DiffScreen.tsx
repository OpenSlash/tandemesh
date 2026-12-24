import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, FlatList, Platform, StyleSheet, Text, View } from 'react-native'
import { TandemeshClient } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { font } from '../lib/font'
import { tint, useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'

export function DiffScreen() {
  const { t } = useI18n()
  const { params } = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const lineStyle = (line: string) => {
    if (line.startsWith('@@')) return styles.hunk
    if (line.startsWith('+')) return styles.added
    if (line.startsWith('-')) return styles.removed
    return styles.context
  }

  const id = params?.id ?? ''
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [lines, setLines] = useState<string[]>([])
  const [truncated, setTruncated] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const result = await client.runDiff(id)
        if (!cancelled) {
          setLines(result.diff ? result.diff.split('\n') : [])
          setTruncated(result.truncated)
        }
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [client, id, t])

  if (loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (error) {
    return (
      <View style={styles.center}>
        <Text style={styles.error}>{error}</Text>
      </View>
    )
  }

  return (
    <View style={styles.screen}>
      {truncated ? <Text style={styles.truncated}>{t('diff.truncated')}</Text> : null}
      {lines.length === 0 ? (
        <View style={styles.center}>
          <Text style={styles.empty}>{t('diff.empty')}</Text>
        </View>
      ) : (
        <FlatList
          data={lines}
          keyExtractor={(_, index) => String(index)}
          initialNumToRender={80}
          renderItem={({ item }) => <Text style={[styles.line, lineStyle(item)]}>{item || ' '}</Text>}
        />
      )}
    </View>
  )
}

const mono = Platform.select({ ios: 'Menlo', android: 'monospace', default: 'monospace' })

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
  error: { color: c.err, fontSize: font.base, textAlign: 'center' },
  empty: { color: c.muted, fontSize: font.base },
  truncated: { color: c.warn, backgroundColor: tint(c.warn, 0.1), paddingHorizontal: 14, paddingVertical: 8, fontSize: font.xs },
  line: { fontFamily: mono, fontSize: font.xs, lineHeight: 17, paddingHorizontal: 12 },
  added: { color: c.ok, backgroundColor: tint(c.ok, 0.1) },
  removed: { color: c.err, backgroundColor: tint(c.err, 0.1) },
  hunk: { color: c.info, backgroundColor: tint(c.info, 0.1) },
  context: { color: c.fgSoft },
})
