import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2, UserPlus } from 'lucide-react'
import { api, type Guest, type GuestRole, type MobileHost } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { formatDate, useI18n } from '../lib/i18n'
import { Ago } from './ago'
import { CopyButton } from './copy-button'
import { Experimental, Risks } from './experimental'
import { confirmAction } from './ui/ask'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Switch } from './ui/switch'
import { Badge } from './ui/badge'

/**
 * Where someone else can reach this plane, best first. A device shared from
 * another tailnet answers only to its full name, so its bare address is left
 * out when there is a name.
 */
function invitationHosts(hosts: MobileHost[]): MobileHost[] {
  const named = hosts.some((host) => host.builtin && /[a-z]/i.test(host.host))
  const rank = (host: MobileHost) => ['funnel', 'custom', 'tailscale', 'lan', 'request'].indexOf(host.kind)
  return hosts.filter((host) => !(named && host.builtin && !/[a-z]/i.test(host.host))).sort((a, b) => rank(a) - rank(b))
}

/** Who else sees this workspace: invite them, and end their access. */
export function WorkspaceGuests({ workspaceId }: { workspaceId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const { data, error } = useQuery({ queryKey: ['guests', workspaceId], queryFn: () => api.guests(workspaceId), enabled: Boolean(workspaceId) })
  const refresh = () => qc.invalidateQueries({ queryKey: ['guests', workspaceId] })
  const revoke = useMutation({ mutationFn: (id: string) => api.revokeGuest(workspaceId, id), onSuccess: refresh })
  const now = Date.now()
  // Ended ones stay in the audit log.
  const guests = (data?.items ?? []).filter((guest) => !guest.revokedAt && Date.parse(guest.expiresAt) > now)

  const state = (guest: Guest) => {
    if (!guest.joinedAt) return Date.parse(guest.inviteExpiresAt) > now ? t('guests.waiting') : t('guests.inviteExpired')
    return guest.deviceName ? t('guests.joinedOn', { device: guest.deviceName }) : t('guests.joined')
  }

  return (
    <section className="mt-5 rounded-lg border border-line bg-panel/40 p-4">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 text-base font-medium">{t('guests.title')} <Experimental /></h2>
          <p className="mt-1 text-sm text-muted">{t('guests.hint')}</p>
        </div>
        <Button variant="secondary" size="sm" className="shrink-0" onClick={() => setOpen(true)}>
          <UserPlus className="h-3.5 w-3.5" /> {t('guests.invite')}
        </Button>
      </div>
      {guests.length > 0 && (
        <div className="mt-3 rounded-md border border-line2">
          {guests.map((guest) => (
            <div key={guest.id} className="flex items-center gap-3 border-b border-line/60 px-3 py-2 text-sm last:border-0">
              <span className="min-w-0 truncate font-medium">{guest.name}</span>
              {guest.role === 'collaborator' && <Badge variant="accent">{t('guests.usesAgents')}</Badge>}
              {guest.unisolated && <Badge variant="warn">{t('guests.unisolated')}</Badge>}
              <span className="min-w-0 truncate text-xs text-muted">{state(guest)}</span>
              <span className="ml-auto shrink-0 text-xs text-dim">
                {guest.lastUsedAt && <>{t('guests.lastSeen')} <Ago at={guest.lastUsedAt} /> · </>}
                {t('guests.until', { date: formatDate(guest.expiresAt) })}
              </span>
              <Button
                size="icon-inline"
                variant="ghost"
                className="hover:text-err"
                title={t('guests.remove')}
                aria-label={t('guests.remove')}
                disabled={revoke.isPending}
                onClick={async () => {
                  if (await confirmAction({ action: t('guests.remove'), message: t('guests.removeConfirm', { name: guest.name }), danger: true })) revoke.mutate(guest.id)
                }}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>
      )}
      {(error || revoke.error) && <p className="mt-2 text-xs text-err">{errorMessage(error ?? revoke.error)}</p>}
      {open && <InviteDialog workspaceId={workspaceId} onClose={() => setOpen(false)} onInvited={refresh} />}
    </section>
  )
}

function InviteDialog({ workspaceId, onClose, onInvited }: { workspaceId: string; onClose: () => void; onInvited: () => void }) {
  const { t } = useI18n()
  const [name, setName] = useState('')
  const [role, setRole] = useState<GuestRole>('viewer')
  const [isolate, setIsolate] = useState(true)
  const [days, setDays] = useState('30')
  const unisolated = role === 'collaborator' && !isolate
  const [host, setHost] = useState('')
  const invite = useMutation({
    mutationFn: () => api.inviteGuest(workspaceId, { name: name.trim(), role, expiresInDays: Number(days), ...(unisolated && { isolate: false }) }),
    onSuccess: onInvited,
  })
  const hosts = invitationHosts(invite.data?.hosts ?? [])
  const chosen = hosts.find((entry) => entry.url === host) ?? hosts[0]
  const link = invite.data && chosen ? `${chosen.url}/join#${invite.data.invite}` : ''

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent title={t('guests.invite')} description={invite.data ? t('guests.sendHint') : t('guests.scope')}>
        {!invite.data ? (
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (name.trim()) invite.mutate()
            }}
          >
            <label className="text-sm text-muted">
              {t('guests.name')}
              <Input autoFocus className="mt-1" value={name} maxLength={80} placeholder={t('guests.namePlaceholder')} onChange={(e) => setName(e.target.value)} />
            </label>
            <div className="text-sm text-muted">
              {t('guests.access')}
              <Select className="mt-1" value={role} onChange={(value) => setRole(value as GuestRole)}>
                <option value="viewer">{t('shared.viewOnly')}</option>
                <option value="collaborator">{t('guests.collaborator')}</option>
              </Select>
              {role === 'collaborator' && <p className="mt-1 text-xs">{t('guests.collaboratorHint')}</p>}
            </div>
            {role === 'collaborator' && (
              <div className="flex items-start justify-between gap-3 text-sm text-muted">
                <div>
                  {t('guests.isolate')}
                  <p className="mt-0.5 text-xs">{t('guests.isolateHint')}</p>
                </div>
                <Switch checked={isolate} onChange={setIsolate} aria-label={t('guests.isolate')} />
              </div>
            )}
            <div className="text-sm text-muted">
              {t('guests.duration')}
              <Select className="mt-1" value={days} onChange={setDays}>
                {[7, 30, 90, 365].map((n) => <option key={n} value={n}>{t('guests.days', { count: n })}</option>)}
              </Select>
            </div>
            <Risks text={role === 'collaborator' ? `${t(isolate ? 'guests.collaboratorRisks' : 'guests.unisolatedRisks')}\n${t('guests.risks')}` : t('guests.risks')} />
            {invite.error && <p className="text-xs text-err">{errorMessage(invite.error)}</p>}
            <div className="flex justify-end">
              <Button type="submit" variant="primary" disabled={!name.trim() || invite.isPending}>{t('guests.create')}</Button>
            </div>
          </form>
        ) : (
          <div className="flex flex-col gap-3">
            {hosts.length === 0 ? (
              <p className="text-sm text-warn">{t('guests.noAddress')}</p>
            ) : (
              <>
                <div className="text-sm text-muted">
                  {t('guests.address')}
                  <Select className="mt-1" value={chosen?.url ?? ''} onChange={setHost}>
                    {hosts.map((entry) => (
                      <option key={entry.url} value={entry.url}>
                        {`${entry.url} · ${entry.kind === 'funnel' ? t('guests.internet') : entry.kind === 'tailscale' ? 'Tailscale' : entry.kind === 'custom' ? t('guests.publicAddress') : t('guests.lan')}`}
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="flex items-center gap-2 rounded-md border border-line2 bg-panel px-3 py-2">
                  <code className="min-w-0 flex-1 select-all break-all text-xs">{link}</code>
                  <CopyButton text={link} className="shrink-0" />
                </div>
                {chosen?.kind === 'funnel' && <p className="text-xs text-muted">{t('guests.internetHint')}</p>}
                {chosen?.kind === 'tailscale' && (
                  <p className="text-xs text-muted">
                    {t('guests.tailscaleHint')}{' '}
                    <a className="text-accent2 hover:underline" href="https://login.tailscale.com/admin/machines" target="_blank" rel="noreferrer">{t('guests.tailscaleOpen')}</a>
                  </p>
                )}
                {(chosen?.kind === 'lan' || chosen?.kind === 'request') && <p className="text-xs text-muted">{t('guests.lanHint')}</p>}
                {!hosts.some((entry) => entry.kind === 'funnel' || entry.kind === 'custom') && <p className="text-xs text-muted">{t('guests.openInternet')}</p>}
              </>
            )}
            <div className="flex justify-end"><Button variant="primary" onClick={onClose}>{t('common.done')}</Button></div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
