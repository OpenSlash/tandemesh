import { useState } from 'react'
import { Segmented } from '../components/FilterChips'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { InboxList, RunList, TaskList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'

type View = 'inbox' | 'tasks' | 'runs'

/** Work: your inbox, the workspace's tasks and every run, as on the web. */
export function TasksScreen() {
  const { t } = useI18n()
  const [view, setView] = useState<View>('inbox')
  return (
    <Screen>
      <TopBar workspace>
        <Segmented
          value={view}
          onChange={setView}
          items={[
            { key: 'inbox', label: t('tasks.view.inbox') },
            { key: 'tasks', label: t('tasks.view.tasks') },
            { key: 'runs', label: t('tasks.view.runs') },
          ]}
        />
      </TopBar>
      {view === 'inbox' ? <InboxList /> : view === 'tasks' ? <TaskList /> : <RunList />}
    </Screen>
  )
}
