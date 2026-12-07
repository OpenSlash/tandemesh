import { useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Button } from './Button'

interface Props {
  hosts: string[]
  current?: string
  // Resolves true once the plane answered at that address.
  onPick: (url: string) => Promise<boolean>
}

export function HostList({ hosts, current, onPick }: Props) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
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
      <Text style={styles.label}>{t('connect.addresses')}</Text>
      {hosts.map((url) => {
        const active = url === current
        return (
          <Pressable
            key={url}
            style={[styles.row, active && styles.rowActive]}
            disabled={active || Boolean(busy)}
            onPress={() => void pick(url)}
          >
            <Text style={styles.url} numberOfLines={1}>{url}</Text>
            {busy === url ? <ActivityIndicator color={colors.muted} size="small" /> : null}
            {active ? <Text style={styles.tag}>{t('connect.current')}</Text> : null}
          </Pressable>
        )
      })}
      <View style={styles.addRow}>
        <TextInput
          value={draft}
          onChangeText={setDraft}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          placeholder="http://192.168.1.10:8080"
          placeholderTextColor={colors.faint}
          style={styles.input}
        />
        <Button
          label={t('connect.add')}
          variant="primary"
          loading={Boolean(busy) && busy === draft.trim()}
          disabled={!draft.trim() || Boolean(busy)}
          onPress={() => void pick(draft.trim())}
        />
      </View>
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    label: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginBottom: 6 },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line,
      paddingHorizontal: 12,
      paddingVertical: 10,
      marginBottom: 6,
    },
    rowActive: { borderColor: c.line2, backgroundColor: c.panel2 },
    url: { flex: 1, color: c.fg, fontSize: 13 },
    tag: { color: c.muted, fontSize: 11 },
    addRow: { flexDirection: 'row', gap: 8, marginTop: 2 },
    input: {
      flex: 1,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      color: c.fg,
      fontSize: 13,
      paddingHorizontal: 12,
      paddingVertical: 9,
    },
    error: { color: c.err, fontSize: 12, marginTop: 6 },
  })
