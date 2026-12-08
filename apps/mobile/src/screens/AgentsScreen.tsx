import { useState } from 'react'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { Segmented } from '../components/FilterChips'
import { AgentList, AttentionList, GroupList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'
import { useBadges } from '../lib/useBadges'

/** The workspace's agents and groups, and what waits on you, as the web's Agents section has them. */
export function AgentsScreen() {
  const { t } = useI18n()
  const { needsYou } = useBadges()
  const [view, setView] = useState<'agents' | 'groups' | 'needsYou'>('agents')
  return (
    <Screen>
      <TopBar workspace>
        <Segmented
          value={view}
          onChange={setView}
          items={[
            { key: 'agents', label: t('sessions.viewAgent') },
            { key: 'groups', label: t('sessions.viewGroups') },
            { key: 'needsYou', label: t('sessions.filterNeedsYou'), count: needsYou },
          ]}
        />
      </TopBar>
      {view === 'needsYou' ? <AttentionList /> : view === 'groups' ? <GroupList /> : <AgentList />}
    </Screen>
  )
}
