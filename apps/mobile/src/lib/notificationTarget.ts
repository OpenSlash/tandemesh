import type { RouteName } from './RouterContext'

const PAGES: [RegExp, RouteName][] = [
  [/^\/tasks\/([^/?#]+)/, 'TaskDetail'],
  [/^\/runs\/([^/?#]+)/, 'RunDetail'],
  [/^\/sessions\?(?:.*&)?session=([^&#]+)/, 'SessionDetail'],
  [/^\/conversations\?(?:.*&)?terminal=([^&#]+)/, 'Terminal'],
]

/** The page here for what a notification is about; its link is a path of the web console. */
export function notificationTarget(link?: string): { name: RouteName; id: string } | undefined {
  for (const [path, name] of PAGES) {
    const id = link?.match(path)?.[1]
    if (id) return { name, id: decodeURIComponent(id) }
  }
  return undefined
}
