import { useState } from 'react'
import { Segmented } from '../components/FilterChips'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { AttentionList, InboxList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'
import { useBadges } from '../lib/useBadges'

/**
 * What is yours across every workspace: your inbox and what waits on you. It shows no
 * workspace switcher; Tasks and Agents keep to the current workspace.
 */
export function MineScreen() {
  const { t } = useI18n()
  const { needsYou } = useBadges()
  const [view, setView] = useState<'inbox' | 'needsYou'>('inbox')
  return (
    <Screen>
      <TopBar title={t('tabs.mine')}>
        <Segmented
          value={view}
          onChange={setView}
          items={[
            { key: 'inbox', label: t('tasks.view.inbox') },
            { key: 'needsYou', label: t('sessions.filterNeedsYou'), count: needsYou },
          ]}
        />
      </TopBar>
      {view === 'needsYou' ? <AttentionList /> : <InboxList />}
    </Screen>
  )
}
