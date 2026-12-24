import { Check, ChevronsUpDown, Languages, LayoutList, Monitor, Moon, Sun } from 'lucide-react'
import { LANGUAGES, useI18n, type Lang } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { useTheme, type Theme } from '../lib/theme'
import { Picker } from '../components/ui/select'
import { ChoiceCard } from '../components/ui/choice-card'

export default function SettingsAppearancePage() {
  const { lang, setLang, t } = useI18n()
  const { workspaceMode, setWorkspaceMode } = useWorkspace()
  const { theme, setTheme } = useTheme()

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-xl font-semibold tracking-tight">{t('settings.appearance')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('settings.appearanceHint')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="text-base font-medium">{t('settings.theme')}</h2>
        <p className="mt-1 text-sm text-muted">{t('settings.themeHint')}</p>
        <div className="mt-3 grid gap-2 sm:grid-cols-3">
          {(
            [
              { value: 'dark', label: t('settings.dark'), icon: Moon },
              { value: 'light', label: t('settings.light'), icon: Sun },
              { value: 'system', label: t('settings.system'), icon: Monitor },
            ] as { value: Theme; label: string; icon: typeof Moon }[]
          ).map((option) => (
            <ChoiceCard
              key={option.value}
              onClick={() => setTheme(option.value)}
              active={theme === option.value}
              className="flex h-9 items-center gap-2 px-3 py-0 text-base"
            >
              <option.icon className="h-3.5 w-3.5" />
              {option.label}
              {theme === option.value && <Check className="ml-auto h-3.5 w-3.5 text-accent2" />}
            </ChoiceCard>
          ))}
        </div>
      </section>

      <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
        <div className="flex items-center gap-2">
          <Languages className="h-4 w-4 text-muted" />
          <h2 className="text-base font-medium">{t('settings.language')}</h2>
        </div>
        <p className="mt-1 text-sm text-muted">{t('settings.languageHint')}</p>
        <Picker
          className="mt-3 w-[220px]"
          ariaLabel={t('settings.language')}
          value={lang}
          options={(Object.keys(LANGUAGES) as Lang[]).map((code) => ({ value: code, label: LANGUAGES[code].name }))}
          onChange={(code) => setLang(code as Lang)}
        />
      </section>

      <section className="mt-4 rounded-lg border border-line bg-panel/40 p-4">
        <div className="flex items-center gap-2">
          <LayoutList className="h-4 w-4 text-muted" />
          <h2 className="text-base font-medium">{t('settings.display')}</h2>
        </div>
        <p className="mt-1 text-sm text-muted">{t('settings.displayHint')}</p>
        <div className="mt-3 grid gap-2 sm:grid-cols-2">
          <ChoiceCard
            onClick={() => setWorkspaceMode('select')}
            active={workspaceMode === 'select'}
            className="text-fg"
          >
            <div className="flex items-center gap-2 text-base font-medium">
              <ChevronsUpDown className="h-3.5 w-3.5" />
              {t('settings.dropdown')}
              {workspaceMode === 'select' && <Check className="ml-auto h-3.5 w-3.5 text-accent2" />}
            </div>
            <p className="mt-1 text-xs text-muted">{t('settings.dropdownDesc')}</p>
          </ChoiceCard>
          <ChoiceCard
            onClick={() => setWorkspaceMode('list')}
            active={workspaceMode === 'list'}
            className="text-fg"
          >
            <div className="flex items-center gap-2 text-base font-medium">
              <LayoutList className="h-3.5 w-3.5" />
              {t('settings.list')}
              {workspaceMode === 'list' && <Check className="ml-auto h-3.5 w-3.5 text-accent2" />}
            </div>
            <p className="mt-1 text-xs text-muted">{t('settings.listDesc')}</p>
          </ChoiceCard>
        </div>
      </section>
    </div>
  )
}
