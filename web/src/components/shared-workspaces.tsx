import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LogOut, UsersRound } from 'lucide-react'
import { sharedApi } from '../lib/desktop'
import { ApiError, errorMessage } from '../lib/errors'
import { formatDate, translate, useI18n } from '../lib/i18n'
import { isDesktopRuntime } from './app-topbar'
import { Experimental, Risks } from './experimental'
import { confirmAction } from './ui/ask'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'
import { Input } from './ui/input'

/** The workspaces others share with this computer; only the desktop app can join them. */
export function useSharedWorkspaces() {
  return useQuery({ queryKey: ['shared-workspaces'], queryFn: sharedApi.list, enabled: isDesktopRuntime(), staleTime: 60_000 })
}

/** Whose workspace it is, in short: many are simply called Default. */
export function planeName(plane: string): string {
  const { hostname } = new URL(plane)
  return /^[\d.]+$|:/.test(hostname) ? hostname : hostname.split('.')[0]
}

export function sharedError(error: unknown): string {
  const code = error instanceof ApiError ? error.code : ''
  if (code === 'E_INVITE_LINK') return translate('shared.badLink')
  if (code === 'E_INVITE_INVALID') return translate('shared.inviteUsed')
  if (code === 'E_GUEST_TOKEN') return translate('shared.ended')
  if (code === 'E_SHARED_OFFLINE') return translate('shared.offline')
  if (code === 'E_SHARED_ANSWER') return translate('shared.notPlane')
  if (code === 'E_GUEST_BUSY') return translate('shared.busy')
  if (code === 'E_GUEST_LIMIT') return translate('shared.limit')
  if (code === 'E_GUEST_REPO') return translate('shared.noRepo')
  if (code === 'E_GUEST_FOLDER') return translate('shared.noFolder')
  if (code === 'E_GUEST_AGENT') return translate('shared.noAgents')
  if (code === 'E_GUEST_OFFLINE') return translate('shared.agentOffline')
  if (code === 'E_GUEST_CLOSED') return translate('shared.chatEnded')
  return errorMessage(error)
}

/** On the Workspace page: what others share, and joining one more. */
export function SharedWorkspaces() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const { data, error } = useSharedWorkspaces()
  const leave = useMutation({
    mutationFn: sharedApi.leave,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['shared-workspaces'] }),
  })
  if (!isDesktopRuntime()) return null
  const items = data?.items ?? []
  return (
    <section className="mt-6">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 text-base font-medium">{t('shared.withMe')} <Experimental /></h2>
          <p className="mt-1 text-sm text-muted">{t('shared.withMeHint')}</p>
        </div>
        <Button variant="secondary" size="sm" className="shrink-0" onClick={() => setOpen(true)}>
          <UsersRound className="h-3.5 w-3.5" /> {t('shared.join')}
        </Button>
      </div>
      {items.length > 0 && (
        <div className="mt-2 overflow-hidden rounded-lg border border-line">
          {items.map((item) => (
            <div key={item.id} className="flex items-center gap-3 border-b border-line/60 px-3 py-2 last:border-0">
              <Link to={`/guest/${item.id}`} className="min-w-0 truncate text-base hover:underline">{item.workspaceName}</Link>
              <span className="min-w-0 truncate text-xs text-dim">{new URL(item.plane).host}</span>
              <span className="ml-auto shrink-0 text-xs text-dim">{t('guests.until', { date: formatDate(item.expiresAt) })}</span>
              <Button
                size="icon-inline"
                variant="ghost"
                className="hover:text-err"
                title={t('shared.leave')}
                aria-label={t('shared.leave')}
                disabled={leave.isPending}
                onClick={async () => {
                  if (await confirmAction({ action: t('shared.leave'), message: t('shared.leaveConfirm', { name: item.workspaceName }), danger: true })) leave.mutate(item.id)
                }}
              >
                <LogOut className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>
      )}
      {(error || leave.error) && <p className="mt-2 text-xs text-err">{errorMessage(error ?? leave.error)}</p>}
      {open && <JoinDialog onClose={() => setOpen(false)} />}
    </section>
  )
}

function JoinDialog({ onClose }: { onClose: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [link, setLink] = useState('')
  const preview = useMutation({ mutationFn: () => sharedApi.preview(link.trim()) })
  const join = useMutation({
    mutationFn: () => sharedApi.join(link.trim()),
    onSuccess: async (item) => {
      await qc.invalidateQueries({ queryKey: ['shared-workspaces'] })
      navigate(`/guest/${item.id}`)
    },
  })
  const error = preview.error ?? join.error
  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent title={t('shared.join')} description={t('shared.joinHint')}>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (preview.data) join.mutate()
            else if (link.trim()) preview.mutate()
          }}
        >
          <Input
            autoFocus
            value={link}
            className="font-mono"
            placeholder="https://…/join#tmi_…"
            aria-label={t('shared.link')}
            disabled={preview.isPending || join.isPending}
            onChange={(e) => {
              setLink(e.target.value)
              preview.reset()
              join.reset()
            }}
          />
          {preview.data && (
            <div className="rounded-md border border-line2 bg-panel px-3 py-2 text-sm">
              <p className="font-medium">{preview.data.workspaceName}</p>
              <p className="mt-1 text-xs text-muted">
                {t(preview.data.role === 'collaborator' ? 'shared.givesAgents' : 'shared.gives')} {t('guests.until', { date: formatDate(preview.data.expiresAt) })}
              </p>
            </div>
          )}
          {preview.data && <Risks text={t('shared.risks')} />}
          {error && <p className="text-xs text-err">{sharedError(error)}</p>}
          <div className="flex justify-end">
            <Button type="submit" variant="primary" disabled={!link.trim() || preview.isPending || join.isPending}>
              {preview.data ? t('shared.accept') : t('shared.check')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
