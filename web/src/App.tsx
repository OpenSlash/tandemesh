import { useEffect, useState } from 'react'
import { Route, Routes, Navigate, useLocation } from 'react-router-dom'
import { WorkspaceProvider } from './lib/workspace'
import { I18nProvider, useI18n } from './lib/i18n'
import Layout from './components/layout'
import InboxPage from './pages/inbox'
import MyTasksPage from './pages/my-tasks'
import NeedsYouPage from './pages/needs-you'
import TasksPage from './pages/tasks'
import TaskDetailPage from './pages/task-detail'
import RunsPage from './pages/runs'
import RunDetailPage from './pages/run-detail'
import AutomationsPage from './pages/automations'
import UsagePage from './pages/usage'
import AgentsPage from './pages/agents'
import AgentInstructionsPage from './pages/agent-instructions'
import AgentDetailPage from './pages/agent-detail'
import ConversationsPage from './pages/conversations'
import { AssistantPage } from './pages/assistant'
import GroupsPage, { GroupDetailPage } from './pages/groups'
import WorkspacePage from './pages/workspace'
import WorkspaceSettingsPage from './pages/workspace-settings'
import IterationsPage from './pages/iterations'
import ProvidersPage from './pages/providers'
import SettingsLayout from './pages/settings'
import SettingsAppearancePage from './pages/settings-appearance'
import SettingsGeneralPage from './pages/settings-general'
import SettingsAccountPage from './pages/settings-account'
import SettingsMobilePage from './pages/settings-mobile'
import SettingsAboutPage from './pages/settings-about'
import ACPRegistryPage from './pages/acp-registry'
import SkillsPage from './pages/skills'
import MachinesPage from './pages/machines'
import MachineDetailPage from './pages/machine-detail'
import { DesktopAlertOpen } from './components/desktop-alerts'
import NotificationsPage from './pages/notifications'
import AgentDashboardPage from './pages/agent-dashboard'
import SessionHistoryPage from './pages/session-history'
import SessionDetailPage from './pages/session-detail'
import AuditLogPage from './pages/audit-log'
import SharedSessionPage from './pages/shared-session'
import SharedWorkspacePage, { SharedChatPage, SharedTaskPage } from './pages/shared-workspace'
import SettingsPlanePage from './pages/settings-plane'
import { PlaneOnboarding } from './components/plane-setup'
import { isDesktopRuntime } from './components/app-topbar'
import { Button } from './components/ui/button'
import { desktopApi, type DesktopPlane } from './lib/desktop'
import { setLocalHostName } from './lib/hosts'
import { UpdateProgress } from './components/update-progress'
import { AskHost } from './components/ui/ask'
import { ITERATIONS } from './lib/features'

/** Notifications link to a session this way. */
function SessionLink() {
  const session = new URLSearchParams(useLocation().search).get('session')
  return <Navigate to={session ? `/sessions/${session}` : '/agents'} replace />
}

export default function App() {
  const [auth, setAuth] = useState<'loading' | 'ok' | 'login'>('loading')
  // The desktop app asks where the plane runs before anything else; null
  // means a browser, or a shell without the plane endpoints.
  const [plane, setPlane] = useState<DesktopPlane | null | undefined>(isDesktopRuntime() ? undefined : null)

  useEffect(() => {
    fetch('/auth/me', { credentials: 'same-origin' })
      .then((resp) => setAuth(resp.ok ? 'ok' : 'login'))
      .catch(() => setAuth('login'))
    if (isDesktopRuntime()) {
      // The desktop app behaves like a native window: chrome is not
      // selectable. Set here, not at module load: on macOS window.wails
      // arrives only once the page has loaded.
      document.documentElement.dataset.desktop = ''
      desktopApi.plane().then(
        (p) => {
          setLocalHostName(p.hostname)
          setPlane(p)
        },
        () => setPlane(null),
      )
    }
  }, [])

  if (window.location.pathname.startsWith('/shared/')) {
    return (
      <I18nProvider>
        <Routes>
          <Route path="/shared/:token" element={<SharedSessionPage />} />
        </Routes>
      </I18nProvider>
    )
  }

  if (plane && !plane.configured) {
    return (
      <I18nProvider>
        <PlaneOnboarding />
      </I18nProvider>
    )
  }
  if (plane?.mode === 'remote' && plane.switchable && auth === 'login') {
    return (
      <I18nProvider>
        <PlaneOnboarding current={plane} error />
      </I18nProvider>
    )
  }

  if (auth === 'loading' || plane === undefined) {
    return (
      <I18nProvider>
        <LoadingScreen />
      </I18nProvider>
    )
  }
  if (auth === 'login') {
    return (
      <I18nProvider>
        {isDesktopRuntime() ? <PlaneUnreachable /> : <LoginScreen />}
      </I18nProvider>
    )
  }

  return (
    <I18nProvider>
      <WorkspaceProvider>
        <AskHost />
        <UpdateProgress />
        <DesktopAlertOpen />
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<Navigate to="/tasks" replace />} />
            <Route path="needs-you" element={<NeedsYouPage />} />
            <Route path="inbox" element={<InboxPage />} />
            <Route path="my-tasks" element={<MyTasksPage />} />
            <Route path="tasks" element={<TasksPage />} />
            <Route path="tasks/:id" element={<TaskDetailPage />} />
            <Route path="runs" element={<RunsPage />} />
            <Route path="runs/:id" element={<RunDetailPage />} />
            <Route path="dashboard" element={<AgentDashboardPage />} />
            <Route path="session-history" element={<SessionHistoryPage />} />
            <Route path="sessions" element={<SessionLink />} />
            <Route path="conversations" element={<ConversationsPage />} />
            <Route path="assistant" element={<AssistantPage />} />
            <Route path="sessions/:id" element={<SessionDetailPage />} />
            <Route path="audit" element={<AuditLogPage />} />
            <Route path="automations" element={<AutomationsPage />} />
            <Route path="usage" element={<UsagePage />} />
            <Route path="agents" element={<AgentsPage />} />
            <Route path="agents/instructions" element={<AgentInstructionsPage />} />
            <Route path="agents/:id" element={<AgentDetailPage />} />
            <Route path="groups" element={<GroupsPage />} />
            <Route path="groups/:id" element={<GroupDetailPage />} />
            <Route path="workspace" element={<WorkspacePage />} />
            <Route path="workspaces/:id/settings" element={<WorkspaceSettingsPage />} />
            <Route path="guest/:id" element={<SharedWorkspacePage />} />
            <Route path="guest/:id/tasks/:taskId" element={<SharedTaskPage />} />
            <Route path="guest/:id/chats/:chatId" element={<SharedChatPage />} />
            {ITERATIONS && <Route path="iterations" element={<IterationsPage />} />}
            <Route path="providers" element={<ProvidersPage />} />
            <Route path="skills" element={<SkillsPage />} />
            <Route path="machines" element={<MachinesPage />} />
            <Route path="machines/registry" element={<ACPRegistryPage />} />
            <Route path="machines/:id" element={<MachineDetailPage />} />
            <Route path="notifications" element={<NotificationsPage />} />
            <Route path="*" element={<Navigate to="/tasks" replace />} />
          </Route>
          <Route path="settings" element={<SettingsLayout />}>
            <Route index element={<Navigate to="appearance" replace />} />
            <Route path="general" element={<SettingsGeneralPage />} />
            <Route path="appearance" element={<SettingsAppearancePage />} />
            <Route path="account" element={<SettingsAccountPage />} />
            <Route path="plane" element={<SettingsPlanePage />} />
            <Route path="mobile" element={<SettingsMobilePage />} />
            <Route path="about" element={<SettingsAboutPage />} />
            <Route path="acp" element={<Navigate to="/machines/registry" replace />} />
          </Route>
        </Routes>
      </WorkspaceProvider>
    </I18nProvider>
  )
}

function LoadingScreen() {
  const { t } = useI18n()
  return (
    <div className="flex h-full items-center justify-center text-sm text-muted">
      {t('common.loading')}
    </div>
  )
}

/** The desktop app signs in by itself, so no answer means the plane is not there. */
function PlaneUnreachable() {
  const { t } = useI18n()
  return (
    <div className="flex h-full flex-col items-center justify-center gap-4 bg-bg">
      <h1 className="text-lg font-semibold">{t('plane.unreachableTitle')}</h1>
      <Button variant="primary" onClick={() => window.location.reload()}>{t('update.retry')}</Button>
    </div>
  )
}

function LoginScreen() {
  const { t } = useI18n()
  return (
    <div className="flex h-full items-center justify-center bg-bg">
      <div className="w-[320px] rounded-lg border border-line bg-panel/60 p-6 text-center">
        <div className="mx-auto flex h-8 w-8 items-center justify-center rounded bg-fg text-base font-bold text-bg">
          O
        </div>
        <h1 className="mt-3 text-lg font-semibold">{t('login.title')}</h1>
        <p className="mt-1 text-sm text-muted">{t('login.subtitle')}</p>
        <a
          href="/auth/login"
          className="mt-4 inline-flex h-8 w-full items-center justify-center rounded-md bg-action text-base font-medium text-action-fg hover:bg-action-hover"
        >
          {t('login.sso')}
        </a>
      </div>
    </div>
  )
}
