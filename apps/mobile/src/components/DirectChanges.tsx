import { useEffect, useState } from 'react'
import { FlatList, Platform, Pressable, ScrollView, View } from 'react-native'
import { TandemeshClient, type ChangesSource, type FolderChanges } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { font } from '../lib/font'
import { useTheme } from '../lib/theme'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { Modal } from './Modal'
import { Screen } from './Screen'

type Props = { source: ChangesSource; id: string; onClose: () => void }
const mono = Platform.OS === 'ios' ? 'Menlo' : 'monospace'

export function DirectChanges({ source, id, onClose }: Props) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const [file, select] = useState('')
  const [revision, refresh] = useState(0)
  const back = () => file ? select('') : onClose()
  return (
    <Modal visible animationType="slide" onRequestClose={back}>
      <Screen>
        <View style={{ flexDirection: 'row', padding: 10, gap: 8, alignItems: 'center' }}>
          <Button size="sm" onPress={back}><Text>{t(file ? 'directGit.files' : 'common.back')}</Text></Button>
          <Text numberOfLines={1} ellipsizeMode="middle" style={{ flex: 1, color: colors.fg, fontWeight: '600' }}>
            {file || t('directGit.title')}
          </Text>
          <Button size="sm" onPress={() => refresh(n => n + 1)}><Text>{t('directGit.refresh')}</Text></Button>
        </View>
        <ChangesView key={`${revision}:${file}`} source={source} id={id} file={file} select={select} />
      </Screen>
    </Modal>
  )
}

function ChangesView({ source, id, file, select }: Pick<Props, 'source' | 'id'> & { file: string; select: (path: string) => void }) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { colors } = useTheme()
  const [result, setResult] = useState<FolderChanges>()
  const [error, setError] = useState<string>()
  useEffect(() => {
    // A late response after Back, a route change or a refresh must not
    // overwrite a different file or repopulate a dismissed sheet.
    let active = true
    setResult(undefined)
    setError(undefined)
    new TandemeshClient(host, token).directChanges(source, id, file).then(
      data => { if (active) setResult(data) },
      reason => { if (active) setError(userFacingError(reason, t)) },
    )
    return () => { active = false }
  }, [host, token, source, id, file, t])

  if (!result) return <Text style={{ padding: 14, color: error ? colors.err : colors.muted }}>{error || t('common.loading')}</Text>
  const patch = result.patch?.path === file ? result.patch : undefined
  const header = (
    <View style={{ gap: 6, padding: 14 }}>
      <Text style={{ color: colors.muted }}>{t('directGit.shared')}</Text>
      <Text selectable style={{ color: colors.fg, fontFamily: mono }}>{result.cwd}</Text>
      {result.repository && <Text style={{ color: colors.accent }}>
        {result.branch || t('directGit.detached')} · {result.head?.slice(0, 8) || t('directGit.unborn')}
      </Text>}
      {(result.truncated || patch?.truncated) && <Text style={{ color: colors.warn }}>{t('directGit.truncated')}</Text>}
    </View>
  )
  if (file && (patch?.staged || patch?.unstaged)) {
    // Virtualize long patches: a bounded response may still contain thousands of lines.
    const lines = (title: string, text: string) => text ? [
      { title, line: '' }, ...text.replace(/\n$/, '').split('\n').map(line => ({ title: '', line })),
    ] : []
    return <FlatList ListHeaderComponent={header} keyExtractor={(_, index) => String(index)}
      data={[...lines(t('directGit.staged'), patch.staged), ...lines(t('directGit.unstaged'), patch.unstaged)]}
      renderItem={({ item: { title, line } }) => title ? (
        <Text style={{ color: colors.fg, backgroundColor: colors.panel2, padding: 12, fontWeight: '600' }}>{title}</Text>
      ) : (
        <Text selectable style={{ paddingHorizontal: 12, fontFamily: mono, fontSize: font.sm, lineHeight: 18,
          color: line.startsWith('+') ? colors.ok : line.startsWith('-') ? colors.err : colors.fg }}>{line}</Text>
      )} />
  }
  return (
    <ScrollView>
      {header}
      {!result.repository || file || !result.files.length ? (
        <Text style={{ padding: 14, color: colors.muted }}>{!result.repository ? t('directGit.none')
          : file ? t('directGit.missing') : result.truncated ? null : t('directGit.clean')}</Text>
      ) : <>
        <Text style={{ paddingHorizontal: 14, paddingBottom: 10, color: colors.muted }}>{t('directGit.pick')}</Text>
        {result.files.map(({ path, status }) => (
          <Pressable key={`${status}:${path}`} accessibilityRole="button" disabled={status === '??'}
            onPress={() => select(path)} style={({ pressed }) => ({ padding: 14, flexDirection: 'row', gap: 12,
              borderTopWidth: 1, borderColor: colors.line, backgroundColor: pressed ? colors.panel2 : colors.bg })}>
            <Text style={{ color: colors.accent, fontFamily: mono }}>{status}</Text>
            <View style={{ flex: 1 }}>
              <Text style={{ color: colors.fg, fontFamily: mono }}>{path}</Text>
              {status === '??' && <Text style={{ color: colors.muted }}>{t('directGit.untracked')}</Text>}
            </View>
          </Pressable>
        ))}
      </>}
    </ScrollView>
  )
}
