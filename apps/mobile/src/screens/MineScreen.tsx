import { useState } from 'react'
import { NavTabs } from '../components/ui/nav-tabs'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { AttentionList, InboxList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'
import { useBadges } from '../lib/useBadges'

/**
 * The inbox, as on the web: what waits on you, then your tasks, across every workspace. It
 * shows no workspace switcher; Tasks and Agents keep to the current workspace.
 */
export function MineScreen() {
  const { t } = useI18n()
  const { needsYou } = useBadges()
  const [view, setView] = useState<'inbox' | 'needsYou'>('needsYou')
  return (
    <Screen>
      <TopBar title={t('tabs.mine')}>
        <NavTabs
          value={view}
          onChange={setView}
          items={[
            { key: 'needsYou', label: t('sessions.filterNeedsYou'), count: needsYou },
            { key: 'inbox', label: t('tasks.view.inbox') },
          ]}
        />
      </TopBar>
      {view === 'needsYou' ? <AttentionList /> : <InboxList />}
    </Screen>
  )
}
