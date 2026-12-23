import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api, type Workspace } from './api'

export type WorkspaceMode = 'select' | 'list'

interface WorkspaceContextValue {
  /** What lists show: one workspace's id, or 'all'. */
  scope: string
  setScope: (scope: string) => void
  /** The workspace new things go to; with all of them shown, the last one chosen. */
  workspaceId: string
  /** Moves to a workspace for something in it, without narrowing what lists show. */
  setWorkspaceId: (id: string) => void
  workspaces: Workspace[]
  workspaceMode: WorkspaceMode
  setWorkspaceMode: (mode: WorkspaceMode) => void
}

const WorkspaceContext = createContext<WorkspaceContextValue>({
  scope: 'ws_default',
  setScope: () => {},
  workspaceId: 'ws_default',
  setWorkspaceId: () => {},
  workspaces: [],
  workspaceMode: 'select',
  setWorkspaceMode: () => {},
})

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const { data: ws } = useQuery({ queryKey: ['workspaces'], queryFn: () => api.workspaces() })
  const workspaces = useMemo(() => ws?.items ?? [], [ws])

  const [workspaceMode, setWorkspaceMode] = useState<WorkspaceMode>(
    () => (localStorage.getItem('tandemesh.workspaceMode') as WorkspaceMode) || 'select',
  )
  useEffect(() => {
    localStorage.setItem('tandemesh.workspaceMode', workspaceMode)
  }, [workspaceMode])

  const [workspaceId, setWorkspaceId] = useState(
    () => localStorage.getItem('tandemesh.workspace') || 'ws_default',
  )
  useEffect(() => {
    if (workspaces.length > 0 && !workspaces.some((w) => w.id === workspaceId)) {
      setWorkspaceId(workspaces[0].id)
    }
  }, [workspaces, workspaceId])
  useEffect(() => {
    localStorage.setItem('tandemesh.workspace', workspaceId)
  }, [workspaceId])

  const [all, setAll] = useState(() => localStorage.getItem('tandemesh.allWorkspaces') === '1')
  useEffect(() => {
    localStorage.setItem('tandemesh.allWorkspaces', all ? '1' : '0')
  }, [all])
  const setScope = useCallback((scope: string) => {
    setAll(scope === 'all')
    if (scope !== 'all') setWorkspaceId(scope)
  }, [])

  return (
    <WorkspaceContext.Provider
      value={{
        // Of one workspace, all is the same as that one.
        scope: all && workspaces.length !== 1 ? 'all' : workspaceId,
        setScope,
        workspaceId,
        setWorkspaceId,
        workspaces,
        workspaceMode,
        setWorkspaceMode,
      }}
    >
      {children}
    </WorkspaceContext.Provider>
  )
}

export function useWorkspace() {
  return useContext(WorkspaceContext)
}
