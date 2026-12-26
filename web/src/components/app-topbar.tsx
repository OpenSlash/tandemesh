import { useEffect, useState, type ReactNode } from 'react'
import { useLocation, useNavigate, useNavigationType } from 'react-router-dom'
import { ChevronLeft, ChevronRight, Minus, PanelLeft, Search, Sparkles, Square, X } from 'lucide-react'
import { Window } from '@wailsio/runtime'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import type { WorkspaceMode } from '../lib/workspace'
import { WorkspaceSelect } from './workspace-select'
import { RunningAgents } from './running-agents'
import { Button } from './ui/button'

export function isDesktopRuntime(): boolean {
  return typeof window !== 'undefined' && Boolean((window as unknown as { wails?: unknown }).wails)
}

export function isMacPlatform(): boolean {
  return typeof navigator !== 'undefined' && /Mac/i.test(navigator.userAgent)
}

const drag = { ['--wails-draggable' as string]: 'drag' }
const noDrag = { ['--wails-draggable' as string]: 'no-drag' }

function useDesktopShell() {
  const [desktop, setDesktop] = useState(false)

  useEffect(() => {
    const active = isDesktopRuntime()
    if (active) document.documentElement.dataset.desktop = '1'
    setDesktop(active)
  }, [])

  // macOS draws native traffic lights over the top-left corner of the window;
  // the frameless Windows shell needs caption buttons from the page instead.
  return { desktop, nativeControls: desktop && isMacPlatform() }
}

/** The top-left corner, clear of macOS's window buttons but with as much room for what follows. */
function Brand({ nativeControls, children }: { nativeControls: boolean; children?: ReactNode }) {
  return (
    <div className={`flex shrink-0 items-center gap-2 ${nativeControls ? 'w-[336px] pl-[80px] pr-4' : 'w-[272px] px-4'}`}>
      {children}
    </div>
  )
}

function WindowButtons() {
  const { t } = useI18n()
  return (
    <div className="flex h-full shrink-0 items-center">
      <button type="button" aria-label={t('shell.minimise')} className="flex h-full w-11 items-center justify-center text-muted hover:bg-panel2 hover:text-fg" style={noDrag} onClick={() => void Window.Minimise()}>
        <Minus className="h-3.5 w-3.5" />
      </button>
      <button type="button" aria-label={t('shell.maximise')} className="flex h-full w-11 items-center justify-center text-muted hover:bg-panel2 hover:text-fg" style={noDrag} onClick={() => void Window.Maximise()}>
        <Square className="h-3 w-3" />
      </button>
      <button type="button" aria-label={t('shell.close')} className="flex h-full w-11 items-center justify-center text-muted hover:bg-err hover:text-white" style={noDrag} onClick={() => void Window.Close()}>
        <X className="h-3.5 w-3.5" />
      </button>
    </div>
  )
}

/**
 * Window title bar for desktop pages rendered outside the main layout. It
 * keeps the window draggable and clear of the platform's window controls.
 */
export function DesktopTitleBar() {
  const { desktop, nativeControls } = useDesktopShell()
  if (!desktop) return null
  return (
    <div className="flex h-11 w-full shrink-0 select-none items-center border-b border-line bg-side" style={drag}>
      <Brand nativeControls={nativeControls} />
      <div className="flex-1" />
      {!nativeControls && <WindowButtons />}
    </div>
  )
}

/** Back and forward, which the desktop app has no browser to give. */
function HistoryButtons() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  // The router numbers the entries; the furthest one reached may be ahead.
  const index = (window.history.state as { idx?: number } | null)?.idx ?? 0
  const [last, setLast] = useState(index)
  const type = useNavigationType()
  useEffect(() => {
    // A new page drops what was ahead of it.
    setLast((before) => (type === 'PUSH' ? index : Math.max(before, index)))
  }, [location.key, type, index])
  const mac = isMacPlatform()
  const button = 'disabled:opacity-40'
  return (
    <div className="mr-2 flex shrink-0 gap-0.5" style={noDrag}>
      <Button size="icon" variant="ghost" className={button} disabled={index <= 0} onClick={() => navigate(-1)} title={`${t('shell.back')} (${mac ? '⌘[' : 'Alt+←'})`} aria-label={t('shell.back')}>
        <ChevronLeft className="h-4 w-4" />
      </Button>
      <Button size="icon" variant="ghost" className={button} disabled={index >= last} onClick={() => navigate(1)} title={`${t('shell.forward')} (${mac ? '⌘]' : 'Alt+→'})`} aria-label={t('shell.forward')}>
        <ChevronRight className="h-4 w-4" />
      </Button>
    </div>
  )
}

export function AppTopbar({
  sidebarHidden,
  onSidebar,
  sidebarNews,
  onSearch,
  onAssistant,
  assistantOpen,
  workspaces,
  workspaceId,
  workspaceMode,
  onWorkspace,
}: {
  sidebarHidden: boolean
  onSidebar: () => void
  /** Something waits in the sidebar, which matters while it is hidden. */
  sidebarNews: boolean
  onSearch: () => void
  onAssistant: () => void
  assistantOpen: boolean
  workspaces: { id: string; name: string }[]
  workspaceId: string
  workspaceMode: WorkspaceMode
  onWorkspace: (id: string) => void
}) {
  const { t } = useI18n()
  const { desktop, nativeControls } = useDesktopShell()
  const mac = isMacPlatform()
  const sidebarLabel = t(sidebarHidden ? 'shell.showSidebar' : 'shell.hideSidebar')

  return (
    <div
      className="relative z-50 hidden h-11 w-full shrink-0 select-none items-center border-b border-line bg-side md:flex"
      style={desktop ? drag : undefined}
    >
      <Brand nativeControls={nativeControls}>
        <Button
          size="icon"
          variant="ghost"
          onClick={onSidebar}
          title={`${sidebarLabel} (${mac ? '⌘B' : 'Ctrl B'})`}
          aria-label={sidebarLabel}
          aria-expanded={!sidebarHidden}
          style={desktop ? noDrag : undefined}
          className="relative"
        >
          <PanelLeft className="h-4 w-4" />
          {sidebarHidden && sidebarNews && (
            <span role="img" aria-label={t('nav.needsYou')} className="absolute right-0.5 top-0.5 h-1.5 w-1.5 rounded-full bg-accent" />
          )}
        </Button>
        {/* With every workspace listed in the sidebar there is nothing to switch here. */}
        {workspaceMode === 'select' && <WorkspaceSelect style={desktop ? noDrag : undefined} />}
        <RunningAgents
          workspaces={workspaces}
          workspaceId={workspaceId}
          onWorkspace={onWorkspace}
          style={desktop ? noDrag : undefined}
        />
      </Brand>

      <div className="flex min-w-0 flex-1 justify-center px-3">
        {desktop && <HistoryButtons />}
        <button
          type="button"
          onClick={onSearch}
          style={desktop ? noDrag : undefined}
          className="flex h-7 w-[420px] max-w-[42vw] items-center gap-2 rounded-md border border-line2 bg-panel px-3 text-sm text-muted hover:text-fg"
        >
          <Search className="h-3.5 w-3.5" />
          <span className="flex-1 text-left">{t('shell.search')}</span>
          <kbd className="rounded border border-line2 px-1 text-xs">{mac ? '⌘K' : 'Ctrl K'}</kbd>
        </button>
      </div>

      <Button
        size="sm"
        variant="ghost"
        onClick={onAssistant}
        title={`${t('assistant.title')} (${mac ? '⌘J' : 'Ctrl J'})`}
        style={desktop ? noDrag : undefined}
        className={cn('mr-2 px-2 text-sm font-normal', assistantOpen && 'bg-panel2 text-fg')}
      >
        <Sparkles className="h-3.5 w-3.5" />
        {t('assistant.title')}
      </Button>
      {desktop && !nativeControls && <WindowButtons />}
    </div>
  )
}
