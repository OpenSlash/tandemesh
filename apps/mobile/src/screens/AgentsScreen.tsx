import { useState } from 'react'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { Segmented } from '../components/FilterChips'
import { AgentList, GroupList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'

/** The workspace's agents and groups; what waits on you is on the Mine tab. */
export function AgentsScreen() {
  const { t } = useI18n()
  const [view, setView] = useState<'agents' | 'groups'>('agents')
  return (
    <Screen>
      <TopBar workspace>
        <Segmented
          value={view}
          onChange={setView}
          items={[
            { key: 'agents', label: t('sessions.viewAgent') },
            { key: 'groups', label: t('sessions.viewGroups') },
          ]}
        />
      </TopBar>
      {view === 'groups' ? <GroupList /> : <AgentList />}
    </Screen>
  )
}
