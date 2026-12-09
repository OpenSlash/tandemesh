import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'

// Who is signed in to a team plane. Platform accounts are linked in each
// integration, where they are used.
export default function SettingsAccountPage() {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const { data: me } = useQuery({ queryKey: ['me', workspaceId], queryFn: () => api.me(workspaceId) })

  return (
    <div className="mx-auto max-w-[760px] px-8 py-7">
      <h1 className="text-[18px] font-semibold tracking-tight">{t('settings.account')}</h1>
      <p className="mt-0.5 text-[12px] text-muted">{t('settings.accountHint')}</p>

      <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
        <dl className="grid grid-cols-[120px_1fr] gap-y-1.5 text-[12px]">
          <dt className="text-muted">{t('settings.signedInAs')}</dt>
          <dd className="font-medium">{me?.name ?? '—'}</dd>
          <dt className="text-muted">{t('settings.role')}</dt>
          <dd>{me?.role ? t(`settings.role.${me.role}`) : '—'}</dd>
        </dl>
      </section>
    </div>
  )
}
