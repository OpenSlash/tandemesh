import { useLocation } from 'react-router-dom'
import { useI18n } from '../lib/i18n'
import { NavTab, NavTabs } from './ui/nav-tabs'

/** Switches between the host list and the agent registry that installs onto hosts. */
export function MachinesTabs() {
  const { t } = useI18n()
  const registry = useLocation().pathname.startsWith('/machines/registry')
  return (
    <NavTabs className="mb-4">
      <NavTab to="/machines" active={!registry}>{t('machines.tabHosts')}</NavTab>
      <NavTab to="/machines/registry" active={registry}>{t('machines.tabRegistry')}</NavTab>
    </NavTabs>
  )
}
