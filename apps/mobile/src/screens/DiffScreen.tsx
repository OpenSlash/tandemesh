import { useEffect, useState } from 'react'
import { ActivityIndicator, FlatList, Text, View } from 'react-native'
import { TandemeshClient } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { userFacingError } from '../lib/errors'
import { formatDate, useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

export function DiffScreen() {
  const { t } = useI18n()
  const { params } = useRouter()
  const { colors } = useTheme()
  const lineClass = (line: string) => {
    if (line.startsWith('@@')) return 'bg-info/10 text-info'
    if (line.startsWith('+')) return 'bg-ok/10 text-ok'
    if (line.startsWith('-')) return 'bg-err/10 text-err'
    return 'text-fg-soft'
  }

  const id = params?.id ?? ''
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const { reconnects } = useConnectivity()
  const [lines, setLines] = useState<string[]>([])
  const [truncated, setTruncated] = useState(false)
  const [clearedAt, setClearedAt] = useState<string>()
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
          setClearedAt(result.detailsClearedAt)
          setError('')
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
  }, [client, id, t, reconnects])

  if (loading) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (error) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <Text className="text-err text-base text-center">{error}</Text>
      </View>
    )
  }

  return (
    <View className="flex-1 bg-bg">
      {truncated ? <Text className="px-3.5 py-2 text-warn bg-warn/10 text-xs">{t('diff.truncated')}</Text> : null}
      {lines.length === 0 ? (
        <View className="flex-1 items-center justify-center p-6 bg-bg">
          <Text className="text-muted text-base text-center">{clearedAt ? t('run.detailsCleared', { date: formatDate(clearedAt) }) : t('diff.empty')}</Text>
        </View>
      ) : (
        <FlatList
          data={lines}
          keyExtractor={(_, index) => String(index)}
          initialNumToRender={80}
          renderItem={({ item }) => <Text className={cn('px-3 font-mono text-xs leading-[17px]', lineClass(item))}>{item || ' '}</Text>}
        />
      )}
    </View>
  )
}

