import type { CSSProperties } from 'react'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Select } from './ui/select'

/** Chooses the workspace the pages show, or all of them. */
export function WorkspaceSelect({ style }: { style?: CSSProperties }) {
  const { t } = useI18n()
  const { scope, setScope, workspaces } = useWorkspace()
  return (
    <Select size="sm" className="min-w-0 flex-1 max-w-none" value={scope} onChange={setScope} title={t('shell.workspaces')} style={style}>
      {workspaces.length > 1 && <option value="all">{t('shell.allWorkspaces')}</option>}
      {workspaces.map((workspace) => (
        <option key={workspace.id} value={workspace.id}>{workspace.name}</option>
      ))}
    </Select>
  )
}
