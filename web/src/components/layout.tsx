import { useWorkAlerts } from './work-overview'
import { Link, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  BookOpen,
  Bot,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  Command,
  Inbox,
  ListTodo,
  Menu,
  MessageSquare,
  Monitor,
  MoreHorizontal,
  Plug,
  Plus,
  ScrollText,
  Search,
  Settings2,
  Sparkles,
  Zap,
  UsersRound,
} from 'lucide-react'
import { PRODUCT_NAME } from '../lib/brand'
import { cn } from '../lib/utils'
import { api } from '../lib/api'
import { desktopApi } from '../lib/desktop'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import CommandPalette from './command-palette'
import { AppTopbar, isDesktopRuntime, isMacPlatform } from './app-topbar'
import { planeName, useSharedWorkspaces } from './shared-workspaces'
import { AssistantPanel } from './assistant-panel'
import { onAskAssistant } from '../lib/assistant'
import { Dialog, DialogContent } from './ui/dialog'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { CountBadge } from './count-badge'
import { useInbox } from './page-tabs'
import { WorkspaceSelect } from './workspace-select'
import { ITERATIONS } from '../lib/features'

const SIDEBAR_HIDDEN = 'tandemesh.sidebar.hidden'

interface NavEntry {
  to: string
  label: string
  icon: typeof Activity
  badge?: number
  dot?: boolean
  /** Other pages it leads to, such as those behind its tabs. */
  also?: string[]
  onClick?: () => void
  /** False under a workspace that is not the one shown, whose pages have the same address. */
  current?: boolean
}

/** Workspaces other people share with this computer, once there are any. */
function SharedGroup() {
  const { t } = useI18n()
  const { data } = useSharedWorkspaces()
  if (!data?.items.length) return null
  return (
    <div className="mt-3 flex flex-col gap-0.5">
      <span className="px-2 pb-1 text-xs text-dim">{t('shared.withMe')}</span>
      {data.items.map((item) => <NavItem key={item.id} to={`/guest/${item.id}`} label={`${item.workspaceName} · ${planeName(item.plane)}`} icon={UsersRound} />)}
    </div>
  )
}

function NavItem({ to, label, icon: Icon, badge, dot, also = [], onClick, current = true }: NavEntry) {
  const { pathname } = useLocation()
  const active = current && [to, ...also].some((path) => pathname === path || pathname.startsWith(path + '/'))
  return (
    <Link
      to={to}
      onClick={onClick}
      aria-current={active ? 'page' : undefined}
      className={cn(
        'flex h-8 items-center gap-2 rounded-md px-2 text-base transition-colors',
        active ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/60 hover:text-fg',
      )}
    >
      <Icon className="h-4 w-4" />
      <span className="min-w-0 flex-1 truncate">{label}</span>
      <CountBadge count={badge} dot={dot} />
    </Link>
  )
}

function WorkspaceMenu({ id }: { id: string }) {
  const { t } = useI18n()
  const { setScope } = useWorkspace()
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
              setScope(id)
            }}
            className="flex h-8 items-center gap-2 rounded px-2 text-sm text-muted hover:bg-panel2 hover:text-fg"
          >
            <Settings2 className="h-3.5 w-3.5" />
            {t('workspaceSettings.menu')}
          </Link>
        </div>
      )}
    </div>
  )
}

/**
 * The list mode's workspaces: each folds open to its own pages, and going to
 * one shows that workspace. All of them together come first.
 */
function WorkspaceGroups({ pages }: { pages: NavEntry[] }) {
  const { t } = useI18n()
  const { scope, setScope, workspaces } = useWorkspace()
  const [toggled, setToggled] = useState<Record<string, boolean>>({})
  const groups = [...(workspaces.length > 1 ? [{ id: 'all', name: t('shell.allWorkspaces') }] : []), ...workspaces]
  return (
    <div className="flex flex-col gap-0.5">
      {groups.map(({ id, name }) => {
        const current = id === scope
        const open = toggled[id] ?? current
        const Chevron = open ? ChevronDown : ChevronRight
        return (
          <div key={id}>
            <div className="flex items-center gap-0.5">
              <button
                aria-expanded={open}
                onClick={() => {
                  // The one shown stays open when another is chosen.
                  setToggled((before) => ({ ...before, [scope]: before[scope] ?? true, [id]: !open }))
                  if (!open) setScope(id)
                }}
                className={cn(
                  'flex h-8 min-w-0 flex-1 items-center gap-2 rounded-md px-2 text-left text-base',
                  current ? 'text-fg' : 'text-muted hover:bg-panel2/60 hover:text-fg',
                )}
              >
                <Chevron className="h-4 w-4 shrink-0" />
                <span className="truncate">{name}</span>
              </button>
              {id !== 'all' && <WorkspaceMenu id={id} />}
            </div>
            {open && (
              <div className="ml-4 flex flex-col gap-0.5 border-l border-line2 pl-1.5">
                {pages
                  // Automations belong to one workspace each.
                  .filter((page) => id !== 'all' || page.to !== '/automations')
                  .map((page) => <NavItem key={page.to} {...page} current={current} onClick={() => setScope(id)} />)}
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

export default function Layout() {
  const location = useLocation()
  const popout = new URLSearchParams(location.search).get('popout') === '1'
  const {
    setScope,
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
  const createWorkspace = useMutation({
    mutationFn: () => api.createWorkspace({ name: newWorkspaceName.trim() }),
    onSuccess: (workspace) => {
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
      setScope(workspace.id)
      setCreateOpen(false)
      setNewWorkspaceName('')
    },
  })
  const [sidebarHidden, setSidebarHidden] = useState(() => localStorage.getItem(SIDEBAR_HIDDEN) === '1')
  useEffect(() => localStorage.setItem(SIDEBAR_HIDDEN, sidebarHidden ? '1' : '0'), [sidebarHidden])
  const [mobileNav, setMobileNav] = useState(false)
  useEffect(() => {
    setMobileNav(false)
  }, [location.pathname])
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
      // Ctrl+B belongs to the program in a terminal, tmux above all.
      const inTerminal = e.target instanceof Element && e.target.closest('.xterm')
      if ((isMacPlatform() ? e.metaKey && !e.ctrlKey : e.ctrlKey && !inTerminal) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'b') {
        e.preventDefault()
        setSidebarHidden((hidden) => !hidden)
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

  const inbox = useInbox()
  useWorkAlerts(inbox.attention)
  const { data: capabilities } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities })
  const { data: desktopUpdate } = useQuery({
    queryKey: ['desktop-update'],
    queryFn: desktopApi.checkUpdate,
    enabled: desktop,
    retry: false,
    staleTime: 60 * 60 * 1000,
    refetchInterval: 6 * 60 * 60 * 1000,
  })

  const listed = workspaceMode === 'list'
  const inboxEntry: NavEntry = {
    // Opens where something waits; decisions first.
    to: inbox.needsYou === 0 && inbox.unreadTasks > 0 ? '/inbox' : '/needs-you',
    label: t('nav.inbox'),
    icon: Inbox,
    badge: inbox.needsYou + inbox.unreadTasks,
    dot: inbox.news,
    also: ['/needs-you', '/inbox', '/my-tasks', '/notifications'],
  }
  const tasks: NavEntry = { to: '/tasks', label: t('nav.tasks'), icon: ListTodo }
  const personal: NavEntry[] = [
    inboxEntry,
    // In the list, tasks are under their workspace.
    ...(listed ? [] : [tasks]),
    { to: '/conversations', label: t('nav.direct'), icon: MessageSquare },
    { to: '/assistant', label: t('nav.assistant'), icon: Sparkles },
  ]
  const work: NavEntry[] = [
    { to: '/agents', label: t('nav.agents'), icon: Bot, also: ['/groups', '/dashboard', '/sessions', '/session-history'] },
    ...(ITERATIONS ? [{ to: '/iterations', label: t('nav.iterations'), icon: CalendarClock }] : []),
    { to: '/automations', label: t('nav.automations'), icon: Zap },
    { to: '/runs', label: t('nav.runsAndUsage'), icon: Activity, also: ['/usage'] },
  ]
  const system: NavEntry[] = [
    { to: '/machines', label: t('nav.machines'), icon: Monitor },
    { to: '/skills', label: t('nav.skills'), icon: BookOpen },
    { to: '/providers', label: t('nav.providers'), icon: Plug },
    ...(capabilities?.profile === 'public' ? [{ to: '/audit', label: t('nav.audit'), icon: ScrollText }] : []),
    { to: '/settings', label: t('nav.settings'), icon: Settings2, also: ['/workspace', '/workspaces'] },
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
        sidebarHidden={sidebarHidden}
        onSidebar={() => setSidebarHidden((hidden) => !hidden)}
        sidebarNews={inbox.needsYou + inbox.unreadTasks > 0 || inbox.news}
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
          'fixed inset-y-0 left-0 z-50 flex w-[236px] shrink-0 flex-col border-r border-line bg-panel transition-transform md:static md:z-auto md:translate-x-0',
          mobileNav ? 'translate-x-0' : '-translate-x-full',
          sidebarHidden && 'md:hidden',
        )}
      >
        <div className={cn('flex h-12 items-center gap-2 px-4 desktop-sidebar-hide', desktop && 'hidden')}>
          <div className="flex h-5 w-5 items-center justify-center rounded bg-fg text-xs font-bold text-bg">
            O
          </div>
          <span className="truncate text-base font-semibold tracking-tight">{PRODUCT_NAME}</span>
        </div>

        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-3 py-3">
          <div className={cn('mb-3 desktop-sidebar-hide', desktop && 'hidden')}>
            <div className="mb-1 flex items-center justify-between px-0.5">
              <span className="text-xs uppercase tracking-wider text-dim">{t('shell.workspaces')}</span>
              <button
                title={t('shell.newWorkspace')}
                aria-label={t('shell.newWorkspace')}
                onClick={() => setCreateOpen(true)}
                className="text-muted hover:text-fg"
              >
                <Plus className="h-3.5 w-3.5" />
              </button>
            </div>
            {workspaceMode === 'select' && <div className="flex"><WorkspaceSelect /></div>}
          </div>
          <nav className="flex flex-col gap-0.5">
            {personal.map((entry) => <NavItem key={entry.label} {...entry} />)}
            <div className="my-2.5 border-t border-line" />
            {listed ? <WorkspaceGroups pages={[tasks, ...work]} /> : work.map((entry) => <NavItem key={entry.label} {...entry} />)}
            <SharedGroup />
          </nav>
        </div>

        {/* Always in reach, however long the list above. */}
        <div className="shrink-0 border-t border-line pt-3">
          <nav className="flex flex-col gap-0.5 px-3">
            {system.map((entry) => <NavItem key={entry.label} {...entry} />)}
          </nav>
          <div className="flex items-center gap-2 px-4 py-3 text-xs text-muted">
            <Command className="h-3.5 w-3.5" />
            <span>{__APP_VERSION__}</span>
            {desktopUpdate?.available && (
              <Link to="/settings/about" className="ml-auto rounded bg-accent/15 px-1.5 py-0.5 text-xs text-accent2 hover:bg-accent/25">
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
          <span className="text-base font-semibold tracking-tight">{PRODUCT_NAME}</span>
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
              <p className="text-xs text-err">{createWorkspace.error.message}</p>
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
