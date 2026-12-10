import { CircleDot, GitMerge, GitPullRequest, GitPullRequestClosed, GitPullRequestDraft, ListTodo } from 'lucide-react'
import type { Task } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

const PULL_REQUEST = {
  draft: { Icon: GitPullRequestDraft, color: 'text-muted' },
  open: { Icon: GitPullRequest, color: 'text-ok' },
  merged: { Icon: GitMerge, color: 'text-info' },
  closed: { Icon: GitPullRequestClosed, color: 'text-err' },
}

/** What a task is: an issue, a pull request in its state, or a local task. */
export function TaskTypeIcon({ task, className }: { task: Task; className?: string }) {
  const { t } = useI18n()
  const pull = task.workType === 'pull_request'
  const state = (task.platformState ?? '') as keyof typeof PULL_REQUEST
  const { Icon, color } = pull
    ? (PULL_REQUEST[state] ?? PULL_REQUEST.open)
    : { Icon: task.origin === 'local' ? ListTodo : CircleDot, color: 'text-muted' }
  const label = pull
    ? [t('tasks.typePullRequest'), PULL_REQUEST[state] && t(`pullRequest.${state}`)].filter(Boolean).join(' · ')
    : t(task.origin === 'local' ? 'tasks.typeLocal' : 'tasks.typeIssue')
  return (
    <span title={label} role="img" aria-label={label} className={cn('inline-flex shrink-0', color)}>
      <Icon className={cn('h-3.5 w-3.5', className)} />
    </span>
  )
}
