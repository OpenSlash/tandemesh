import { useQueries } from '@tanstack/react-query'
import { api, type Run } from './api'
import { ApiError } from './errors'

const TAKES_MESSAGES = new Set(['leased', 'preparing', 'running', 'waiting_approval'])

/** Whether a run in this state has an agent at work that can be told something. */
export const takesMessages = (status?: string) => TAKES_MESSAGES.has(status ?? '')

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

/**
 * Says something in a chat: to the agent at work when there is one, else as
 * the next turn, whose run is returned.
 */
export async function sayInSession(id: string, text: string, last?: { runId?: string; status?: string }): Promise<Run | undefined> {
  if (last?.runId && takesMessages(last.status)) {
    try {
      await api.messageRun(last.runId, text)
      return undefined
    } catch (error) {
      // The run ended meanwhile.
      if (!(error instanceof ApiError && error.status === 409)) throw error
    }
  }
  return api.createSessionRun(id, { prompt: text })
}
