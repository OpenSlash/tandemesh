import { useState } from 'react'
import { Segmented } from '../components/FilterChips'
import { Screen } from '../components/Screen'
import { TopBar } from '../components/TopBar'
import { RunList, TaskList } from '../components/WorkLists'
import { useI18n } from '../lib/i18n'

type View = 'tasks' | 'runs'

/** The current workspace's tasks and runs; your own inbox is on the Mine tab. */
export function TasksScreen() {
  const { t } = useI18n()
  const [view, setView] = useState<View>('tasks')
  return (
    <Screen>
      <TopBar workspace>
        <Segmented
          value={view}
          onChange={setView}
          items={[
            { key: 'tasks', label: t('tasks.view.tasks') },
            { key: 'runs', label: t('tasks.view.runs') },
          ]}
        />
      </TopBar>
      {view === 'tasks' ? <TaskList /> : <RunList />}
    </Screen>
  )
}
