import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { MessageSquare } from 'lucide-react'
import { api, type Group } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogTrigger } from './ui/dialog'
import { Select } from './ui/select'

/** Opens a free chat with a group's lead, which may later hand its work to the group. */
export function GroupChatButton({ group, disabled }: { group: Group; /** A group without members has no one to talk to. */ disabled?: boolean }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [repo, setRepo] = useState('')
  const { data } = useQuery({
    queryKey: ['repositories', group.workspaceId],
    queryFn: () => api.repositories(group.workspaceId),
    enabled: open,
  })
  const start = useMutation({
    mutationFn: () => api.openGroupChat(group.id, repo || undefined),
    onSuccess: (session) => navigate(`/sessions/${session.id}`),
  })
  return (
    // The card behind opens the group; a click in here, dialog included, is not for it.
    <div onClick={(e) => e.stopPropagation()}>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          <Button size="sm" variant="ghost" disabled={disabled} title={t('groups.chatHint')}>
            <MessageSquare className="h-3.5 w-3.5" /> {t('groups.chat')}
          </Button>
        </DialogTrigger>
        <DialogContent title={t('groups.chat')} description={t('groups.chatHint')}>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              start.mutate()
            }}
          >
            <label className="text-sm text-muted">
              {t('common.repository')}
              <Select
                className="mt-1"
                value={repo}
                onChange={setRepo}
              >
                <option value="">{t('groups.chatNoRepo')}</option>
                {(data?.items ?? []).map((r) => (
                  <option key={r.repo} value={r.repo}>
                    {r.repo}
                  </option>
                ))}
              </Select>
            </label>
            {start.error && <p className="text-sm text-err">{String(start.error.message)}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" disabled={start.isPending}>
                {t('groups.chatStart')}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
