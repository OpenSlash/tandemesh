import { useState } from 'react'
import { ActivityIndicator, Pressable, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { useTheme } from '../lib/theme'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { TextField } from './ui/text-field'
import { cn } from '../lib/utils'

interface Props {
  hosts: string[]
  current?: string
  // Resolves true once the plane answered at that address.
  onPick: (url: string) => Promise<boolean>
}

export function HostList({ hosts, current, onPick }: Props) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const [busy, setBusy] = useState('')
  const [draft, setDraft] = useState('')
  const [error, setError] = useState('')

  const pick = async (url: string) => {
    setBusy(url)
    setError('')
    const ok = await onPick(url)
    setBusy('')
    if (ok) setDraft('')
    else setError(t('connect.switchFailed'))
  }

  return (
    <View>
      <Text className="mb-1.5 text-muted text-xs uppercase tracking-[1px]">{t('connect.addresses')}</Text>
      {hosts.map((url) => {
        const active = url === current
        return (
          <Pressable
            key={url}
            className={cn(
              'flex-row items-center rounded-lg border border-line px-3 py-2.5 gap-2 mb-1.5',
              active && 'border-line2 bg-panel2',
            )}
            disabled={active || Boolean(busy)}
            onPress={() => void pick(url)}
          >
            <Text className="flex-1 text-fg text-base" numberOfLines={1}>{url}</Text>
            {busy === url ? <ActivityIndicator color={colors.muted} size="small" /> : null}
            {active ? <Badge variant="outline">{t('connect.current')}</Badge> : null}
          </Pressable>
        )
      })}
      <View className="flex-row gap-2 mt-0.5">
        <TextField
          value={draft}
          onChangeText={setDraft}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          placeholder="http://192.168.1.10:8080"
          containerClassName="flex-1"
        />
        <Button
          variant="primary"
          loading={Boolean(busy) && busy === draft.trim()}
          disabled={!draft.trim() || Boolean(busy)}
          onPress={() => void pick(draft.trim())}
        >
          <Text>{t('connect.add')}</Text>
        </Button>
      </View>
      {error ? <Text className="mt-1.5 text-err text-sm">{error}</Text> : null}
    </View>
  )
}
