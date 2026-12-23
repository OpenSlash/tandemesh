import { InboxTabs } from '../components/page-tabs'
import { NeedsYouList } from '../components/needs-you-list'
import { useI18n } from '../lib/i18n'

export default function NeedsYouPage() {
  const { t } = useI18n()
  return (
    <div className="px-6 py-5">
      <InboxTabs />
      <h1 className="text-xl font-semibold tracking-tight">{t('nav.needsYou')}</h1>
      <p className="mt-0.5 text-sm text-muted">{t('needsYou.subtitle')}</p>
      <div className="mt-4"><NeedsYouList /></div>
    </div>
  )
}
