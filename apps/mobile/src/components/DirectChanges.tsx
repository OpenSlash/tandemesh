import { useEffect, useState } from 'react'
import { FlatList, Pressable, ScrollView, View } from 'react-native'
import { ChevronLeft, RefreshCw } from 'lucide-react-native'
import { TandemeshClient, type ChangesSource, type FolderChanges } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { Button } from './ui/button'
import { Icon } from './ui/icon'
import { Text } from './ui/text'
import { Modal } from './Modal'
import { Screen } from './Screen'
import { cn } from '../lib/utils'

type Props = { source: ChangesSource; id: string; onClose: () => void }

export function DirectChanges({ source, id, onClose }: Props) {
  const { t } = useI18n()
  const [file, select] = useState('')
  const [revision, refresh] = useState(0)
  const back = () => file ? select('') : onClose()
  return (
    <Modal visible animationType="slide" onRequestClose={back}>
      <Screen>
        <View className="flex-row items-center p-2.5 gap-2">
          <Button variant="ghost" size="icon" accessibilityLabel={t(file ? 'directGit.files' : 'common.back')} onPress={back}>
            <Icon as={ChevronLeft} size={24} className="text-fg" />
          </Button>
          <Text numberOfLines={1} ellipsizeMode="middle" className="flex-1 text-fg font-semibold">
            {file || t('directGit.title')}
          </Text>
          <Button variant="ghost" size="icon" accessibilityLabel={t('directGit.refresh')} onPress={() => refresh(n => n + 1)}>
            <Icon as={RefreshCw} size={18} className="text-fg" />
          </Button>
        </View>
        <ChangesView key={`${revision}:${file}`} source={source} id={id} file={file} select={select} />
      </Screen>
    </Modal>
  )
}

function ChangesView({ source, id, file, select }: Pick<Props, 'source' | 'id'> & { file: string; select: (path: string) => void }) {
  const { host, token } = useSession()
  const { t } = useI18n()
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

  if (!result) return <Text className={cn('p-3.5', error ? 'text-err' : 'text-muted')}>{error || t('common.loading')}</Text>
  const patch = result.patch?.path === file ? result.patch : undefined
  const header = (
    <View className="p-3.5 gap-1.5">
      <Text className="text-muted">{t('directGit.shared')}</Text>
      <Text selectable className="font-mono text-fg">{result.cwd}</Text>
      {result.repository && <Text className="text-accent">
        {result.branch || t('directGit.detached')} · {result.head?.slice(0, 8) || t('directGit.unborn')}
      </Text>}
      {(result.truncated || patch?.truncated) && <Text className="text-warn">{t('directGit.truncated')}</Text>}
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
        <Text className="p-3 text-fg bg-panel2 font-semibold">{title}</Text>
      ) : (
        <Text selectable className={cn(
            'px-3 text-sm leading-[18px]',
            line.startsWith('+') ? 'text-ok' : line.startsWith('-') ? 'text-err' : 'text-fg',
          )}>{line}</Text>
      )} />
  }
  return (
    <ScrollView>
      {header}
      {!result.repository || file || !result.files.length ? (
        <Text className="p-3.5 text-muted">{!result.repository ? t('directGit.none')
          : file ? t('directGit.missing') : result.truncated ? null : t('directGit.clean')}</Text>
      ) : <>
        <Text className="px-3.5 pb-2.5 text-muted">{t('directGit.pick')}</Text>
        {result.files.map(({ path, status }) => (
          <Pressable key={`${status}:${path}`} accessibilityRole="button" disabled={status === '??'}
            onPress={() => select(path)} className="flex-row p-3.5 border-line gap-3 border-t bg-bg active:bg-panel2">
            <Text className="font-mono text-accent">{status}</Text>
            <View className="flex-1">
              <Text className="font-mono text-fg">{path}</Text>
              {status === '??' && <Text className="text-muted">{t('directGit.untracked')}</Text>}
            </View>
          </Pressable>
        ))}
      </>}
    </ScrollView>
  )
}
