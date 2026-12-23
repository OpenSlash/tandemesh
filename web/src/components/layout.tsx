import { useWorkAlerts } from './work-overview'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  Inbox,
  ListTodo,
  BellRing,
  CalendarClock,
  Bot,
  Plug,
  Search,
  Settings2,
  Monitor,
  Command,
  ChevronDown,
  ChevronRight,
  Pin,
  PinOff,
  Sparkles,
  Bell,
  MessageSquare,
  LayoutDashboard,
  ScrollText,
  ChartColumn,
  MoreHorizontal,
  Menu,
  Plus,
} from 'lucide-react'
import { PRODUCT_NAME } from '../lib/brand'
import { cn } from '../lib/utils'
import { api } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import CommandPalette from './command-palette'
import { AppTopbar, isDesktopRuntime, isMacPlatform } from './app-topbar'
import { AssistantPanel } from './assistant-panel'
import { onAskAssistant } from '../lib/assistant'
import { Dialog, DialogContent } from './ui/dialog'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { ITERATIONS } from '../lib/features'

interface NavEntry {
  to: string
  label: string
  icon: typeof Activity
  badge?: number
  /** Something new, without saying how much. */
  dot?: boolean
  also?: string[]
  onClick?: () => void
}

// current is false for a workspace other than the selected one: workspace
// routes are shared, so only the selected workspace may show them as active.
function NavItem({ to, label, icon: Icon, badge, onClick, also, current = true }: NavEntry & { current?: boolean }) {
  const location = useLocation()
  const globalScope = location.search.includes('scope=all')
  // also lists sections shown as tabs of this item, e.g. groups under agents.
  const alias = also?.some((prefix) => location.pathname === prefix || location.pathname.startsWith(prefix + '/')) ?? false
  return (
    <NavLink
      to={to}
      onClick={onClick}
      className={({ isActive }) =>
        cn(
          'flex h-8 items-center gap-2 rounded-md px-2 text-[13px] text-muted transition-colors',
          (isActive || alias) && !globalScope && current ? 'bg-panel2 text-fg' : 'hover:bg-panel2/60 hover:text-fg',
        )
      }
    >
      <Icon className="h-4 w-4" />
      {label}
      {badge !== undefined && badge > 0 && (
        <span className="ml-auto rounded-full bg-fg px-1.5 text-[9.5px] font-medium leading-4 text-bg">
          {badge > 99 ? '99+' : badge}
        </span>
      )}
    </NavLink>
  )
}

function GlobalItem({ to, label, icon: Icon, badge, dot, also }: NavEntry) {
  const location = useLocation()
  const [path, query] = to.split('?')
  const alias = also?.includes(location.pathname) ?? false
  const active =
    (location.pathname === path || alias) &&
    (alias || (query ? location.search === `?${query}` : location.search === ''))
  return (
    <NavLink
      to={to}
      className={cn(
        'flex h-8 items-center gap-2 rounded-md px-2 text-[13px] text-muted transition-colors',
        active ? 'bg-panel2 text-fg' : 'hover:bg-panel2/60 hover:text-fg',
      )}
    >
      <Icon className="h-4 w-4" />
      {label}
      {badge !== undefined && badge > 0 && (
        <span className="ml-auto rounded-full bg-fg px-1.5 text-[9.5px] font-medium leading-4 text-bg">
          {badge > 99 ? '99+' : badge}
        </span>
      )}
      {dot && <span className="ml-auto mr-1.5 h-1.5 w-1.5 rounded-full bg-fg" />}
    </NavLink>
  )
}

function WorkspaceMenu({ id }: { id: string }) {
  const { t } = useI18n()
  const { setWorkspaceId } = useWorkspace()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (event: MouseEvent) => {
      if (ref.current && !ref.current.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  return (
    <div ref={ref} className="relative shrink-0">
      <button
        title={t('workspaceSettings.menu')}
        aria-label={t('workspaceSettings.menu')}
        onClick={() => setOpen((value) => !value)}
        className="flex h-7 w-6 items-center justify-center rounded text-muted hover:bg-panel2 hover:text-fg"
      >
        <MoreHorizontal className="h-3.5 w-3.5" />
      </button>
      {open && (
        <div className="absolute right-0 top-7 z-50 w-44 rounded-md border border-line bg-panel p-1 shadow-lg">
          <Link
            to={`/workspaces/${id}/settings`}
            onClick={() => {
              setOpen(false)
              setWorkspaceId(id)
            }}
            className="flex h-8 items-center gap-2 rounded px-2 text-[12px] text-muted hover:bg-panel2 hover:text-fg"
          >
            <Settings2 className="h-3.5 w-3.5" />
            {t('workspaceSettings.menu')}
          </Link>
        </div>
      )}
    </div>
  )
}

function SidebarSection({
  id,
  title,
  defaultOpen = false,
  children,
}: {
  id: string
  title: string
  defaultOpen?: boolean
  children: ReactNode
}) {
  const { t } = useI18n()
  const openKey = `tandemesh.sidebar.${id}.open`
  const pinKey = `tandemesh.sidebar.${id}.pinned`
  const [open, setOpen] = useState(() => {
    const stored = window.localStorage.getItem(openKey)
    return stored === null ? defaultOpen : stored === '1'
  })
  const [pinned, setPinned] = useState(() => window.localStorage.getItem(pinKey) === '1')
  const visible = pinned || open

  const toggleOpen = () => {
    if (pinned) return
    const next = !open
    setOpen(next)
    window.localStorage.setItem(openKey, next ? '1' : '0')
  }
  const togglePinned = () => {
    const next = !pinned
    setPinned(next)
    window.localStorage.setItem(pinKey, next ? '1' : '0')
    if (next) {
      setOpen(true)
      window.localStorage.setItem(openKey, '1')
    }
  }

  return (
    <div className="flex flex-col gap-0.5">
      <div className="group flex h-6 items-center gap-1 px-2">
        <button
          type="button"
          onClick={toggleOpen}
          disabled={pinned}
          className="flex min-w-0 flex-1 items-center gap-1 text-left text-[10.5px] uppercase tracking-wider text-muted/70 hover:text-fg disabled:cursor-default"
        >
          {visible ? <ChevronDown className="h-3 w-3 shrink-0" /> : <ChevronRight className="h-3 w-3 shrink-0" />}
          <span className="truncate">{title}</span>
        </button>
        <button
          type="button"
          onClick={togglePinned}
          title={pinned ? t('shell.unpinSection') : t('shell.pinSection')}
          aria-label={pinned ? t('shell.unpinSection') : t('shell.pinSection')}
          className={cn('shrink-0 text-muted/50 hover:text-fg', pinned && 'text-fg')}
        >
          {pinned ? <Pin className="h-3 w-3" /> : <PinOff className="h-3 w-3" />}
        </button>
      </div>
      {visible && <div className="flex flex-col gap-0.5">{children}</div>}
    </div>
  )
}

function PinnableNavList({
  id,
  items,
  defaultPinned,
  onNavigate,
  upward = false,
  current = true,
}: {
  id: string
  items: NavEntry[]
  defaultPinned: string[]
  onNavigate?: () => void
  upward?: boolean
  current?: boolean
}) {
  const { t } = useI18n()
  const storageKey = `tandemesh.sidebar.pinned.${id}`
  const [pinned, setPinned] = useState<string[]>(() => {
    try {
      const stored = window.localStorage.getItem(storageKey)
      if (stored) return JSON.parse(stored) as string[]
    } catch {
      // ignore malformed storage
    }
    return defaultPinned
  })
  const [open, setOpen] = useState(false)
  const menuRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])
  const visible = items.filter((item) => pinned.includes(item.to))
  const hidden = items.filter((item) => !pinned.includes(item.to))

  const togglePinned = (to: string) => {
    const next = pinned.includes(to) ? pinned.filter((entry) => entry !== to) : [...pinned, to]
    setPinned(next)
    window.localStorage.setItem(storageKey, JSON.stringify(next))
  }

  if (items.length === 0) return null

  return (
    <div className="relative flex flex-col gap-0.5">
      {visible.map((item) => (
        <NavItem key={item.to} {...item} onClick={onNavigate} current={current} />
      ))}
      {hidden.length > 0 && (
        <div ref={menuRef} className="relative">
          <button
            type="button"
            onClick={() => setOpen((value) => !value)}
            className="flex h-7 w-full items-center gap-2 rounded-md px-2 text-[12.5px] text-muted hover:bg-panel2/50 hover:text-fg"
          >
            <MoreHorizontal className="h-3.5 w-3.5 shrink-0" />
            <span>{t('shell.more')}</span>
            <span className="ml-auto text-[10px] text-muted/60">{hidden.length}</span>
          </button>
          {open && (
            <div
              className={cn(
                'absolute left-0 z-40 w-[230px] rounded-lg border border-line bg-panel p-1.5 shadow-lg',
                upward ? 'bottom-full mb-1' : 'top-full mt-1',
              )}
            >
              {items.map((item) => {
                const Icon = item.icon
                const isPinned = pinned.includes(item.to)
                return (
                  <div key={item.to} className="flex items-center gap-1 rounded-md px-1 hover:bg-panel2/70">
                    <Link
                      to={item.to}
                      onClick={() => {
                        setOpen(false)
                        onNavigate?.()
                      }}
                      className="flex min-w-0 flex-1 items-center gap-2 py-1.5 text-left text-[12px] text-fg/85"
                    >
                      <Icon className="h-3.5 w-3.5 shrink-0 text-muted" />
                      <span className="truncate">{item.label}</span>
                    </Link>
                    <button
                      type="button"
                      title={isPinned ? t('shell.unpinItem') : t('shell.pinItem')}
                      aria-label={isPinned ? t('shell.unpinItem') : t('shell.pinItem')}
                      onClick={() => togglePinned(item.to)}
                      className={cn('shrink-0 p-1 text-muted/50 hover:text-fg', isPinned && 'text-fg')}
                    >
                      {isPinned ? <Pin className="h-3 w-3" /> : <PinOff className="h-3 w-3" />}
                    </button>
                  </div>
                )
              })}
            </div>
          )}
        </div>
      )}
    </div>
  )
}

export default function Layout() {
  const location = useLocation()
  const popout = new URLSearchParams(location.search).get('popout') === '1'
  const {
    workspaceId,
    setWorkspaceId,
    workspaces,
    workspaceMode,
  } = useWorkspace()
  const { t } = useI18n()
  const desktop = isDesktopRuntime()
  const qc = useQueryClient()
  const [searchOpen, setSearchOpen] = useState(false)
  const navigate = useNavigate()
  const [assistantOpen, setAssistantOpen] = useState(false)
  const [assistantDraft, setAssistantDraft] = useState<{ text: string }>()
  useEffect(
    () =>
      onAskAssistant((text) => {
        setAssistantDraft({ text })
        setAssistantOpen(true)
      }),
    [],
  )
  const [createOpen, setCreateOpen] = useState(false)
  const [newWorkspaceName, setNewWorkspaceName] = useState('')
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({})
  const createWorkspace = useMutation({
    mutationFn: () => api.createWorkspace({ name: newWorkspaceName.trim() }),
    onSuccess: (workspace) => {
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
      setWorkspaceId(workspace.id)
      setCreateOpen(false)
      setNewWorkspaceName('')
    },
  })
  const [mobileNav, setMobileNav] = useState(false)
  useEffect(() => {
    setOpenGroups((prev) => ({ ...prev, [workspaceId]: true }))
  }, [workspaceId])
  useEffect(() => {
    setMobileNav(false)
  }, [location.pathname])
  const toggleGroup = (id: string) => {
    setOpenGroups((prev) => ({ ...prev, [id]: !(prev[id] ?? id === workspaceId) }))
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setSearchOpen((open) => !open)
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'j') {
        e.preventDefault()
        setAssistantOpen((open) => !open)
      }
      const step = e.metaKey && !e.shiftKey ? { '[': -1, ']': 1 }[e.key] : e.altKey && !e.metaKey && !e.ctrlKey && !isMacPlatform() ? { ArrowLeft: -1, ArrowRight: 1 }[e.key] : undefined
      if (isDesktopRuntime() && step) {
        e.preventDefault()
        navigate(step)
      }
      // The desktop app is not a browser: reloading drops the page state
      // and shows a blank window while the plane answers again.
      if (isDesktopRuntime() && (e.key === 'F5' || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'r'))) {
        e.preventDefault()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [navigate])

  // Counts what My tasks opens on: the tasks assigned to you.
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const myName = me?.name || 'me'
  const { data: inboxCounts } = useQuery({
    queryKey: ['inbox-tasks', 'all', 'counts', myName],
    queryFn: () => api.inboxCounts('all', myName),
    refetchInterval: 30000,
  })
  const unreadAll = inboxCounts?.unread ?? 0
  const { data: attention } = useQuery({
    queryKey: ['attention', 'all', 'mine'],
    queryFn: () => api.attention('all', true),
    refetchIntervalInBackground: true,
    refetchInterval: 15000,
  })
  useWorkAlerts(attention?.items)
  const needsYou = attention?.items.length ?? 0
  const { data: notifications } = useQuery({
    queryKey: ['notifications', 'all', 'unread'],
    queryFn: () => api.notifications('all', { unread: true, limit: 1 }),
    refetchInterval: 30000,
  })
  const unreadNotifications = Boolean(notifications?.notifications.length)
  const { data: capabilities } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities })
  const { data: desktopUpdate } = useQuery({
    queryKey: ['desktop-update'],
    queryFn: desktopApi.checkUpdate,
    enabled: desktop,
    retry: false,
    staleTime: 60 * 60 * 1000,
    refetchInterval: 6 * 60 * 60 * 1000,
  })

  const globalNav: NavEntry[] = [
    { to: '/machines', label: t('nav.machines'), icon: Monitor },
    { to: '/skills', label: t('nav.skills'), icon: Sparkles },
    { to: '/providers', label: t('nav.providers'), icon: Plug },
    { to: '/audit', label: t('nav.audit'), icon: ScrollText },
    { to: '/settings', label: t('nav.settings'), icon: Settings2 },
  ]

  if (popout) {
    return (
      <div className="h-screen overflow-clip bg-bg">
        <Outlet />
      </div>
    )
  }

  // The frame clips rather than hides its overflow: a hidden box can still be
  // scrolled by focus or scrollIntoView, which pushes the top bar and the
  // sidebar out of the window. Only the content area scrolls.
  return (
    <div className="flex h-screen flex-col overflow-clip">
      <AppTopbar
        onSearch={() => setSearchOpen(true)}
        onAssistant={() => setAssistantOpen((open) => !open)}
        assistantOpen={assistantOpen}
        workspaces={workspaces.map((workspace) => ({ id: workspace.id, name: workspace.name }))}
        workspaceId={workspaceId}
        workspaceMode={workspaceMode}
        onWorkspace={setWorkspaceId}
      />
      <div className="flex min-h-0 flex-1 overflow-clip">
      <div
        onClick={() => setMobileNav(false)}
        className={cn('fixed inset-0 z-40 bg-black/50 md:hidden', mobileNav ? 'block' : 'hidden')}
      />
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex w-[236px] shrink-0 flex-col overflow-y-auto border-r border-line bg-panel transition-transform md:static md:z-auto md:translate-x-0',
          mobileNav ? 'translate-x-0' : '-translate-x-full',
        )}
      >
        <div className={cn('flex h-12 items-center gap-2 px-4 desktop-sidebar-hide', desktop && 'hidden')}>
          <div className="flex h-5 w-5 items-center justify-center rounded bg-fg text-[11px] font-bold text-bg">
            O
          </div>
          <span className="truncate text-[13px] font-semibold tracking-tight">{PRODUCT_NAME}</span>
        </div>

        <div className="flex flex-col gap-1.5 px-3 pb-1">
          <div className="mt-1 flex flex-col gap-0.5">
            <div className="px-2 text-[10.5px] uppercase tracking-wider text-muted/70">
              {t('shell.personal')}
            </div>
            <GlobalItem
              to="/inbox"
              label={t('nav.myWork')}
              icon={Inbox}
              badge={unreadAll}
              also={['/my-tasks']}
            />
            <GlobalItem
              to="/runs?scope=all&filter=attention"
              label={t('nav.needsYou')}
              icon={BellRing}
              badge={needsYou}
            />
            <GlobalItem
              to="/notifications"
              label={t('nav.notifications')}
              icon={Bell}
              dot={unreadNotifications}
            />
          </div>

          <div className="mt-2 flex flex-col gap-0.5">
            <div className="px-2 text-[10.5px] uppercase tracking-wider text-muted/70">
              {t('shell.allWorkspaces')}
            </div>
            <GlobalItem to="/tasks?scope=all" label={t('nav.tasks')} icon={ListTodo} />
            <GlobalItem to="/conversations" label={t('nav.direct')} icon={MessageSquare} />
            <GlobalItem to="/assistant" label={t('nav.assistant')} icon={Sparkles} />
            <PinnableNavList
              id="globalMore"
              defaultPinned={['/dashboard']}
              items={[
                { to: '/dashboard', label: t('nav.agentDashboard'), icon: LayoutDashboard },
                { to: '/runs?scope=all', label: t('nav.runs'), icon: Activity },
                { to: '/agents?scope=all', label: t('nav.agents'), icon: Bot },
                { to: '/usage?scope=all', label: t('nav.usage'), icon: ChartColumn },
              ]}
            />
          </div>

          {/* The list below names every workspace already. */}
          {workspaceMode === 'select' && (
            <div className="mt-3 border-t border-line pt-2">
              <div className="flex h-7 items-center gap-1 px-2">
                <span className="min-w-0 flex-1 truncate text-[10.5px] uppercase tracking-wider text-muted/70">
                  {workspaces.find((workspace) => workspace.id === workspaceId)?.name ?? t('shell.workspaces')}
                </span>
                <WorkspaceMenu id={workspaceId} />
              </div>
            </div>
          )}

          <div className={cn('flex items-center justify-between px-0.5 desktop-sidebar-hide', desktop && 'hidden')}>
            <span className="text-[10.5px] uppercase tracking-wider text-muted/70">
              {t('shell.workspaces')}
            </span>
            <div className="flex items-center gap-1">
              <button
                title={t('shell.newWorkspace')}
                aria-label={t('shell.newWorkspace')}
                onClick={() => setCreateOpen(true)}
                className="text-muted hover:text-fg"
              >
                <Plus className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>

          {workspaceMode === 'select' ? (
            <div className="flex items-center gap-1 desktop-sidebar-hide">
              <Select
                size="sm"
                className="min-w-0 flex-1 max-w-none"
                value={workspaceId}
                onChange={setWorkspaceId}
                title={t('shell.workspaces')}
              >
                {workspaces.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </Select>
              <WorkspaceMenu id={workspaceId} />
            </div>
          ) : (
            <div className="flex flex-col gap-0.5">
              {workspaces.map((w) => {
                const active = w.id === workspaceId
                const open = openGroups[w.id] ?? active
                return (
                  <div key={w.id}>
                    <div className="flex items-center gap-0.5">
                      <button
                        onClick={() => {
                          toggleGroup(w.id)
                          if (!open) setWorkspaceId(w.id)
                        }}
                        className={cn(
                          'flex h-7 min-w-0 flex-1 items-center gap-1.5 rounded-md px-1 text-[12.5px]',
                          active ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/50 hover:text-fg',
                        )}
                      >
                        {open ? (
                          <ChevronDown className="h-3.5 w-3.5 shrink-0" />
                        ) : (
                          <ChevronRight className="h-3.5 w-3.5 shrink-0" />
                        )}
                        <span className="text-muted/70">·</span>
                        <span className="truncate">{w.name}</span>
                      </button>
                      <WorkspaceMenu id={w.id} />
                    </div>
                    {open && (
                      <div className="ml-3 border-l border-line2 pl-1">
                        <WorkspaceNav current={active} onNavigate={() => setWorkspaceId(w.id)} />
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}

        </div>

        {workspaceMode === 'select' && (
          <WorkspaceNav />
        )}

        <div className="mt-auto border-t border-line pt-2">
          <div className="px-2">
            <PinnableNavList
              id="system"
              upward
              defaultPinned={['/machines', '/skills', '/settings']}
              items={globalNav.filter((item) => item.to !== '/audit' || capabilities?.profile === 'public')}
            />
          </div>
          <div className="flex items-center gap-2 px-4 py-3 text-[11px] text-muted">
            <Command className="h-3.5 w-3.5" />
            <span>{__APP_VERSION__}</span>
            {desktopUpdate?.available && (
              <Link to="/settings/about" className="ml-auto rounded bg-accent/15 px-1.5 py-0.5 text-[10px] text-accent2 hover:bg-accent/25">
                {t('shell.updateAvailable', { version: desktopUpdate.available })}
              </Link>
            )}
          </div>
        </div>
      </aside>

      <main className="min-h-0 min-w-0 flex-1 overflow-y-auto">
        <div className="sticky top-0 z-30 flex h-11 items-center gap-2 border-b border-line bg-bg px-3 md:hidden">
          <button onClick={() => setMobileNav(true)} className="text-muted hover:text-fg" aria-label={t('shell.openNav')}>
            <Menu className="h-5 w-5" />
          </button>
          <span className="text-[13px] font-semibold tracking-tight">{PRODUCT_NAME}</span>
          <button onClick={() => setSearchOpen(true)} className="ml-auto text-muted hover:text-fg" aria-label={t('shell.search')}>
            <Search className="h-4 w-4" />
          </button>
        </div>
        <Outlet />
      </main>
      {assistantOpen && (
        <AssistantPanel
          draft={assistantDraft}
          onClose={() => {
            setAssistantOpen(false)
            setAssistantDraft(undefined)
          }}
        />
      )}
      <CommandPalette open={searchOpen} onOpenChange={setSearchOpen} />
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent title={t('shell.newWorkspace')} description={t('shell.newWorkspaceHint')}>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (newWorkspaceName.trim()) createWorkspace.mutate()
            }}
          >
            <Input
              autoFocus
              value={newWorkspaceName}
              maxLength={80}
              placeholder={t('shell.workspaceName')}
              onChange={(e) => setNewWorkspaceName(e.target.value)}
            />
            {createWorkspace.isError && (
              <p className="text-[11px] text-err">{createWorkspace.error.message}</p>
            )}
            <div className="flex justify-end">
              <Button
                type="submit"
                variant="primary"
                disabled={!newWorkspaceName.trim() || createWorkspace.isPending}
              >
                {t('common.create')}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
      </div>
    </div>
  )
}

function WorkspaceNav({ onNavigate, current = true }: { onNavigate?: () => void; current?: boolean }) {
  const { t } = useI18n()
  return (
    <div className="mt-1 flex flex-col gap-0.5 px-2">
      <PinnableNavList
        id="workspace"
        defaultPinned={['/tasks', '/agents']}
        onNavigate={onNavigate}
        current={current}
        items={[
          { to: '/tasks', label: t('nav.tasks'), icon: ListTodo },
          ...(ITERATIONS ? [{ to: '/iterations', label: t('nav.iterations'), icon: CalendarClock }] : []),
          { to: '/agents', label: t('nav.agents'), icon: Bot, also: ['/groups'] },
          { to: '/automations', label: t('nav.automations'), icon: Activity },
          { to: '/usage', label: t('nav.usage'), icon: ChartColumn },
          { to: '/runs', label: t('nav.runs'), icon: Activity },
        ]}
      />
    </div>
  )
}
