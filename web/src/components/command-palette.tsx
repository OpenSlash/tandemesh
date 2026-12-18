import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Activity, ArrowRight, Layers, ListTodo, MessageSquare, Plus, Search, UsersRound } from 'lucide-react'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { recentTasks } from '../lib/recent'
import { cn, isComposing } from '../lib/utils'
import { useWorkspace } from '../lib/workspace'
import { AgentRuntimeIcon } from './agent-name'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { ITERATIONS } from '../lib/features'

interface Entry {
  id: string
  icon: ReactNode
  label: string
  /** Where it is, shown after the label. */
  hint?: string
  run: () => void
}

interface Section {
  title: string
  entries: Entry[]
}

const icon = 'h-3.5 w-3.5 shrink-0 text-muted'

/** The pages there are to go to. */
const PAGES = [
  ['/inbox', 'nav.myWork'],
  ['/runs?scope=all&filter=attention', 'nav.needsYou'],
  ['/notifications', 'nav.notifications'],
  ['/tasks', 'nav.tasks'],
  ['/conversations', 'nav.direct'],
  ['/assistant', 'nav.assistant'],
  ['/dashboard', 'nav.agentDashboard'],
  ['/agents', 'nav.agents'],
  ['/groups', 'page.groups'],
  ['/automations', 'nav.automations'],
  ['/runs', 'nav.runs'],
  ...(ITERATIONS ? [['/iterations', 'nav.iterations'] as const] : []),
  ['/documents', 'nav.documents'],
  ['/usage', 'nav.usage'],
  ['/machines', 'nav.machines'],
  ['/skills', 'nav.skills'],
  ['/providers', 'nav.providers'],
  ['/audit', 'nav.audit'],
  ['/settings', 'nav.settings'],
] as const

/** Offered before anything is typed; the others are found by name. */
const USUAL_PAGES = ['/tasks', '/agents', '/runs', '/machines', '/settings']

export default function CommandPalette({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useI18n()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title={t('shell.search')} description={t('palette.subtitle')} className="mt-[12vh] w-[600px]">
        <PaletteBody onClose={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function PaletteBody({ onClose }: { onClose: () => void }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { workspaceId, workspaces, setWorkspaceId } = useWorkspace()
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [active, setActive] = useState(0)
  const listRef = useRef<HTMLDivElement>(null)
  const listId = useId()

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(query.trim()), 200)
    return () => clearTimeout(timer)
  }, [query])

  const { data, isFetching, error } = useQuery({
    queryKey: ['search', 'all', debounced],
    queryFn: () => api.search(debounced, 'all'),
    enabled: debounced !== '',
    placeholderData: keepPreviousData,
  })

  const typed = query.trim().toLowerCase()
  const found = typed ? data : undefined
  const settled = debounced === query.trim() && !isFetching

  const go = (path: string, workspace?: string) => {
    if (workspace) setWorkspaceId(workspace)
    onClose()
    navigate(path)
  }
  // Only worth saying when there is more than one.
  const place = (id: string) => (workspaces.length > 1 ? workspaces.find((w) => w.id === id)?.name : undefined)
  // A group from elsewhere goes back to the list that has it.
  const groupPath = (id: string, workspace: string) => `/groups/${id}${workspace === workspaceId ? '' : '?scope=all'}`

  const named = (label: string) => label.toLowerCase().includes(typed)
  const commands: Entry[] = [
    { id: 'new-task', icon: <Plus className={icon} />, label: t('tasks.newTask'), run: () => go('/tasks?new=1') },
    { id: 'new-automation', icon: <Plus className={icon} />, label: t('automations.new'), run: () => go('/automations?new=1') },
    ...PAGES.filter(([path]) => typed || USUAL_PAGES.includes(path)).map(([path, key]) => ({
      id: path,
      icon: <ArrowRight className={icon} />,
      label: t('palette.goTo', { name: t(key) }),
      run: () => go(path),
    })),
  ].filter((entry) => named(entry.label))
  const task = ({ id, title, workspaceId: ws }: { id: string; title: string; workspaceId: string }, hint?: string): Entry => ({
    id: `task-${id}`,
    icon: <ListTodo className={icon} />,
    label: title,
    hint: [hint, place(ws)].filter(Boolean).join(' · '),
    run: () => go(`/tasks/${id}`),
  })
  const automation = (a: { id: string; workspaceId: string; name: string }): Entry => ({
    id: `automation-${a.id}`,
    icon: <Activity className={icon} />,
    label: a.name,
    hint: place(a.workspaceId),
    run: () => go(`/automations?edit=${a.id}`, a.workspaceId),
  })

  const sections: Section[] = [
    { title: t('palette.recent'), entries: typed ? [] : recentTasks().map((recent) => task(recent)) },
    { title: t('palette.commands'), entries: commands },
    {
      title: t('palette.workspaces'),
      entries: workspaces
        .filter((w) => w.id !== workspaceId && named(w.name))
        .map((w) => ({ id: w.id, icon: <Layers className={icon} />, label: w.name, run: () => go('/tasks', w.id) })),
    },
    {
      title: t('page.tasks'),
      // Some platforms number tasks with ids nobody reads.
      entries: (found?.tasks ?? []).map((item) => task(item, item.workId.length > 12 ? undefined : item.workId)),
    },
    {
      title: t('page.agents'),
      entries: (found?.agents ?? []).map((a) => ({
        id: a.id,
        icon: <AgentRuntimeIcon id={a.id} className={icon} />,
        label: a.name,
        hint: place(a.workspaceId),
        run: () => go(`/agents/${a.id}`),
      })),
    },
    {
      title: t('page.groups'),
      entries: (found?.groups ?? []).map((g) => ({
        id: g.id,
        icon: <UsersRound className={icon} />,
        label: g.name,
        hint: place(g.workspaceId),
        run: () => go(groupPath(g.id, g.workspaceId)),
      })),
    },
    {
      title: t('nav.direct'),
      entries: (found?.conversations ?? []).map((c) => ({
        id: c.id,
        icon: <MessageSquare className={icon} />,
        label: c.title,
        hint: place(c.workspaceId),
        run: () => go(`/conversations?conversation=${c.id}`),
      })),
    },
    {
      title: t('page.automations'),
      entries: [...(found?.automations ?? []), ...(found?.rules ?? []).map((r) => ({ ...r, name: r.name || r.instance }))].map(automation),
    },
  ].filter((section) => section.entries.length > 0)
  const entries = sections.flatMap((section) => section.entries)
  const current = Math.min(active, entries.length - 1)

  useEffect(() => {
    listRef.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [current])

  const onKeyDown = (e: KeyboardEvent) => {
    // While an input method is composing, these keys are its own.
    if (isComposing(e)) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (entries.length) setActive((current + (e.key === 'ArrowDown' ? 1 : entries.length - 1)) % entries.length)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      entries[current]?.run()
    }
  }

  let index = -1
  return (
    <>
      <div className="flex items-center gap-2">
        <Search className="h-3.5 w-3.5 text-muted" />
        <Input
          autoFocus
          value={query}
          role="combobox"
          aria-expanded
          aria-controls={listId}
          aria-activedescendant={entries.length ? `${listId}-${current}` : undefined}
          onChange={(e) => {
            setQuery(e.target.value)
            setActive(0)
            if (listRef.current) listRef.current.scrollTop = 0
          }}
          onKeyDown={onKeyDown}
          placeholder={t('palette.placeholder')}
        />
      </div>

      <div ref={listRef} id={listId} role="listbox" className="mt-3 max-h-[52vh] space-y-3 overflow-y-auto">
        {sections.map((section) => (
          <section key={section.title} role="group" aria-label={section.title}>
            <h3 className="px-2 text-[10.5px] uppercase tracking-wider text-muted/70">{section.title}</h3>
            {section.entries.map((entry) => {
              index += 1
              const at = index
              return (
                <button
                  key={entry.id}
                  id={`${listId}-${at}`}
                  type="button"
                  role="option"
                  aria-selected={at === current}
                  tabIndex={-1}
                  onMouseMove={() => setActive(at)}
                  onClick={entry.run}
                  className={cn('mt-0.5 flex w-full items-center gap-2 rounded px-2 py-1.5 text-left', at === current && 'bg-panel2')}
                >
                  {entry.icon}
                  <span className="min-w-0 flex-1 truncate text-[12.5px]">{entry.label}</span>
                  {entry.hint && <span className="max-w-[40%] shrink-0 truncate text-[10.5px] text-muted">{entry.hint}</span>}
                </button>
              )
            })}
          </section>
        ))}
        {typed && !settled && entries.length === 0 && <p className="py-6 text-center text-[12px] text-muted">{t('palette.searching')}</p>}
        {typed && settled && error && <p className="px-2 text-[12px] text-err">{String(error.message)}</p>}
        {typed && settled && !error && entries.length === 0 && (
          <p className="py-6 text-center text-[12px] text-muted">{t('palette.noMatches')}</p>
        )}
      </div>
    </>
  )
}
