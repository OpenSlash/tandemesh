import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, type Task } from './api'
import { useI18n } from './i18n'
import { showToast } from './toast'

/** Closes a task, and offers to put it back as it was. */
export function useMarkDone() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const set = async (task: Task, status: string) => {
    await api.patchTask(task.id, status)
    for (const key of ['task', 'drawer-task', 'task-activity']) void qc.invalidateQueries({ queryKey: [key, task.id] })
    for (const key of ['tasks', 'inbox-tasks', 'attention']) void qc.invalidateQueries({ queryKey: [key] })
  }
  return useMutation({
    mutationFn: (task: Task) => set(task, 'done'),
    onSuccess: (_, task) => showToast({ text: t('toast.done', { title: task.title }), undo: () => set(task, task.status) }),
  })
}
