import { useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api, type AttentionItem, type Notification } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { target } from './needs-you-list'

interface AlertDetail {
  item?: AttentionItem
  notice?: Notification
}

/** Goes to what a system alert of the desktop app is about, once the person clicks it. */
export function DesktopAlertOpen() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { setWorkspaceId } = useWorkspace()
  useEffect(() => {
    const open = (event: Event) => {
      const { item, notice } = (event as CustomEvent<AlertDetail>).detail
      const workspaceId = (item ?? notice)?.workspaceId
      if (workspaceId) setWorkspaceId(workspaceId)
      if (item) navigate(target(item).to, item.reason === 'review' ? { state: { review: true } } : undefined)
      if (notice) {
        navigate(notice.link || '/notifications')
        // As when it is opened from the list; it stays unread if this fails.
        api.markNotificationRead(notice.id).then(() => qc.invalidateQueries({ queryKey: ['notifications'] }), () => {})
      }
    }
    window.addEventListener('tandemesh:alert', open)
    return () => window.removeEventListener('tandemesh:alert', open)
  }, [navigate, qc, setWorkspaceId])
  return null
}
