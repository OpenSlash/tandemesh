import { Link, NavLink, Outlet } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Info, Monitor, Palette, Server, Settings2, SlidersHorizontal, Smartphone, UserRound } from 'lucide-react'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { DesktopTitleBar, isDesktopRuntime } from '../components/app-topbar'
import { systemAlertsSupported } from '../components/work-overview'

const groups = [
  {
    labelKey: 'settings.group.preferences',
    items: [
      { to: '/settings/general', labelKey: 'settings.general', icon: SlidersHorizontal },
      { to: '/settings/appearance', labelKey: 'settings.appearance', icon: Palette },
      { to: '/settings/account', labelKey: 'settings.account', icon: UserRound },
      { to: '/settings/plane', labelKey: 'settings.plane', icon: Server },
      { to: '/settings/mobile', labelKey: 'settings.mobile', icon: Smartphone },
      { to: '/settings/about', labelKey: 'settings.about', icon: Info },
    ],
  },
] as const

export default function SettingsLayout() {
  const { t } = useI18n()
  const { data: capabilities } = useQuery({ queryKey: ['capabilities'], queryFn: api.capabilities })
  // A personal plane signs no one in: there is no account to show.
  const personal = !capabilities || capabilities.authMode === 'none'

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-bg">
      <DesktopTitleBar />
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <aside className="flex w-[236px] shrink-0 flex-col overflow-y-auto border-r border-line bg-panel/60">
          <div className="border-b border-line px-4 py-4">
            <Link
              to="/tasks"
              className="inline-flex items-center gap-1.5 text-xs text-muted hover:text-fg"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              {t('settings.back')}
            </Link>
            <div className="mt-3 flex items-center gap-2">
              <Settings2 className="h-4 w-4 text-muted" />
              <h1 className="text-base font-semibold tracking-tight">{t('settings.title')}</h1>
            </div>
          </div>

          <nav className="flex flex-1 flex-col gap-5 px-3 py-4">
            {groups.map((group) => (
              <div key={group.labelKey} className="flex flex-col gap-1">
                <p className="px-2 text-xs uppercase tracking-wider text-dim">
                  {t(group.labelKey)}
                </p>
                {group.items
                  .filter((item) => item.to !== '/settings/plane' || isDesktopRuntime())
                  .filter((item) => item.to !== '/settings/general' || isDesktopRuntime() || systemAlertsSupported)
                  .filter((item) => item.to !== '/settings/account' || !personal)
                  .map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    className={({ isActive }) =>
                      cn(
                        'flex h-8 items-center gap-2 rounded-md px-2 text-base text-muted transition-colors',
                        isActive ? 'bg-panel2 text-fg' : 'hover:bg-panel2/60 hover:text-fg',
                      )
                    }
                  >
                    <item.icon className="h-4 w-4" />
                    {t(item.labelKey)}
                  </NavLink>
                ))}
              </div>
            ))}

            <div className="mt-auto border-t border-line pt-3">
              <Link
                to="/workspace"
                className="flex h-8 items-center gap-2 rounded-md px-2 text-base text-muted hover:bg-panel2/60 hover:text-fg"
              >
                <Monitor className="h-4 w-4" />
                {t('workspaceSettings.manage')}
              </Link>
            </div>
          </nav>
        </aside>

        <main className="min-h-0 min-w-0 flex-1 overflow-y-auto">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
