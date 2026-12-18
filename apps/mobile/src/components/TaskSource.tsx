import { useEffect, useState } from 'react'
import { TandemeshClient } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'

// What did not come from a platform: made in Tandemesh, by a person or by itself.
const OWN: Record<string, TranslationKey> = {
  local: 'tasks.typeLocal',
  manual: 'tasks.sourceManual',
  automation: 'tasks.sourceAutomation',
}

// As the web names them when the plane has not said.
const KNOWN: Record<string, string> = {
  github: 'GitHub',
  gitlab: 'GitLab',
  gitea: 'Gitea / Forgejo',
  gitee: 'Gitee',
  jira: 'Jira',
  linear: 'Linear',
  plane: 'Plane',
  notion: 'Notion',
  outline: 'Outline',
  outlook: 'Outlook',
  slack: 'Slack',
  feishu: 'Feishu',
  discord: 'Discord',
  telegram: 'Telegram',
}

let cached: Record<string, string> | null = null

/** Names where work comes from, as its platform calls itself (the web's useSourceName). */
export function useSourceName(): (source?: string) => string {
  const { t } = useI18n()
  const { host, token } = useSession()
  const [names, setNames] = useState<Record<string, string>>(cached ?? {})
  useEffect(() => {
    if (cached) return
    let cancelled = false
    new TandemeshClient(host, token)
      .providers()
      .then((result) => {
        cached = Object.fromEntries(result.items.map((p) => [p.id, p.name]))
        if (!cancelled) setNames(cached)
      })
      .catch(() => {})
    return () => {
      cancelled = true
    }
  }, [host, token])
  return (source) => {
    const id = (source ?? '').toLowerCase()
    if (!id) return ''
    if (OWN[id]) return t(OWN[id])
    return names[id] ?? KNOWN[id] ?? id.charAt(0).toUpperCase() + id.slice(1)
  }
}

export function isLocalTask(task: { origin?: string; provider?: string }) {
  return task.origin === 'local' || task.provider === 'local'
}
