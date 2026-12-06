import { useEffect, useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../lib/api'
import { Dialog, DialogContent } from './ui/dialog'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { useI18n } from '../lib/i18n'
import { errorMessage } from '../lib/errors'

/** Where each platform registers OAuth apps, for the setup steps. */
const REGISTER_URL: Record<string, string> = {
  github: 'https://github.com/settings/applications/new',
  gitlab: 'https://gitlab.com/-/user_settings/applications',
  linear: 'https://linear.app/settings/api/applications/new',
  jira: 'https://developer.atlassian.com/console/myapps/',
  slack: 'https://api.slack.com/apps',
  notion: 'https://www.notion.so/profile/integrations',
  outlook: 'https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade',
}

/**
 * Sets up the OAuth app one platform signs in through: register it on the
 * platform with the callback URL shown, then paste its client ID and secret.
 */
export function OAuthAppForm({ provider, onSaved }: { provider: string; onSaved?: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [clientId, setClientId] = useState('')
  const [clientSecret, setClientSecret] = useState('')
  const [message, setMessage] = useState('')
  const [copied, setCopied] = useState(false)
  const { data } = useQuery({ queryKey: ['oauth-app', provider], queryFn: () => api.oauthApp(provider), enabled: Boolean(provider) })

  useEffect(() => {
    setClientId(data?.clientId ?? '')
    setClientSecret('')
    setMessage('')
  }, [provider, data?.configured, data?.clientId])

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['oauth-app', provider] })
    qc.invalidateQueries({ queryKey: ['github-oauth'] })
    qc.invalidateQueries({ queryKey: ['oauth-status'] })
  }
  const save = useMutation({
    mutationFn: () => api.saveOAuthApp(provider, { clientId, clientSecret }),
    onSuccess: () => {
      setClientSecret('')
      refresh()
      onSaved?.()
    },
    onError: (err) => setMessage(errorMessage(err)),
  })
  const remove = useMutation({
    mutationFn: () => api.deleteOAuthApp(provider),
    onSuccess: () => {
      setMessage(t('common.removed'))
      refresh()
    },
    onError: (err) => setMessage(errorMessage(err)),
  })
  // A prefilled registration (Slack's manifest link) beats the bare page.
  const prefilled = data?.registerUrl
  const register = prefilled || REGISTER_URL[provider]
  const step = 'flex gap-2 text-[11.5px] leading-5 text-muted'
  const num = 'mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-panel2 text-[10px] text-fg'

  return (
    <div className="flex flex-col gap-2.5">
      <div className={step}>
        <span className={num}>1</span>
        <span>
          {t(prefilled ? 'oauthApps.step1Prefilled' : 'oauthApps.step1')}
          {register && (
            <a className="ml-1 text-accent2 hover:underline" href={register} target="_blank" rel="noreferrer">
              {t('oauthApps.open')}
            </a>
          )}
        </span>
      </div>
      <div className={step}>
        <span className={num}>2</span>
        <div className="min-w-0 flex-1">
          {t('oauthApps.step2')}
          <div className="mt-1 flex gap-2">
            <Input readOnly value={data?.callbackUrl ?? ''} className="font-mono text-[11px]" />
            <Button
              type="button"
              variant="secondary"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(data?.callbackUrl ?? '')
                  setCopied(true)
                  window.setTimeout(() => setCopied(false), 2000)
                } catch (err) {
                  setMessage(errorMessage(err))
                }
              }}
            >
              {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? t('machines.copied') : t('common.copy')}
            </Button>
          </div>
        </div>
      </div>
      <div className={step}>
        <span className={num}>3</span>
        <div className="min-w-0 flex-1 space-y-1.5">
          {t('oauthApps.step3')}
          <Input value={clientId} onChange={(e) => setClientId(e.target.value)} placeholder={t('oauthApps.clientId')} />
          <Input
            type="password"
            value={clientSecret}
            onChange={(e) => setClientSecret(e.target.value)}
            placeholder={data?.configured ? t('oauthApps.keepSecret') : t('oauthApps.clientSecret')}
          />
        </div>
      </div>
      {message && <p className="text-[11px] text-muted">{message}</p>}
      <div className="flex justify-end gap-2">
        {data?.configured && (
          <Button type="button" variant="ghost" onClick={() => remove.mutate()} disabled={remove.isPending}>
            {t('common.remove')}
          </Button>
        )}
        <Button
          type="button"
          variant="primary"
          onClick={() => save.mutate()}
          disabled={save.isPending || !clientId || (!data?.configured && !clientSecret)}
        >
          {t('common.save')}
        </Button>
      </div>
    </div>
  )
}

export function OAuthAppsDialog({
  open,
  onOpenChange,
  provider,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  provider: string
}) {
  const { t } = useI18n()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title={t('oauthApps.title') + (provider ? ` · ${provider}` : '')} description={t('oauthApps.description')}>
        {open && provider && <OAuthAppForm provider={provider} onSaved={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}
