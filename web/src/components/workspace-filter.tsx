import { useSearchParams } from 'react-router-dom'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { Select } from './ui/select'

export function WorkspaceFilter() {
  const { t } = useI18n()
  const { workspaces } = useWorkspace()
  const [searchParams, setSearchParams] = useSearchParams()
  const selected = searchParams.get('workspace') || 'all'

  return (
    <Select
      size="sm"
      value={selected}
      onChange={(chosen) => {
        const next = new URLSearchParams(searchParams)
        next.delete('scope')
        if (chosen === 'all') next.delete('workspace')
        else next.set('workspace', chosen)
        setSearchParams(next)
      }}
      title={t('common.allWorkspaces')}
    >
      <option value="all">{t('common.allWorkspaces')}</option>
      {workspaces.map((workspace) => (
        <option key={workspace.id} value={workspace.id}>
          {workspace.name}
        </option>
      ))}
    </Select>
  )
}
