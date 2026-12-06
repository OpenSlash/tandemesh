import {
  siDiscord,
  siGitea,
  siGitee,
  siGithub,
  siGitlab,
  siJira,
  siLinear,
  siNotion,
  siOutline,
  siPlane,
  siTelegram,
  type SimpleIcon,
} from 'simple-icons'
import { ListTodo } from 'lucide-react'
import { cn } from '../lib/utils'

const ICONS: Record<string, SimpleIcon> = {
  discord: siDiscord,
  gitea: siGitea,
  gitee: siGitee,
  github: siGithub,
  gitlab: siGitlab,
  jira: siJira,
  linear: siLinear,
  notion: siNotion,
  outline: siOutline,
  plane: siPlane,
  telegram: siTelegram,
}

/**
 * Brand icon for an integration provider. Falls back to a monogram for
 * providers that are not in Simple Icons (Feishu, Slack, Outlook, Teams, DingTalk, WeCom).
 */
export function ProviderIcon({ id, className }: { id: string; className?: string }) {
  const icon = ICONS[id]
  if (!icon) {
    return (
      <span
        aria-hidden
        className={cn(
          'inline-flex h-4 w-4 shrink-0 items-center justify-center rounded bg-panel2 text-[8px] font-semibold uppercase text-muted',
          className,
        )}
      >
        {id.slice(0, 1)}
      </span>
    )
  }
  return (
    <svg
      aria-hidden
      viewBox="0 0 24 24"
      fill="currentColor"
      className={cn('inline-block h-4 w-4 shrink-0', className)}
    >
      <path d={icon.path} />
    </svg>
  )
}

/** Where a task comes from: its platform's icon, or a checklist for local tasks. */
export function TaskSourceIcon({ provider, local, className }: { provider: string; local?: boolean; className?: string }) {
  return (
    <span title={local ? 'local' : provider} className="inline-flex shrink-0 text-muted">
      {local ? <ListTodo className={cn('h-3.5 w-3.5', className)} /> : <ProviderIcon id={provider} className={cn('h-3.5 w-3.5', className)} />}
    </span>
  )
}
