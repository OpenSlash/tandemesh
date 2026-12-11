/** The tasks opened last on this computer, for the search to offer. */
export interface RecentTask {
  id: string
  title: string
  workspaceId: string
}

const KEY = 'tandemesh.recentTasks'

export function recentTasks(): RecentTask[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(saved) ? (saved as RecentTask[]) : []
  } catch {
    return []
  }
}

export function rememberTask({ id, title, workspaceId }: RecentTask) {
  const next = [{ id, title, workspaceId }, ...recentTasks().filter((task) => task.id !== id)].slice(0, 5)
  localStorage.setItem(KEY, JSON.stringify(next))
}
