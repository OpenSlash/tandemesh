import { useQueries } from '@tanstack/react-query'
import { api, type Run } from './api'

/**
 * What a run worked on: the chat message for a session turn, whose snapshot
 * only repeats the session, else the work item's title.
 */
export function runTitle(run: Run): string {
  const prompt = run.prompt?.trim().split('\n')[0]
  const title = run.snapshot?.title?.trim()
  return (run.role === 'chat' ? prompt || title : title || prompt) || run.work.id
}

/** Names the automation that started a run, whichever of the runs' workspaces it is in. */
export function useAutomationName(runs: Run[]): (run: Run) => string | undefined {
  const workspaces = [...new Set(runs.filter((r) => r.automationId && r.workspaceId).map((r) => r.workspaceId!))]
  const lists = useQueries({
    queries: workspaces.map((id) => ({ queryKey: ['automations', id], queryFn: () => api.automations(id) })),
  })
  return (run) =>
    run.automationId ? lists.flatMap((l) => l.data?.items ?? []).find((a) => a.id === run.automationId)?.name : undefined
}
